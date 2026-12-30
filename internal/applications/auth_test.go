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
	"github.com/yash492/statusy/schema"
)

const password = "correct horse battery"

type env struct {
	t      *testing.T
	db     *pgxpool.Pool
	server *httptest.Server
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

	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	require.NoError(t, schema.MigrateFs(db, lg))
	_, err = db.Exec(ctx, "TRUNCATE sessions, users, roles, views RESTART IDENTITY CASCADE")
	require.NoError(t, err)

	cfg := config.AuthConfig{SessionDuration: time.Hour}
	if len(auth) > 0 {
		cfg = auth[0]
	}
	app, err := applications.NewServerApplication(applications.NewServerDeps(lg, db, db, cfg))
	require.NoError(t, err)
	server := httptest.NewServer(app.Router())
	t.Cleanup(server.Close)

	return &env{t: t, db: db, server: server}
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

func (e *env) login(email, pass string) *client {
	c := e.client()
	c.expect(200, "POST", "/api/auth/login", map[string]any{"email": email, "password": pass})
	return c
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
	require.Greater(e.t, len(routes), 30)
	return routes
}

func concrete(route string) (method, path string) {
	method, path, _ = strings.Cut(route, " ")
	path = strings.NewReplacer(
		"{userId}", "999", "{roleId}", "999", "{serviceId}", "999", "{notificationId}", "999",
		"{sessionHash}", "nope", "{publicId}", "nope", "{statuspageSlug}", "nope", "{serviceSlug}", "nope",
	).Replace(path)
	return method, path
}

var publicRoutes = map[string]bool{
	"GET /api/auth/status": true,
	"POST /api/auth/setup": true,
	"POST /api/auth/login": true,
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
	admin.expect(204, "DELETE", right, nil)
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
