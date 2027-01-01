package applications_test

// HTTP-level tests of authentication and authorization. They need a Postgres
// with PGMQ installed, named by STATUSY_TEST_DATABASE_URL, and they TRUNCATE
// its auth and view tables, so the database name must contain "test".

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yash492/statusy/internal/applications"
	"github.com/yash492/statusy/internal/config"
	"github.com/yash492/statusy/internal/domain/roles"
	"github.com/yash492/statusy/schema"
)

const password = "correct horse battery"

type env struct {
	t      *testing.T
	db     *pgxpool.Pool
	server *httptest.Server
	logs   *logBuffer
}

func newEnv(t *testing.T, auth ...config.AuthConfig) *env {
	t.Helper()
	url := os.Getenv("STATUSY_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("STATUSY_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	require.NoError(t, err)
	t.Cleanup(db.Close)
	require.Contains(t, db.Config().ConnConfig.Database, "test", "refusing to truncate a database not named for tests")

	logs := &logBuffer{}
	lg := slog.New(slog.NewTextHandler(logs, nil))
	require.NoError(t, schema.MigrateFs(db, lg))
	_, err = db.Exec(ctx, "TRUNCATE sessions, users, roles, views, settings RESTART IDENTITY CASCADE")
	require.NoError(t, err)

	cfg := config.AuthConfig{SessionDuration: time.Hour}
	if len(auth) > 0 {
		cfg = auth[0]
	}
	app, err := applications.NewServerApplication(applications.NewServerDeps(lg, db, db, cfg))
	require.NoError(t, err)
	server := httptest.NewServer(app.Router())
	t.Cleanup(server.Close)

	return &env{t: t, db: db, server: server, logs: logs}
}

// logBuffer keeps what the app logs, so tests can look for leaked secrets.
type logBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// client is one browser.
type client struct {
	env  *env
	http *http.Client
}

func (e *env) client() *client {
	jar, err := cookiejar.New(nil)
	require.NoError(e.t, err)
	return &client{env: e, http: &http.Client{Jar: jar}}
}

type response struct {
	status int
	body   string
	header http.Header
}

func (r response) json(t *testing.T) map[string]any {
	t.Helper()
	var v map[string]any
	require.NoError(t, json.Unmarshal([]byte(r.body), &v), r.body)
	return v
}

func (c *client) do(method, path string, body any) response {
	t := c.env.t
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.env.server.URL+path, reader)
	require.NoError(t, err)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Chrome/140 Safari/537.36")
	res, err := c.http.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	out, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return response{status: res.StatusCode, body: string(out), header: res.Header}
}

// expect makes a request that must end with status.
func (c *client) expect(status int, method, path string, body any) response {
	c.env.t.Helper()
	res := c.do(method, path, body)
	require.Equal(c.env.t, status, res.status, "%s %s: %s", method, path, res.body)
	return res
}

// setup runs first-run setup and returns the Super Admin's browser.
func (e *env) setup() *client {
	admin := e.client()
	admin.expect(200, "POST", "/api/auth/setup", map[string]any{"name": "Admin", "email": "admin@example.com", "password": password})
	return admin
}

func (c *client) createRole(name string, permissions ...string) int {
	res := c.expect(200, "POST", "/api/roles", map[string]any{"name": name, "permissions": append([]string{}, permissions...)})
	return int(res.json(c.env.t)["id"].(float64))
}

func userBody(email string, roleID int) map[string]any {
	return map[string]any{"name": "User", "email": email, "password": password, "role_id": roleID, "status": "enabled"}
}

func (c *client) createUser(email string, roleID int) int {
	res := c.expect(200, "POST", "/api/users", userBody(email, roleID))
	return int(res.json(c.env.t)["id"].(float64))
}

func (e *env) login(email, pass string) *client {
	c := e.client()
	c.expect(200, "POST", "/api/auth/login", map[string]any{"email": email, "password": pass})
	return c
}

// userWith signs in a new user whose role holds exactly permissions.
func (e *env) userWith(admin *client, name string, permissions ...string) (*client, int) {
	roleID := admin.createRole(name, permissions...)
	email := strings.ReplaceAll(name, ":", "-") + "@example.com"
	id := admin.createUser(email, roleID)
	return e.login(email, password), id
}

