// Package session keeps browser sessions in Postgres behind an opaque cookie.
package session

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/users"
	"github.com/zerodha/simplesessions/stores/postgres/v3"
	"github.com/zerodha/simplesessions/v3"
)

const (
	pruneInterval = 12 * time.Hour
	// last_active is written at most this often.
	touchInterval = time.Minute
)

type Manager struct {
	lg       *slog.Logger
	sessions *simplesessions.Manager
	store    *postgres.Store
}

// New prepares the store's statements, so the sessions table must already exist.
func New(lg *slog.Logger, db *sql.DB, ttl time.Duration, secureCookies bool) (*Manager, error) {
	store, err := postgres.New(postgres.Opt{TTL: ttl}, db)
	if err != nil {
		return nil, err
	}

	sessions := simplesessions.New(simplesessions.Options{
		SessionIDLength: 64,
		Cookie:          simplesessions.CookieOptions{MaxAge: ttl},
	})
	sessions.UseStore(store)
	sessions.SetCookieHooks(
		func(name string, r any) (*http.Cookie, error) {
			return r.(*http.Request).Cookie(name)
		},
		func(c *http.Cookie, w any) error {
			// Set here rather than in CookieOptions: the library drops them
			// from the cookie it sends to clear a session.
			c.Path = "/"
			c.HttpOnly = true
			c.SameSite = http.SameSiteLaxMode
			c.Secure = secureCookies
			http.SetCookie(w.(http.ResponseWriter), c)
			return nil
		},
	)

	return &Manager{lg: lg, sessions: sessions, store: store}, nil
}

// Create starts a new session for the user and sets its cookie.
func (m *Manager) Create(w http.ResponseWriter, r *http.Request, userID int, method string) error {
	sess, err := m.sessions.NewSession(r, w)
	if err != nil {
		return apperrors.InternalError("failed to create session", err)
	}

	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	os, browser := parseUserAgent(r.UserAgent())

	err = sess.SetMulti(map[string]any{
		"user_id":     userID,
		"method":      method,
		"ip":          ip,
		"user_agent":  r.UserAgent(),
		"os":          os,
		"browser":     browser,
		"last_active": time.Now(),
	})
	if err != nil {
		return apperrors.InternalError("failed to save session", err)
	}
	return nil
}

// Get returns the request's session, or an unauthorized error if it has none
// that is still valid.
func (m *Manager) Get(w http.ResponseWriter, r *http.Request) (users.CurrentSession, error) {
	unauthorized := apperrors.UnauthorizedError("not signed in", nil)

	sess, err := m.sessions.Acquire(r.Context(), r, w)
	if errors.Is(err, simplesessions.ErrInvalidSession) {
		return users.CurrentSession{}, unauthorized
	}
	if err != nil {
		return users.CurrentSession{}, apperrors.InternalError("failed to read session", err)
	}

	data, err := sess.GetAll()
	if errors.Is(err, sql.ErrNoRows) {
		return users.CurrentSession{}, unauthorized
	}
	if err != nil {
		return users.CurrentSession{}, apperrors.InternalError("failed to read session", err)
	}

	userID, ok := data["user_id"].(float64)
	if !ok {
		return users.CurrentSession{}, unauthorized
	}

	last, _ := data["last_active"].(string)
	if t, err := time.Parse(time.RFC3339, last); err != nil || time.Since(t) > touchInterval {
		if err := sess.Set("last_active", time.Now()); err != nil {
			m.lg.WarnContext(r.Context(), "failed to update session activity", slog.Any("err", err))
		}
	}

	method, _ := data["method"].(string)

	return users.CurrentSession{ID: sess.ID(), UserID: int(userID), Method: method}, nil
}

// Destroy deletes the request's session and clears its cookie.
func (m *Manager) Destroy(w http.ResponseWriter, r *http.Request) error {
	sess, err := m.sessions.Acquire(r.Context(), r, w)
	if err == nil {
		err = sess.Destroy()
	}
	if err != nil {
		return apperrors.InternalError("failed to destroy session", err)
	}
	return nil
}

// Prune deletes expired sessions now and then periodically until ctx ends.
func (m *Manager) Prune(ctx context.Context) {
	ticker := time.NewTicker(pruneInterval)
	defer ticker.Stop()
	for {
		if err := m.store.Prune(); err != nil {
			m.lg.ErrorContext(ctx, "failed to prune sessions", slog.Any("err", err))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// parseUserAgent names the OS and browser for the session list. Order matters:
// most user agents also claim to be the browsers and systems listed after them.
func parseUserAgent(ua string) (os, browser string) {
	match := func(pairs [][2]string) string {
		for _, p := range pairs {
			if strings.Contains(ua, p[0]) {
				return p[1]
			}
		}
		return "Unknown"
	}
	os = match([][2]string{
		{"Windows", "Windows"}, {"iPhone", "iOS"}, {"iPad", "iOS"}, {"Android", "Android"},
		{"Mac OS X", "macOS"}, {"CrOS", "ChromeOS"}, {"Linux", "Linux"},
	})
	browser = match([][2]string{
		{"Edg", "Edge"}, {"OPR/", "Opera"}, {"Firefox/", "Firefox"}, {"FxiOS", "Firefox"},
		{"CriOS", "Chrome"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"}, {"curl/", "curl"},
	})
	return os, browser
}
