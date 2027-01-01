package applications

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/yash492/statusy"
	"github.com/yash492/statusy/internal/adapter/oidc"
	"github.com/yash492/statusy/internal/adapter/passkey"
	"github.com/yash492/statusy/internal/adapter/pgx/componentgroupsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/componentsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/incidentsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/notificationsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/rolesdb"
	"github.com/yash492/statusy/internal/adapter/pgx/scheduledmaintenancesdb"
	"github.com/yash492/statusy/internal/adapter/pgx/servicesdb"
	"github.com/yash492/statusy/internal/adapter/pgx/settingsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/usersdb"
	"github.com/yash492/statusy/internal/adapter/pgx/viewsdb"
	"github.com/yash492/statusy/internal/adapter/session"
	"github.com/yash492/statusy/internal/command"
	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/config"
	"github.com/yash492/statusy/internal/domain/signin"
	"github.com/yash492/statusy/internal/port/httphandler"
	"github.com/yash492/statusy/internal/port/httphandler/generated/api"
)

type ServerDeps struct {
	lg      *slog.Logger
	readDB  *pgxpool.Pool
	writeDB *pgxpool.Pool
	auth    config.AuthConfig
}

func NewServerDeps(
	lg *slog.Logger,
	readDB *pgxpool.Pool,
	writeDB *pgxpool.Pool,
	auth config.AuthConfig,
) ServerDeps {
	return ServerDeps{
		lg:      lg,
		readDB:  readDB,
		writeDB: writeDB,
		auth:    auth,
	}
}

type ServerApplication struct {
	HttpHandler httphandler.Handler
	sessions    *session.Manager
	lg          *slog.Logger
}