// apiRoutes walks the real router, so routes added later are covered.
func (e *env) apiRoutes() []string {
	app, err := applications.NewServerApplication(applications.NewServerDeps(slog.New(slog.NewTextHandler(io.Discard, nil)), e.db, e.db, config.AuthConfig{SessionDuration: time.Hour}))
	require.NoError(e.t, err)
	var routes []string
	err = chi.Walk(app.Router().(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		// /api and /api/* are the JSON 404 fallbacks.
		if strings.HasPrefix(route, "/api/") && route != "/api/*" {
			routes = append(routes, method+" "+route)
		}
		return nil
	})
	require.NoError(e.t, err)
	require.Greater(e.t, len(routes), 40)
	return routes
}

func concrete(route string) (method, path string) {
	method, path, _ = strings.Cut(route, " ")
	path = strings.NewReplacer(
		"{userId}", "999", "{roleId}", "999", "{serviceId}", "999", "{notificationId}", "999",
		"{sessionHash}", "nope", "{incidentId}", "999", "{maintenanceId}", "999", "{passkeyId}", "999", "{publicId}", "nope", "{statuspageSlug}", "nope", "{serviceSlug}", "nope",
	).Replace(path)
	return method, path
}

var publicRoutes = map[string]bool{
	"GET /api/auth/status": true,
	"POST /api/auth/setup": true,
	"POST /api/auth/login": true,

	"GET /api/auth/oidc/login":      true,
	"GET /api/auth/oidc/callback":   true,
	"POST /api/auth/login/totp":     true,
	"POST /api/auth/passkey/begin":  true,
	"POST /api/auth/passkey/finish": true,

	"GET /api/statuspages/{statuspageSlug}/feed.atom": true,
	"GET /api/statuspages/{statuspageSlug}/feed.rss":  true,
}

// permissionFor is written out independently of the server's own table.
func permissionFor(method, route string) string {
	write := method != "GET" && route != "/api/views/default"
	pick := func(area string) string {
		if write {
			return area + ":manage"
		}
		return area + ":get"
	}
	switch {
	case route == "/api/settings/oidc" && write:
		return "super admin only"
	case route == "/api/settings/oidc":
		return "settings:get"
	case strings.HasSuffix(route, "{userId}/token"), strings.HasSuffix(route, "/sign-in-methods"):
		return "users:manage"
	case strings.Contains(route, "/notifications"):
		return pick("notifications")
	case strings.HasPrefix(route, "/api/views"):
		return pick("views")
	case strings.HasSuffix(route, "{userId}/sessions"):
		return "users:manage"
	case strings.HasPrefix(route, "/api/users"):
		return pick("users")
	case strings.HasPrefix(route, "/api/roles"):
		return pick("roles")
	}
	return "" // any signed-in user
}

func TestNoSessionIsRejectedOnEveryRouteButPublicOnes(t *testing.T) {
	e := newEnv(t)
	e.setup()

	anonymous := e.client()
	forged := e.client()
	for _, route := range e.apiRoutes() {
		method, path := concrete(route)
		res := anonymous.do(method, path, map[string]any{})
		if publicRoutes[route] {
			// Login answers 401 itself; what matters is that no session was asked for.
			assert.NotEqual(t, 403, res.status, "%s: %s", route, res.body)
			assert.NotContains(t, res.body, "not signed in", route)
			continue
		}
		assert.Equal(t, 401, res.status, "%s: %s", route, res.body)
		assert.Contains(t, res.body, `"code":"UNAUTHORIZED"`, route)

		req, err := http.NewRequest(method, e.server.URL+path, nil)
		require.NoError(t, err)
		req.AddCookie(&http.Cookie{Name: "session", Value: strings.Repeat("a", 64)})
		forgedRes, err := forged.http.Do(req)
		require.NoError(t, err)
		forgedRes.Body.Close()
		assert.Equal(t, 401, forgedRes.StatusCode, route)
	}
}

