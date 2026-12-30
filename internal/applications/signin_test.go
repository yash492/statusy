package applications_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yash492/statusy/internal/applications"
)

func code(t *testing.T, secret string, offset time.Duration) string {
	c, err := totp.GenerateCode(secret, time.Now().Add(offset))
	require.NoError(t, err)
	return c
}

// wrongCode is none of the codes currently accepted.
func wrongCode(t *testing.T, secret string) string {
	for i := range 10 {
		c := strings.Repeat(fmt.Sprint(i), 6)
		if c != code(t, secret, -30*time.Second) && c != code(t, secret, 0) && c != code(t, secret, 30*time.Second) {
			return c
		}
	}
	t.Fatal("no wrong code")
	return ""
}

// enableTOTP turns two-factor on, confirming with the previous step's code so
// that the current one is still unused. It returns the code it used.
func enableTOTP(t *testing.T, c *client) (secret, used string) {
	c.expect(400, "POST", "/api/profile/totp", map[string]any{"current_password": "wrong password"})
	setup := c.expect(200, "POST", "/api/profile/totp", map[string]any{"current_password": password}).json(t)
	secret = setup["secret"].(string)
	assert.Contains(t, setup["otpauth_url"], "otpauth://totp/Statusy:")
	assert.Equal(t, false, c.expect(200, "GET", "/api/profile", nil).json(t)["totp_enabled"], "not on until confirmed")
	c.expect(400, "POST", "/api/profile/totp/confirm", map[string]any{"code": wrongCode(t, secret)})
	used = code(t, secret, -30*time.Second)
	c.expect(204, "POST", "/api/profile/totp/confirm", map[string]any{"code": used})
	assert.Equal(t, true, c.expect(200, "GET", "/api/profile", nil).json(t)["totp_enabled"])
	c.expect(409, "POST", "/api/profile/totp", map[string]any{"current_password": password})
	return secret, used
}