// NewServerApplication needs a migrated database: the session store prepares its
// statements here.
func NewServerApplication(deps ServerDeps) (ServerApplication, error) {
	lg := deps.lg
	servicesRepo := servicesdb.NewPostgresServiceRepository(
		lg,
		deps.readDB,
		deps.writeDB,
	)
	incidentsRepo := incidentsdb.NewPostgresIncidentRepository(
		lg,
		deps.readDB,
		deps.writeDB,
	)
	scheduledMaintenancesRepo := scheduledmaintenancesdb.NewPostgresScheduledMaintenanceRepository(
		lg,
		deps.readDB,
		deps.writeDB,
	)
	viewsRepo := viewsdb.NewPostgresViewsRepository(
		lg,
		deps.readDB,
		deps.writeDB,
	)
	componentsRepo := componentsdb.NewPostgresComponentRepository(
		lg,
		deps.readDB,
		deps.writeDB,
	)
	componentGroupsRepo := componentgroupsdb.NewPostgresComponentGroupsRepository(
		lg,
		deps.readDB,
		deps.writeDB,
	)
	notificationsRepo := notificationsdb.NewPostgresNotificationsRepository(
		lg,
		deps.readDB,
		deps.writeDB,
	)
	usersRepo := usersdb.NewPostgresUsersRepository(deps.writeDB, deps.auth.SessionDuration)
	rolesRepo := rolesdb.NewPostgresRolesRepository(deps.readDB, deps.writeDB)
	settingsRepo := settingsdb.NewPostgresSettingsRepository(deps.writeDB)
	var passkeys signin.Passkeys // stays nil without a root URL
	if deps.auth.RootURL != "" {
		webAuthn, err := passkey.New(deps.auth.RootURL)
		if err != nil {
			return ServerApplication{}, fmt.Errorf("failed to set up passkeys: %w", err)
		}
		passkeys = webAuthn
	}
	sessions, err := session.New(lg, stdlib.OpenDBFromPool(deps.writeDB), deps.auth.SessionDuration, deps.auth.SecureCookies)
	if err != nil {
		return ServerApplication{}, fmt.Errorf("failed to set up the session store: %w", err)
	}
	handler := httphandler.Handler{
		Logger:                              lg,
		AccountCmd:                          command.NewAccountCmd(lg, usersRepo, usersRepo.Sessions(), usersRepo.TOTP(), settingsRepo),
		UsersCmd:                            command.NewUsersCmd(lg, usersRepo, rolesRepo, usersRepo.Sessions(), settingsRepo),
		PasskeyCmd:                          command.NewPasskeyCmd(lg, usersRepo, usersRepo.Passkeys(), passkeys),
		SSOCmd:                              command.NewSSOCmd(lg, usersRepo, rolesRepo, settingsRepo, oidc.New()),
		SecureCookies:                       deps.auth.SecureCookies,
		RolesCmd:                            command.NewRolesCmd(lg, rolesRepo),
		Sessions:                            sessions,
		ListStatuspageCmd:                   command.NewListStatuspageCmd(lg, servicesRepo),
		StatuspageBySlugCmd:                 command.NewStatuspageBySlugCmd(lg, servicesRepo),
		IncidentByStatuspageCmd:             command.NewIncidentByStatuspageCmd(lg, servicesRepo, incidentsRepo),
		ScheduledMaintenanceByStatuspageCmd: command.NewScheduledMaintenanceByStatuspageCmd(lg, servicesRepo, scheduledMaintenancesRepo),
		GetOrCreateDefaultViewCmd:           command.NewGetOrCreateDefaultViewCmd(lg, viewsRepo),
		GetUnconfiguredServicesCmd:          command.NewGetUnconfiguredServicesCmd(lg, viewsRepo),
		GetServiceComponentsCmd:             command.NewGetServiceComponentsCmd(lg, servicesRepo, componentsRepo, componentGroupsRepo),
		AddViewServiceCmd:                   command.NewAddViewServiceCmd(lg, viewsRepo),
		EditViewServiceCmd:                  command.NewEditViewServiceCmd(lg, viewsRepo),
		GetViewServiceCmd:                   command.NewGetViewServiceCmd(lg, viewsRepo),
		DeleteViewServiceCmd:                command.NewDeleteViewServiceCmd(lg, viewsRepo),
		EditViewCmd:                         command.NewEditViewCmd(lg, viewsRepo),
		DeleteViewCmd:                       command.NewDeleteViewCmd(lg, viewsRepo),
		GetViewServicesCmd:                  command.NewGetViewServicesCmd(lg, viewsRepo),
		ListViewsCmd:                        command.NewListViewsCmd(lg, viewsRepo),
		CreateViewCmd:                       command.NewCreateViewCmd(lg, viewsRepo),
		GetViewCmd:                          command.NewGetViewCmd(lg, viewsRepo),
		AddViewNotificationCmd:              command.NewAddViewNotificationHandler(lg, notificationsRepo, viewsRepo),
		GetViewNotificationsCmd:             command.NewGetViewNotificationsHandler(lg, notificationsRepo, viewsRepo),
		EditViewNotificationCmd:             command.NewEditViewNotificationHandler(lg, notificationsRepo, viewsRepo),
		DeleteViewNotificationCmd:           command.NewDeleteViewNotificationHandler(lg, notificationsRepo, viewsRepo),
		GetViewOverviewCmd:                  command.NewGetViewOverviewCmd(viewsRepo),
		GetViewServiceStatusCmd:             command.NewGetViewServiceStatusCmd(viewsRepo),
		GetIncidentCmd:                      command.NewGetIncidentCmd(incidentsRepo),
		GetScheduledMaintenanceCmd:          command.NewGetScheduledMaintenanceCmd(scheduledMaintenancesRepo),
		GetFeedCmd:                          command.NewGetFeedCmd(servicesRepo, incidentsRepo, scheduledMaintenancesRepo),
	}
	return ServerApplication{
		HttpHandler: handler,
		sessions:    sessions,
		lg:          lg,
	}, nil
}