func TestEveryPermissionIsEnforced(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	routes := e.apiRoutes()

	covered := map[string]bool{}
	for _, permission := range roles.Permissions {
		var others []string
		for _, p := range roles.Permissions {
			if p != permission {
				others = append(others, p)
			}
		}
		// Everything but this permission, and only this permission.
		without, _ := e.userWith(admin, "without-"+permission, others...)
		only, _ := e.userWith(admin, "only-"+permission, permission)

		for _, route := range routes {
			method, full, _ := strings.Cut(route, " ")
			if publicRoutes[route] || permissionFor(method, full) != permission {
				continue
			}
			covered[permission] = true
			_, path := concrete(route)

			res := without.do(method, path, map[string]any{})
			assert.Equal(t, 403, res.status, "%s without %s: %s", route, permission, res.body)
			assert.Contains(t, res.body, `"code":"FORBIDDEN"`, route)

			res = only.do(method, path, map[string]any{})
			assert.NotContains(t, []int{401, 403}, res.status, "%s with only %s: %s", route, permission, res.body)
		}
	}
	for _, p := range roles.Permissions {
		assert.True(t, covered[p], "no route checks %s", p)
	}

	// Routes that only need a session are open to a role with no permissions.
	nobody, _ := e.userWith(admin, "nothing")
	for _, route := range routes {
		method, full, _ := strings.Cut(route, " ")
		if publicRoutes[route] || permissionFor(method, full) != "" || route == "POST /api/auth/logout" {
			continue
		}
		_, path := concrete(route)
		res := nobody.do(method, path, map[string]any{})
		assert.NotContains(t, []int{401, 403}, res.status, "%s: %s", route, res.body)
	}
}

func TestSetup(t *testing.T) {
	e := newEnv(t)
	anonymous := e.client()
	assert.Equal(t, true, anonymous.expect(200, "GET", "/api/auth/status", nil).json(t)["setup_required"])

	for _, bad := range []map[string]any{
		{"name": "", "email": "a@example.com", "password": password},
		{"name": "A", "email": "not-an-email", "password": password},
		{"name": "A", "email": "a@example.com", "password": "short"},
		{"name": "A", "email": "a@example.com", "password": strings.Repeat("x", 73)},
	} {
		anonymous.expect(400, "POST", "/api/auth/setup", bad)
	}

	// Simultaneous attempts: exactly one may win.
	const n = 8
	statuses := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			statuses[i] = e.client().do("POST", "/api/auth/setup", map[string]any{
				"name": "A", "email": fmt.Sprintf("a%d@example.com", i), "password": password,
			}).status
		})
	}
	wg.Wait()
	counts := map[int]int{}
	for _, s := range statuses {
		counts[s]++
	}
	assert.Equal(t, map[int]int{200: 1, 409: n - 1}, counts)

	anonymous.expect(409, "POST", "/api/auth/setup", map[string]any{"name": "B", "email": "b@example.com", "password": password})
	assert.Equal(t, false, anonymous.expect(200, "GET", "/api/auth/status", nil).json(t)["setup_required"])

	var users, roleCount int
	require.NoError(t, e.db.QueryRow(context.Background(), "SELECT (SELECT count(*) FROM users), (SELECT count(*) FROM roles)").Scan(&users, &roleCount))
	assert.Equal(t, 1, users)
	assert.Equal(t, 3, roleCount)
}

func TestSetupAddUserLoginLogout(t *testing.T) {
	e := newEnv(t)
	admin := e.client()
	me := admin.expect(200, "POST", "/api/auth/setup", map[string]any{"name": " Admin ", "email": " Admin@Example.COM ", "password": password}).json(t)
	assert.Equal(t, "admin@example.com", me["email"])
	assert.Equal(t, "Admin", me["name"])
	assert.Equal(t, map[string]any{"id": 1.0, "name": "Super Admin"}, me["role"])
	assert.Len(t, me["permissions"], len(roles.Permissions))
	assert.Equal(t, true, me["has_password"])
	admin.expect(200, "GET", "/api/profile", nil)

	list := admin.expect(200, "GET", "/api/roles", nil).json(t)["roles"].([]any)
	require.Len(t, list, 3)
	assert.Equal(t, "Member", list[1].(map[string]any)["name"])
	assert.Equal(t, []any{"views:get"}, list[2].(map[string]any)["permissions"])
	assert.Equal(t, 1.0, list[0].(map[string]any)["user_count"])
	assert.Equal(t, true, list[0].(map[string]any)["is_super_admin"])

	id := admin.createUser("new@example.com", 3)
	user := e.login("NEW@example.com ", password)
	assert.Equal(t, []any{"views:get"}, user.expect(200, "GET", "/api/profile", nil).json(t)["permissions"])
	got := admin.expect(200, "GET", fmt.Sprintf("/api/users/%d", id), nil).json(t)
	assert.NotEmpty(t, got["loggedin_at"])
	assert.NotContains(t, admin.expect(200, "GET", "/api/users", nil).body, "$2a$")

	assert.Equal(t, "New name", user.expect(200, "PUT", "/api/profile", map[string]any{"name": "New name"}).json(t)["name"])

	res := user.expect(204, "POST", "/api/auth/logout", nil)
	assert.Contains(t, res.header.Get("Set-Cookie"), "Path=/;", "the cookie is only cleared if the path matches")
	user.expect(401, "GET", "/api/profile", nil)
	var n int
	require.NoError(t, e.db.QueryRow(context.Background(), "SELECT count(*) FROM sessions WHERE data->>'user_id' = $1", fmt.Sprint(id)).Scan(&n))
	assert.Zero(t, n)
}