func TestTOTP(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	id := admin.createUser("u@example.com", 3)
	user := e.login("u@example.com", password)
	secret, used := enableTOTP(t, user)

	start := func() *client {
		c := e.client()
		res := c.expect(202, "POST", "/api/auth/login", map[string]any{"email": "u@example.com", "password": password})
		assert.Equal(t, true, res.json(t)["two_factor_required"])
		assert.Contains(t, res.header.Get("Set-Cookie"), "HttpOnly")
		assert.NotContains(t, res.header.Get("Set-Cookie"), "session=")
		return c
	}
	sessions := func() (n int) {
		require.NoError(t, e.db.QueryRow(context.Background(), "SELECT count(*) FROM sessions WHERE data->>'user_id' = $1", fmt.Sprint(id)).Scan(&n))
		return n
	}
	before := sessions()

	// A pending sign-in is not signed in, on any route.
	pending := start()
	for _, route := range e.apiRoutes() {
		if publicRoutes[route] {
			continue
		}
		method, path := concrete(route)
		assert.Equal(t, 401, pending.do(method, path, map[string]any{}).status, route)
	}
	assert.Equal(t, before, sessions())

	// The code used to confirm is refused.
	pending.expect(401, "POST", "/api/auth/login/totp", map[string]any{"code": used})
	current := code(t, secret, 0)
	me := pending.expect(200, "POST", "/api/auth/login/totp", map[string]any{"code": current}).json(t)
	assert.Equal(t, "password", me["method"])
	pending.expect(200, "GET", "/api/profile", nil)
	// Used once.
	res := start().expect(401, "POST", "/api/auth/login/totp", map[string]any{"code": current})
	assert.Equal(t, "that code is not right", res.json(t)["message"])
	e.client().expect(401, "POST", "/api/auth/login/totp", map[string]any{"code": current})

	// Five attempts per sign-in.
	tries := start()
	for range 5 {
		tries.expect(401, "POST", "/api/auth/login/totp", map[string]any{"code": wrongCode(t, secret)})
	}
	res = tries.expect(401, "POST", "/api/auth/login/totp", map[string]any{"code": code(t, secret, 30*time.Second)})
	assert.Equal(t, "sign-in expired, start again", res.json(t)["message"])

	// And ten a minute per user, however often they start again.
	again := start()
	var limited bool
	for range 5 {
		if again.do("POST", "/api/auth/login/totp", map[string]any{"code": wrongCode(t, secret)}).status == 429 {
			limited = true
		}
	}
	assert.True(t, limited)

	// Reset by a user manager: sessions end and sign-in needs no code.
	got := admin.expect(200, "GET", fmt.Sprintf("/api/users/%d", id), nil).json(t)
	assert.Equal(t, true, got["totp_enabled"])
	abandoned := start()
	admin.expect(204, "DELETE", fmt.Sprintf("/api/users/%d/sign-in-methods", id), nil)
	pending.expect(401, "GET", "/api/profile", nil)
	abandoned.expect(401, "POST", "/api/auth/login/totp", map[string]any{"code": code(t, secret, 30*time.Second)})
	user = e.login("u@example.com", password)

	// The secret is never sent again.
	assert.NotContains(t, admin.expect(200, "GET", "/api/users", nil).body, secret)
	assert.NotContains(t, e.logs.String(), secret)

	// Turning it off needs the password; the CLI reset works too. A second user,
	// as the first has used up this minute's password attempts.
	other := admin.createUser("v@example.com", 3)
	second := e.login("v@example.com", password)
	turnOn := func() {
		_, err := e.db.Exec(context.Background(), "INSERT INTO user_totp (user_id, secret, confirmed) VALUES ($1, $2, true)", other, secret)
		require.NoError(t, err)
	}
	turnOn()
	second.expect(400, "DELETE", "/api/profile/totp", map[string]any{"current_password": "wrong password"})
	second.expect(204, "DELETE", "/api/profile/totp", map[string]any{"current_password": password})
	e.login("v@example.com", password)

	turnOn()
	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	require.NoError(t, applications.RunCommand(context.Background(), lg, e.db, e.db, []string{"reset-sign-in", " V@example.com "}))
	second.expect(401, "GET", "/api/profile", nil)
	e.login("v@example.com", password)

	// Disabling the user ends a pending sign-in.
	turnOn()
	pending = e.client()
	pending.expect(202, "POST", "/api/auth/login", map[string]any{"email": "v@example.com", "password": password})
	admin.expect(200, "PUT", fmt.Sprintf("/api/users/%d", other), map[string]any{"name": "V", "email": "v@example.com", "role_id": 3, "status": "disabled"})
	pending.expect(401, "POST", "/api/auth/login/totp", map[string]any{"code": code(t, secret, 0)})
}

func TestPasswordsUseCost12(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	id := admin.createUser("u@example.com", 3)
	ctx := context.Background()
	hash := func() (h string) {
		require.NoError(t, e.db.QueryRow(ctx, "SELECT password FROM users WHERE id = $1", id).Scan(&h))
		return h
	}
	assert.True(t, strings.HasPrefix(hash(), "$2a$12$"), hash())
	admin.expect(200, "PUT", fmt.Sprintf("/api/users/%d", id), map[string]any{"name": "U", "email": "u@example.com", "role_id": 3, "status": "enabled", "password": "another password"})
	assert.True(t, strings.HasPrefix(hash(), "$2a$12$"))
	user := e.login("u@example.com", "another password")
	user.expect(204, "PUT", "/api/profile/password", map[string]any{"current_password": "another password", "new_password": password})
	assert.True(t, strings.HasPrefix(hash(), "$2a$12$"))

	// Hashes made at the old cost still work.
	_, err := e.db.Exec(ctx, "UPDATE users SET password = crypt($2, gen_salt('bf', 6)) WHERE id = $1", id, password)
	require.NoError(t, err)
	e.login("u@example.com", password)
}
