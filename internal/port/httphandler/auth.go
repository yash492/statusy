package httphandler

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/roles"
	"github.com/yash492/statusy/internal/domain/users"
	"github.com/yash492/statusy/internal/port/httphandler/generated/api"
)

const (
	public   = "public" // no session needed
	signedIn = ""       // any signed-in user
	// No role holds this, so only a Super Admin passes.
	superAdmin = "super-admin"

	// Bounds the body of the routes anyone can post to.
	maxPublicBodyBytes = 1 << 16
	maxBodyBytes       = 1 << 20
)

// SessionStore keeps a browser signed in.
type SessionStore interface {
	Create(w http.ResponseWriter, r *http.Request, userID int, method string) error
	Get(w http.ResponseWriter, r *http.Request) (users.CurrentSession, error)
	Destroy(w http.ResponseWriter, r *http.Request) error
}

// routePermissions says what every API route needs. A route missing from it is
// refused to everyone, and a test fails if the router has one.
var routePermissions = map[string]string{
	"GET /api/auth/status":  public,
	"POST /api/auth/setup":  public,
	"POST /api/auth/login":  public,
	"POST /api/auth/logout": signedIn,

	// Ways of signing in, so public by nature.
	"GET /api/auth/oidc/login":      public,
	"GET /api/auth/oidc/callback":   public,
	"POST /api/auth/login/totp":     public,
	"POST /api/auth/passkey/begin":  public,
	"POST /api/auth/passkey/finish": public,

	"POST /api/profile/totp":                   signedIn,
	"POST /api/profile/totp/confirm":           signedIn,
	"DELETE /api/profile/totp":                 signedIn,
	"GET /api/profile/passkeys":                signedIn,
	"POST /api/profile/passkeys/begin":         signedIn,
	"POST /api/profile/passkeys/finish":        signedIn,
	"DELETE /api/profile/passkeys/{passkeyId}": signedIn,

	"GET /api/settings/oidc": roles.SettingsGet,
	"PUT /api/settings/oidc": superAdmin,

	"GET /api/profile":                           signedIn,
	"PUT /api/profile":                           signedIn,
	"PUT /api/profile/password":                  signedIn,
	"GET /api/profile/sessions":                  signedIn,
	"DELETE /api/profile/sessions/{sessionHash}": signedIn,

	"GET /api/users":                      roles.UsersGet,
	"GET /api/users/{userId}":             roles.UsersGet,
	"POST /api/users":                     roles.UsersManage,
	"PUT /api/users/{userId}":             roles.UsersManage,
	"DELETE /api/users/{userId}":          roles.UsersManage,
	"GET /api/users/{userId}/sessions":    roles.UsersManage,
	"DELETE /api/users/{userId}/sessions": roles.UsersManage,

	"POST /api/users/{userId}/token":             roles.UsersManage,
	"DELETE /api/users/{userId}/sign-in-methods": roles.UsersManage,

	"GET /api/roles":             roles.RolesGet,
	"POST /api/roles":            roles.RolesManage,
	"PUT /api/roles/{roleId}":    roles.RolesManage,
	"DELETE /api/roles/{roleId}": roles.RolesManage,

	"GET /api/statuspages":                  signedIn,
	"GET /api/statuspages/{statuspageSlug}": signedIn,
	// Feed readers cannot sign in. Feeds hold only what providers publish.
	"GET /api/statuspages/{statuspageSlug}/feed.atom":             public,
	"GET /api/statuspages/{statuspageSlug}/feed.rss":              public,
	"GET /api/statuspages/{statuspageSlug}/incidents":             signedIn,
	"GET /api/statuspages/{statuspageSlug}/schedule-maintenances": signedIn,
	"GET /api/services/{serviceSlug}/components":                  signedIn,
	"GET /api/incidents/{incidentId}":                             signedIn,
	"GET /api/scheduled-maintenances/{maintenanceId}":             signedIn,

	"GET /api/views":                                        roles.ViewsGet,
	"POST /api/views":                                       roles.ViewsManage,
	"POST /api/views/default":                               roles.ViewsGet,
	"GET /api/views/{publicId}":                             roles.ViewsGet,
	"PUT /api/views/{publicId}":                             roles.ViewsManage,
	"DELETE /api/views/{publicId}":                          roles.ViewsManage,
	"GET /api/views/{publicId}/view-services":               roles.ViewsGet,
	"GET /api/views/{publicId}/unconfigured-services":       roles.ViewsGet,
	"POST /api/views/{publicId}/services":                   roles.ViewsManage,
	"GET /api/views/{publicId}/services/{serviceId}":        roles.ViewsGet,
	"PUT /api/views/{publicId}/services/{serviceId}":        roles.ViewsManage,
	"DELETE /api/views/{publicId}/services/{serviceId}":     roles.ViewsManage,
	"GET /api/views/{publicId}/overview":                    roles.ViewsGet,
	"GET /api/views/{publicId}/services/{serviceId}/status": roles.ViewsGet,

	"GET /api/views/{publicId}/notifications":                     roles.NotificationsGet,
	"POST /api/views/{publicId}/notifications":                    roles.NotificationsManage,
	"PUT /api/views/{publicId}/notifications/{notificationId}":    roles.NotificationsManage,
	"DELETE /api/views/{publicId}/notifications/{notificationId}": roles.NotificationsManage,
}

type requestKey struct{}

// request is what the middleware hands to the handlers.
type request struct {
	w       http.ResponseWriter
	r       *http.Request
	user    users.User // zero on public routes
	session users.CurrentSession
}

func current(ctx context.Context) request {
	req, _ := ctx.Value(requestKey{}).(request)
	return req
}

func bearerToken(r *http.Request) (string, bool) {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	return strings.TrimSpace(token), strings.EqualFold(scheme, "Bearer")
}

// isOwnAccountRoute covers what only a person has.
func isOwnAccountRoute(route string) bool {
	return route == "/api/auth/logout" || route == "/api/profile" || strings.HasPrefix(route, "/api/profile/")
}

// Auth is the one place requests are authenticated and authorised. It runs on
// every route of the generated router.
func (h Handler) Auth(writeError func(http.ResponseWriter, *http.Request, error)) api.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// The pattern, not the path: /api//profile is routed to /api/profile too.
			route := chi.RouteContext(r.Context()).RoutePattern()
			permission, listed := routePermissions[r.Method+" "+route]
			if !listed {
				writeError(w, r, apperrors.ForbiddenError("forbidden", nil))
				return
			}

			req := request{w: w, r: r}
			limit := int64(maxBodyBytes)
			if permission == public {
				limit = maxPublicBodyBytes
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			if permission != public {
				var err error
				if token, ok := bearerToken(r); ok {
					// Never falls back to the cookie.
					req.user, err = h.UsersCmd.Authenticate(r.Context(), token)
					if err == nil && isOwnAccountRoute(route) {
						err = apperrors.ForbiddenError("API users have no profile or session", nil)
					}
				} else if req.session, err = h.Sessions.Get(w, r); err == nil {
					req.user, err = h.AccountCmd.CurrentUser(r.Context(), req.session.UserID)
				}
				if err != nil {
					writeError(w, r, err)
					return
				}
				if permission != signedIn && !req.user.Role.Can(permission) {
					writeError(w, r, apperrors.ForbiddenError("you do not have permission to do this", nil))
					return
				}
			}

			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestKey{}, req)))
		})
	}
}