func TestCookie(t *testing.T) {
	e := newEnv(t, config.AuthConfig{SessionDuration: 48 * time.Hour, SecureCookies: true})
	res := e.client().expect(200, "POST", "/api/auth/setup", map[string]any{"name": "A", "email": "a@example.com", "password": password})
	cookie := res.header.Get("Set-Cookie")
	for _, want := range []string{"session=", "Path=/;", "Max-Age=172800", "HttpOnly", "Secure", "SameSite=Lax"} {
		assert.Contains(t, cookie, want)
	}
	value, _, _ := strings.Cut(strings.TrimPrefix(cookie, "session="), ";")
	assert.Len(t, value, 64)
}

func TestSessionExpiryAndPrune(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	ctx := context.Background()

	_, err := e.db.Exec(ctx, "UPDATE sessions SET created_at = now() - interval '2 hours'")
	require.NoError(t, err)
	admin.expect(401, "GET", "/api/profile", nil)

	app, err := applications.NewServerApplication(applications.NewServerDeps(slog.New(slog.NewTextHandler(io.Discard, nil)), e.db, e.db, config.AuthConfig{SessionDuration: time.Hour}))
	require.NoError(t, err)
	pruneCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { _ = app.Start(pruneCtx, "127.0.0.1:0") }()
	assert.Eventually(t, func() bool {
		var n int
		return e.db.QueryRow(ctx, "SELECT count(*) FROM sessions").Scan(&n) == nil && n == 0
	}, 5*time.Second, 50*time.Millisecond)
}

func TestLoginDoesNotRevealWhyItFailed(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	id := admin.createUser("off@example.com", 3)
	admin.expect(200, "PUT", fmt.Sprintf("/api/users/%d", id), map[string]any{"name": "Off", "email": "off@example.com", "role_id": 3, "status": "disabled"})

	attempt := func(email, pass string) response {
		return e.client().expect(401, "POST", "/api/auth/login", map[string]any{"email": email, "password": pass})
	}
	want := attempt("nobody@example.com", password).body
	assert.Equal(t, want, attempt("admin@example.com", "wrong password").body)
	assert.Equal(t, want, attempt("off@example.com", password).body)
	// bcrypt ignores bytes past 72, so a longer password must not match.
	long := admin.createUser("long@example.com", 3)
	full := strings.Repeat("p", 72)
	admin.expect(200, "PUT", fmt.Sprintf("/api/users/%d", long), map[string]any{"name": "L", "email": "long@example.com", "role_id": 3, "status": "enabled", "password": full})
	assert.Equal(t, want, attempt("long@example.com", full+"x").body)
	e.login("long@example.com", full)

	// An unknown email costs about as much as a wrong password.
	timing := func(email string) time.Duration {
		best := time.Hour
		for range 5 {
			start := time.Now()
			attempt(email, "wrong password")
			best = min(best, time.Since(start))
		}
		return best
	}
	known, unknown := timing("admin@example.com"), timing("ghost@example.com")
	t.Logf("wrong password %v, unknown email %v", known, unknown)
	assert.Greater(t, unknown, known/2)
}

func TestLoginThrottle(t *testing.T) {
	e := newEnv(t)
	e.setup()
	c := e.client()
	wrong := map[string]any{"email": "admin@example.com", "password": "wrong password"}
	for range 10 {
		c.expect(401, "POST", "/api/auth/login", wrong)
	}
	res := c.expect(429, "POST", "/api/auth/login", map[string]any{"email": " ADMIN@example.com", "password": password})
	assert.Equal(t, "RATE_LIMITED", res.json(t)["code"])
	// Per email, not global.
	c.expect(401, "POST", "/api/auth/login", map[string]any{"email": "other@example.com", "password": password})
}