// Router serves the API and the built UI.
func (s ServerApplication) Router() http.Handler {
	writeError := func(w http.ResponseWriter, r *http.Request, err error) {
		if appErr, isError := errors.AsType[*apperrors.AppError](err); isError {
			level := slog.LevelInfo // the caller's mistake
			if appErr.StatusCode >= 500 {
				level = slog.LevelError
			}
			s.lg.Log(r.Context(), level, "request failed",
				slog.String("type", string(appErr.Type)),
				slog.Any("err", err),
			)

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(appErr.StatusCode)
			_ = json.NewEncoder(w).Encode(api.ErrorResponse{
				Code:    string(appErr.Type),
				Message: appErr.Message,
			})
			return
		}

		// Unhandled error — safe 500
		s.lg.ErrorContext(r.Context(), "unhandled error", slog.Any("err", err))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(api.ErrorResponse{
			Code:    string(apperrors.TypeInternal),
			Message: "internal server error",
		})
	}
	badRequest := func(w http.ResponseWriter, r *http.Request, err error) {
		writeError(w, r, apperrors.InvalidInputError(err.Error(), nil))
	}
	serverInterface := api.NewStrictHandlerWithOptions(s.HttpHandler, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  badRequest,
		ResponseErrorHandlerFunc: writeError,
	})

	r := chi.NewRouter()
	r.Use(
		middleware.RequestID,
		middleware.RequestLogger(&CustomLogFormatter{Logger: s.lg}),
		middleware.CleanPath,
		middleware.Recoverer,
		securityHeaders,
		refuseCrossOrigin(writeError),
	)

	api.HandlerWithOptions(serverInterface, api.ChiServerOptions{
		BaseRouter:       r,
		Middlewares:      []api.MiddlewareFunc{s.HttpHandler.Auth(writeError)},
		ErrorHandlerFunc: badRequest,
	})

	// Without these, unknown API paths would fall through to the UI.
	apiNotFound := func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, apperrors.NotFoundError("not found", nil))
	}
	r.HandleFunc("/api", apiNotFound)
	r.HandleFunc("/api/*", apiNotFound)
	// MCP clients look here for OAuth, which Statusy does not have.
	r.HandleFunc("/.well-known/*", apiNotFound)

	r.Handle("/mcp", s.HttpHandler.MCP(writeError))

	r.Get("/*", serveStatic(statusy.FrontendFs, "_ui/build"))
	return r
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// refuseCrossOrigin stops other sites from making changes with a visitor's
// browser. SameSite=Lax alone lets a sibling subdomain through.
func refuseCrossOrigin(writeError func(http.ResponseWriter, *http.Request, error)) func(http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := protection.Check(r); err != nil {
				writeError(w, r, apperrors.ForbiddenError("cross-origin request refused", err))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s ServerApplication) Start(ctx context.Context, addr string) error {
	go s.sessions.Prune(ctx)

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           s.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- httpServer.ListenAndServe()
	}()

	s.lg.Info("starting http server", slog.String("addr", addr))

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.lg.Error("http server stopped", slog.Any("err", err))
			return err
		}
		return nil
	case <-ctx.Done():
		s.lg.Info("shutdown signal received, stopping http server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		err := httpServer.Shutdown(shutdownCtx)
		if err != nil {
			s.lg.Error("graceful shutdown failed", slog.Any("err", err))
			return err
		}

		s.lg.Info("http server stopped gracefully")
		return nil
	}
}

type CustomLogFormatter struct {
	Logger *slog.Logger
}

func (l *CustomLogFormatter) NewLogEntry(r *http.Request) middleware.LogEntry {
	return &CustomLogEntry{
		Logger: l.Logger.With(
			"path",
			loggedURI(r),
			"method",
			r.Method,
			"request_id",
			r.Context().Value(middleware.RequestIDKey),
		),
	}

}

// loggedURI leaves out the SSO callback's query, which carries the code.
func loggedURI(r *http.Request) string {
	if strings.HasPrefix(r.URL.Path, "/api/auth/oidc/") {
		return r.URL.Path
	}
	return r.RequestURI
}

type CustomLogEntry struct {
	Logger *slog.Logger
}

func (l *CustomLogEntry) Write(status, bytes int, header http.Header, elapsed time.Duration, extra any) {
	l.Logger.Info(
		"request",
		"status", status,
		"time_taken", fmt.Sprintf("%dms", elapsed.Milliseconds()),
		slog.Any("extra", extra),
	)
}
func (l *CustomLogEntry) Panic(v any, stack []byte) {
	middleware.PrintPrettyStack(v)
}

func serveStatic(embedFS embed.FS, directory string) http.HandlerFunc {
	subFS, err := fs.Sub(embedFS, directory)
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(subFS))

	return func(w http.ResponseWriter, r *http.Request) {
		path := filepath.Clean(r.URL.Path)
		filePath := strings.TrimPrefix(path, "/")

		if filePath == "" {
			filePath = "index.html"
		}

		file, err := subFS.Open(filePath)
		if err != nil {
			// File does not exist, serve index.html for SPA router fallback
			indexFile, err := subFS.Open("index.html")
			if err != nil {
				http.Error(w, "Not Found", http.StatusNotFound)
				return
			}
			defer indexFile.Close()

			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = io.Copy(w, indexFile)
			return
		}
		defer file.Close()

		stat, err := file.Stat()
		if err != nil || stat.IsDir() {
			// If path points to a directory, fallback to index.html
			indexFile, err := subFS.Open("index.html")
			if err != nil {
				http.Error(w, "Not Found", http.StatusNotFound)
				return
			}
			defer indexFile.Close()

			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = io.Copy(w, indexFile)
			return
		}

		fileServer.ServeHTTP(w, r)
	}
}