func TestDisablingAndResettingEndAccessAtOnce(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	id := admin.createUser("u@example.com", 3)
	path := fmt.Sprintf("/api/users/%d", id)
	body := func(status string) map[string]any {
		return map[string]any{"name": "U", "email": "u@example.com", "role_id": 3, "status": status}
	}

	user := e.login("u@example.com", password)
	admin.expect(200, "PUT", path, body("enabled"))
	user.expect(200, "GET", "/api/profile", nil) // a plain edit keeps the session

	admin.expect(200, "PUT", path, body("disabled"))
	user.expect(401, "GET", "/api/profile", nil)
	admin.expect(200, "PUT", path, body("enabled"))
	user.expect(401, "GET", "/api/profile", nil) // re-enabling does not revive it

	user = e.login("u@example.com", password)
	reset := body("enabled")
	reset["password"] = "another password"
	admin.expect(200, "PUT", path, reset)
	user.expect(401, "GET", "/api/profile", nil)
	e.client().expect(401, "POST", "/api/auth/login", map[string]any{"email": "u@example.com", "password": password})
	user = e.login("u@example.com", "another password")

	// A user disabled behind the API's back is still rejected on the next request.
	_, err := e.db.Exec(context.Background(), "UPDATE users SET status = 'disabled' WHERE id = $1", id)
	require.NoError(t, err)
	user.expect(401, "GET", "/api/profile", nil)

	_, err = e.db.Exec(context.Background(), "UPDATE users SET status = 'enabled' WHERE id = $1", id)
	require.NoError(t, err)
	admin.expect(204, "DELETE", path, nil)
	user.expect(401, "GET", "/api/profile", nil)
}

func TestOwnPasswordAndSessions(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	id := admin.createUser("u@example.com", 3)
	first := e.login("u@example.com", password)
	second := e.login("u@example.com", password)

	sessions := func(c *client) []map[string]any {
		var out []map[string]any
		for _, s := range c.expect(200, "GET", "/api/profile/sessions", nil).json(t)["sessions"].([]any) {
			out = append(out, s.(map[string]any))
		}
		return out
	}
	list := sessions(first)
	require.Len(t, list, 2)
	var currentCount int
	var otherHash string
	for _, s := range list {
		assert.Len(t, s["id"], 64)
		assert.Equal(t, "macOS", s["os"])
		assert.Equal(t, "Chrome", s["browser"])
		assert.Equal(t, "password", s["method"])
		assert.Equal(t, "127.0.0.1", s["ip"])
		assert.NotEmpty(t, s["last_active"])
		if s["is_current"] == true {
			currentCount++
		} else {
			otherHash = s["id"].(string)
		}
	}
	assert.Equal(t, 1, currentCount)

	rows, err := e.db.Query(context.Background(), "SELECT id FROM sessions")
	require.NoError(t, err)
	body := first.expect(200, "GET", "/api/profile/sessions", nil).body
	for rows.Next() {
		var raw string
		require.NoError(t, rows.Scan(&raw))
		assert.NotContains(t, body, raw, "session IDs must never be returned")
	}

	// Only your own sessions can be ended.
	admin.expect(404, "DELETE", "/api/profile/sessions/"+otherHash, nil)
	first.expect(204, "DELETE", "/api/profile/sessions/"+otherHash, nil)
	second.expect(401, "GET", "/api/profile", nil)

	second = e.login("u@example.com", password)
	res := first.expect(400, "PUT", "/api/profile/password", map[string]any{"current_password": "wrong password", "new_password": "next password"})
	assert.Equal(t, "INVALID_INPUT", res.json(t)["code"])
	first.expect(400, "PUT", "/api/profile/password", map[string]any{"current_password": password, "new_password": "short"})
	first.expect(204, "PUT", "/api/profile/password", map[string]any{"current_password": password, "new_password": "next password"})
	first.expect(200, "GET", "/api/profile", nil)
	second.expect(401, "GET", "/api/profile", nil)
	second = e.login("u@example.com", "next password")

	// A new session on each login, even from a signed-in browser.
	second.expect(200, "POST", "/api/auth/login", map[string]any{"email": "u@example.com", "password": "next password"})
	assert.Len(t, sessions(second), 3)

	path := fmt.Sprintf("/api/users/%d/sessions", id)
	assert.Len(t, admin.expect(200, "GET", path, nil).json(t)["sessions"], 3)
	admin.expect(204, "DELETE", path, nil)
	first.expect(401, "GET", "/api/profile", nil)
	second.expect(401, "GET", "/api/profile", nil)
	admin.expect(404, "DELETE", "/api/users/999/sessions", nil)
}

func TestEscalationRules(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	managerPerms := []string{"views:get", "users:get", "users:manage", "roles:get", "roles:manage"}
	manager, managerID := e.userWith(admin, "manager", managerPerms...)
	strongRole := admin.createRole("strong", "notifications:manage")
	strongID := admin.createUser("strong@example.com", strongRole)
	weakRole := admin.createRole("weak", "views:get")

	// Only a Super Admin may touch a Super Admin or assign the role.
	manager.expect(403, "POST", "/api/users", userBody("x@example.com", 1))
	manager.expect(403, "PUT", "/api/users/1", map[string]any{"name": "Admin", "email": "admin@example.com", "role_id": 1, "status": "enabled"})
	manager.expect(403, "PUT", "/api/users/1", map[string]any{"name": "Admin", "email": "admin@example.com", "role_id": weakRole, "status": "enabled", "password": "taken over!"})
	manager.expect(403, "DELETE", "/api/users/1", nil)
	manager.expect(403, "DELETE", "/api/users/1/sessions", nil)
	manager.expect(403, "PUT", fmt.Sprintf("/api/users/%d", managerID), userBody("manager@example.com", 1))
	admin.expect(200, "GET", "/api/profile", nil)

	// No handing out permissions you lack.
	strongUser := e.login("strong@example.com", password)
	manager.expect(403, "POST", "/api/users", userBody("x@example.com", strongRole))
	reset := userBody("strong@example.com", strongRole)
	reset["password"] = "taken over!"
	manager.expect(403, "PUT", fmt.Sprintf("/api/users/%d", strongID), reset)
	// Nor by giving them a weaker role in the same request.
	reset["role_id"] = weakRole
	manager.expect(403, "PUT", fmt.Sprintf("/api/users/%d", strongID), reset)
	manager.expect(403, "DELETE", fmt.Sprintf("/api/users/%d", strongID), nil)
	manager.expect(403, "DELETE", fmt.Sprintf("/api/users/%d/sessions", strongID), nil)
	strongUser.expect(200, "GET", "/api/profile", nil)
	manager.expect(403, "POST", "/api/roles", map[string]any{"name": "sneaky", "permissions": []string{"notifications:get"}})
	manager.expect(403, "PUT", fmt.Sprintf("/api/roles/%d", weakRole), map[string]any{"name": "weak", "permissions": []string{"notifications:get"}})
	manager.expect(403, "PUT", fmt.Sprintf("/api/roles/%d", strongRole), map[string]any{"name": "strong", "permissions": []string{}})

	unused := admin.createRole("unused", "notifications:manage")
	res := manager.expect(403, "DELETE", fmt.Sprintf("/api/roles/%d", unused), nil)
	assert.Equal(t, "FORBIDDEN", res.json(t)["code"])
	// Also while in use, where a 409 would otherwise apply.
	manager.expect(403, "DELETE", fmt.Sprintf("/api/roles/%d", strongRole), nil)
	admin.expect(204, "DELETE", fmt.Sprintf("/api/roles/%d", unused), nil)
	manager.expect(204, "DELETE", fmt.Sprintf("/api/roles/%d", admin.createRole("spare", "views:get")), nil)
	manager.expect(404, "DELETE", "/api/roles/999", nil)

	// Within your own permissions is fine.
	weakID := manager.createUser("ok@example.com", weakRole)
	weakUser := e.login("ok@example.com", password)
	manager.expect(204, "DELETE", fmt.Sprintf("/api/users/%d/sessions", weakID), nil)
	weakUser.expect(401, "GET", "/api/profile", nil)
	manager.expect(204, "DELETE", fmt.Sprintf("/api/users/%d", weakID), nil)
	manager.expect(200, "POST", "/api/roles", map[string]any{"name": "ok", "permissions": []string{"users:get"}})
	manager.expect(200, "PUT", fmt.Sprintf("/api/roles/%d", weakRole), map[string]any{"name": "weak", "permissions": []string{"users:get", "views:get"}})

	// The Super Admin role is fixed, even for a Super Admin.
	for _, c := range []*client{admin, manager} {
		c.expect(409, "PUT", "/api/roles/1", map[string]any{"name": "x", "permissions": []string{}})
		c.expect(409, "DELETE", "/api/roles/1", nil)
	}
}

func TestLastSuperAdmin(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	self := func(roleID int, status string) map[string]any {
		return map[string]any{"name": "Admin", "email": "admin@example.com", "role_id": roleID, "status": status}
	}
	admin.expect(409, "PUT", "/api/users/1", self(3, "enabled"))
	admin.expect(409, "PUT", "/api/users/1", self(1, "disabled"))
	admin.expect(409, "DELETE", "/api/users/1", nil)

	// A disabled Super Admin does not count.
	disabled := userBody("off@example.com", 1)
	disabled["status"] = "disabled"
	admin.expect(200, "POST", "/api/users", disabled)
	res := admin.expect(409, "PUT", "/api/users/1", self(3, "enabled"))
	assert.Contains(t, res.body, "last enabled Super Admin")

	// With a second one, demoting is allowed; disabling or deleting yourself is not.
	secondID := admin.createUser("second@example.com", 1)
	second := e.login("second@example.com", password)
	admin.expect(409, "PUT", "/api/users/1", self(1, "disabled"))
	admin.expect(409, "DELETE", "/api/users/1", nil)

	// Two Super Admins demoting each other at once: only one may succeed.
	for range 10 {
		_, err := e.db.Exec(context.Background(), "UPDATE users SET role_id = 1 WHERE id IN (1, $1)", secondID)
		require.NoError(t, err)
		var wg sync.WaitGroup
		wg.Go(func() {
			admin.do("PUT", fmt.Sprintf("/api/users/%d", secondID), map[string]any{"name": "S", "email": "second@example.com", "role_id": 3, "status": "enabled"})
		})
		wg.Go(func() { second.do("PUT", "/api/users/1", self(3, "enabled")) })
		wg.Wait()
		var n int
		require.NoError(t, e.db.QueryRow(context.Background(), "SELECT count(*) FROM users WHERE role_id = 1 AND status = 'enabled'").Scan(&n))
		require.GreaterOrEqual(t, n, 1)
	}
}

func TestRolesAndUsersErrors(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	roleID := admin.createRole("temp", "views:manage", "views:get", "views:get")
	list := admin.expect(200, "GET", "/api/roles", nil).json(t)["roles"].([]any)
	assert.Equal(t, []any{"views:get", "views:manage"}, list[3].(map[string]any)["permissions"])

	admin.expect(409, "POST", "/api/roles", map[string]any{"name": "temp", "permissions": []string{}})
	admin.expect(400, "POST", "/api/roles", map[string]any{"name": "bad", "permissions": []string{"everything"}})
	admin.expect(409, "POST", "/api/users", userBody("ADMIN@example.com", roleID))
	admin.expect(400, "POST", "/api/users", userBody("x@example.com", 999))
	admin.expect(404, "GET", "/api/users/999", nil)
	admin.expect(404, "DELETE", "/api/users/999", nil)
	admin.expect(404, "PUT", "/api/roles/999", map[string]any{"name": "x", "permissions": []string{}})
	admin.expect(400, "GET", "/api/users/abc", nil)

	id := admin.createUser("x@example.com", roleID)
	res := admin.expect(409, "DELETE", fmt.Sprintf("/api/roles/%d", roleID), nil)
	assert.Equal(t, "CONFLICT", res.json(t)["code"])

	// A change to the role applies to signed-in users at once.
	user := e.login("x@example.com", password)
	user.expect(200, "GET", "/api/views", nil)
	admin.expect(200, "PUT", fmt.Sprintf("/api/roles/%d", roleID), map[string]any{"name": "temp", "permissions": []string{}})
	user.expect(403, "GET", "/api/views", nil)

	admin.expect(204, "DELETE", fmt.Sprintf("/api/users/%d", id), nil)
	admin.expect(204, "DELETE", fmt.Sprintf("/api/roles/%d", roleID), nil)
	// Member and Viewer are ordinary roles.
	admin.expect(204, "DELETE", "/api/roles/2", nil)
}

func TestNotificationsAreScopedToTheirView(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	view := func(name string) string {
		return admin.expect(200, "POST", "/api/views", map[string]any{"name": name, "description": ""}).json(t)["public_id"].(string)
	}
	mine, other := view("mine"), view("other")
	body := map[string]any{"name": "hook", "type": "webhook", "config": map[string]any{"url": "https://example.com"}}
	id := int(admin.expect(200, "POST", "/api/views/"+mine+"/notifications", body).json(t)["id"].(float64))

	wrong := fmt.Sprintf("/api/views/%s/notifications/%d", other, id)
	missing := fmt.Sprintf("/api/views/nope/notifications/%d", id)
	body["name"] = "changed"
	for _, path := range []string{wrong, missing} {
		admin.expect(404, "PUT", path, body)
		admin.expect(404, "DELETE", path, nil)
	}
	list := admin.expect(200, "GET", "/api/views/"+mine+"/notifications", nil)
	assert.Contains(t, list.body, `"name":"hook"`)

	right := fmt.Sprintf("/api/views/%s/notifications/%d", mine, id)
	admin.expect(200, "PUT", right, body)
	admin.expect(409, "POST", "/api/views/"+mine+"/notifications", body)
	admin.expect(204, "DELETE", right, nil)
	// The name is free again.
	admin.expect(200, "POST", "/api/views/"+mine+"/notifications", body)
	admin.expect(404, "DELETE", right, nil)
}

func TestUnknownAPIPathsAndCORS(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	for _, r := range []string{"GET /api", "GET /api/", "GET /api/nope", "POST /api/views/x/nope/y", "PATCH /api/users", "GET /api/users/1/nope"} {
		method, path, _ := strings.Cut(r, " ")
		res := c.expect(404, method, path, nil)
		assert.Equal(t, "application/json", res.header.Get("Content-Type"), r)
		assert.Equal(t, "NOT_FOUND", res.json(t)["code"], r)
	}

	req, err := http.NewRequest("OPTIONS", e.server.URL+"/api/auth/login", nil)
	require.NoError(t, err)
	req.Header.Set("Origin", "http://evil.example")
	req.Header.Set("Access-Control-Request-Method", "POST")
	res, err := c.http.Do(req)
	require.NoError(t, err)
	res.Body.Close()
	assert.Empty(t, res.Header.Get("Access-Control-Allow-Origin"))
}

func TestMigrationDownAndUp(t *testing.T) {
	e := newEnv(t)
	db := stdlib.OpenDBFromPool(e.db)
	// MigrateFs has already pointed goose at the embedded migrations.
	require.NoError(t, goose.DownTo(db, ".", 24))
	var exists bool
	require.NoError(t, e.db.QueryRow(context.Background(), "SELECT to_regclass('users') IS NOT NULL").Scan(&exists))
	assert.False(t, exists)
	require.NoError(t, goose.Up(db, "."))
}

func TestManyLoginsDoNotTakeEveryConnection(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()

	const logins = 80
	statuses := make(chan int, logins)
	for i := range logins {
		go func() {
			body := fmt.Sprintf(`{"email":"nobody%d@example.com","password":"wrong password"}`, i)
			res, err := http.Post(e.server.URL+"/api/auth/login", "application/json", strings.NewReader(body))
			if err != nil {
				statuses <- 0
				return
			}
			res.Body.Close()
			statuses <- res.StatusCode
		}()
	}

	seen := map[int]int{}
	for range logins {
		// Everyone else is still served meanwhile.
		admin.expect(200, "GET", "/api/profile", nil)
		seen[<-statuses]++
	}
	assert.Equal(t, logins, seen[401]+seen[429], "%v", seen)
	assert.Positive(t, seen[429], "%v", seen)
	assert.Positive(t, seen[401], "%v", seen)
}

func TestOtherSitesCannotMakeChanges(t *testing.T) {
	e := newEnv(t)
	send := func(method, path string, headers map[string]string) *http.Response {
		req, err := http.NewRequest(method, e.server.URL+path, strings.NewReader("{}"))
		require.NoError(t, err)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		res.Body.Close()
		return res
	}

	const login = "/api/auth/login"
	assert.Equal(t, 403, send("POST", login, map[string]string{"Sec-Fetch-Site": "cross-site"}).StatusCode)
	assert.Equal(t, 403, send("POST", login, map[string]string{"Sec-Fetch-Site": "same-site"}).StatusCode)
	assert.Equal(t, 403, send("POST", login, map[string]string{"Origin": "https://evil.example.com"}).StatusCode)
	assert.Equal(t, 401, send("POST", login, map[string]string{"Sec-Fetch-Site": "same-origin"}).StatusCode)
	assert.Equal(t, 401, send("POST", login, nil).StatusCode)

	// Arriving from another site is fine: the SSO callback does.
	res := send("GET", "/api/auth/status", map[string]string{"Sec-Fetch-Site": "cross-site"})
	assert.Equal(t, 200, res.StatusCode)
	assert.Equal(t, "no-store", res.Header.Get("Cache-Control"))
	assert.Equal(t, "nosniff", res.Header.Get("X-Content-Type-Options"))
}

func TestOwnSignInIsChangedFromTheProfile(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	admin.expect(409, "PUT", "/api/users/1", map[string]any{"name": "Admin", "email": "admin@example.com", "role_id": 1, "status": "enabled", "password": "another password"})
	admin.expect(409, "DELETE", "/api/users/1/sign-in-methods", nil)
	admin.expect(400, "POST", "/api/users", userBody("admin\u212a@example.com", 1))
}
