package applications_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yash492/statusy/internal/applications"
	"github.com/yash492/statusy/internal/config"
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

// bearer makes a request with only a token, or with a token and c's cookies.
func (c *client) bearer(token, method, path string) response {
	t := c.env.t
	req, err := http.NewRequest(method, c.env.server.URL+path, strings.NewReader("{}"))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := c.http.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return response{status: res.StatusCode, body: string(body), header: res.Header}
}

func TestAPIUsers(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	anonymous := e.client()

	res := admin.expect(200, "POST", "/api/users", map[string]any{"type": "api", "name": "CI", "role_id": 3, "status": "enabled"}).json(t)
	token := res["token"].(string)
	id := int(res["id"].(float64))
	assert.Len(t, token, 43)
	assert.Equal(t, "api", res["type"])
	assert.NotContains(t, res, "email")
	admin.expect(400, "POST", "/api/users", map[string]any{"type": "api", "name": "CI", "role_id": 3, "status": "enabled", "password": password})
	admin.expect(400, "POST", "/api/users", map[string]any{"type": "robot", "name": "CI", "role_id": 3, "status": "enabled"})
	// A second API user: no email does not clash.
	admin.expect(200, "POST", "/api/users", map[string]any{"type": "api", "name": "CI 2", "role_id": 3, "status": "enabled"})

	var stored string
	require.NoError(t, e.db.QueryRow(context.Background(), "SELECT token_hash FROM users WHERE id = $1", id).Scan(&stored))
	assert.Len(t, stored, 64)
	for _, body := range []string{
		admin.expect(200, "GET", "/api/users", nil).body,
		admin.expect(200, "GET", fmt.Sprintf("/api/users/%d", id), nil).body,
	} {
		assert.NotContains(t, body, token)
		assert.NotContains(t, body, stored)
	}

	ok := func(token string, status int, method, path string) {
		t.Helper()
		got := anonymous.bearer(token, method, path)
		assert.Equal(t, status, got.status, "%s %s: %s", method, path, got.body)
		assert.Empty(t, got.header.Get("Set-Cookie"))
	}
	ok(token, 200, "GET", "/api/views")
	ok(token, 403, "POST", "/api/views")
	ok(token, 403, "GET", "/api/users")
	for _, route := range e.apiRoutes() {
		method, path := concrete(route)
		if strings.HasPrefix(path, "/api/profile") || path == "/api/auth/logout" {
			ok(token, 403, method, path)
		}
	}
	ok("wrong", 401, "GET", "/api/views")
	ok("", 401, "GET", "/api/views")
	ok(stored, 401, "GET", "/api/views")
	// A bad token never falls back to the cookie.
	assert.Equal(t, 401, admin.bearer("wrong", "GET", "/api/views").status)

	// No way to sign in as one.
	e.client().expect(401, "POST", "/api/auth/login", map[string]any{"email": "", "password": ""})

	// Regenerating ends the old token; so does disabling.
	next := admin.expect(200, "POST", fmt.Sprintf("/api/users/%d/token", id), nil).json(t)["token"].(string)
	ok(token, 401, "GET", "/api/views")
	ok(next, 200, "GET", "/api/views")
	body := func(status string) map[string]any {
		return map[string]any{"name": "CI", "role_id": 3, "status": status}
	}
	admin.expect(200, "PUT", fmt.Sprintf("/api/users/%d", id), body("disabled"))
	ok(next, 401, "GET", "/api/views")
	admin.expect(200, "PUT", fmt.Sprintf("/api/users/%d", id), body("enabled"))
	ok(next, 200, "GET", "/api/views")
	assert.NotContains(t, e.logs.String(), token)
	assert.NotContains(t, e.logs.String(), next)

	// A token is the user: a manager cannot take one with more permissions.
	manager, _ := e.userWith(admin, "manager", "users:manage")
	manager.expect(403, "POST", fmt.Sprintf("/api/users/%d/token", id), nil)
	manager.expect(403, "DELETE", fmt.Sprintf("/api/users/%d/sign-in-methods", id), nil)
	admin.expect(400, "POST", "/api/users/1/token", nil)

	// An API user is never the last Super Admin.
	boss := admin.expect(200, "POST", "/api/users", map[string]any{"type": "api", "name": "Boss", "role_id": 1, "status": "enabled"}).json(t)
	bossToken := boss["token"].(string)
	manager.expect(403, "POST", fmt.Sprintf("/api/users/%v/token", boss["id"]), nil)
	for _, change := range []map[string]any{
		{"name": "A", "email": "admin@example.com", "role_id": 3, "status": "enabled"},
		{"name": "A", "email": "admin@example.com", "role_id": 1, "status": "disabled"},
	} {
		got := anonymous.bearer(bossToken, "GET", "/api/users")
		require.Equal(t, 200, got.status)
		res := admin.do("PUT", "/api/users/1", change)
		assert.Equal(t, 409, res.status, res.body)
	}
	req, err := http.NewRequest("DELETE", e.server.URL+"/api/users/1", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+bossToken)
	deleted, err := anonymous.http.Do(req)
	require.NoError(t, err)
	deleted.Body.Close()
	assert.Equal(t, 409, deleted.StatusCode)
	// The API Super Admin itself can go.
	admin.expect(204, "DELETE", fmt.Sprintf("/api/users/%v", boss["id"]), nil)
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

// authenticator is a software passkey: ES256, no attestation.
type authenticator struct {
	t       *testing.T
	key     *ecdsa.PrivateKey
	id      []byte
	user    []byte
	counter uint32
	origin  string
}

const siteOrigin = "https://statusy.test"

func newAuthenticator(t *testing.T) *authenticator {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	return &authenticator{t: t, key: key, id: id, origin: siteOrigin}
}

// cbor helpers, for the two shapes registration needs.
func cborHead(major byte, n int) []byte {
	switch {
	case n < 24:
		return []byte{major<<5 | byte(n)}
	case n < 256:
		return []byte{major<<5 | 24, byte(n)}
	}
	return []byte{major<<5 | 25, byte(n >> 8), byte(n)}
}
func cborBytes(b []byte) []byte { return append(cborHead(2, len(b)), b...) }
func cborText(s string) []byte  { return append(cborHead(3, len(s)), s...) }

func (a *authenticator) clientData(kind, challenge string) []byte {
	data, err := json.Marshal(map[string]any{"type": kind, "challenge": challenge, "origin": a.origin})
	require.NoError(a.t, err)
	return data
}

func (a *authenticator) data(flags byte) []byte {
	rp := sha256.Sum256([]byte("statusy.test"))
	out := append(rp[:], flags)
	return binary.BigEndian.AppendUint32(out, a.counter)
}

func (a *authenticator) create(options map[string]any) map[string]any {
	publicKey := options["publicKey"].(map[string]any)
	handle, err := b64.DecodeString(publicKey["user"].(map[string]any)["id"].(string))
	require.NoError(a.t, err)
	a.user = handle

	point, err := a.key.PublicKey.Bytes() // 0x04 || X || Y
	require.NoError(a.t, err)
	// COSE key: {1: 2 (EC2), 3: -7 (ES256), -1: 1 (P-256), -2: x, -3: y}
	cose := []byte{0xa5, 0x01, 0x02, 0x03, 0x26, 0x20, 0x01, 0x21}
	cose = append(append(cose, cborBytes(point[1:33])...), 0x22)
	cose = append(cose, cborBytes(point[33:])...)

	authData := a.data(0x45) // user present, verified, credential attached
	authData = append(authData, make([]byte, 16)...)
	authData = binary.BigEndian.AppendUint16(authData, uint16(len(a.id)))
	authData = append(append(authData, a.id...), cose...)

	object := append(cborHead(5, 3), cborText("fmt")...)
	object = append(append(object, cborText("none")...), cborText("attStmt")...)
	object = append(append(object, cborHead(5, 0)...), cborText("authData")...)
	object = append(object, cborBytes(authData)...)

	return map[string]any{
		"id": b64.EncodeToString(a.id), "rawId": b64.EncodeToString(a.id), "type": "public-key",
		"response": map[string]any{
			"clientDataJSON":    b64.EncodeToString(a.clientData("webauthn.create", publicKey["challenge"].(string))),
			"attestationObject": b64.EncodeToString(object),
		},
	}
}

func (a *authenticator) get(options map[string]any) map[string]any {
	publicKey := options["publicKey"].(map[string]any)
	clientData := a.clientData("webauthn.get", publicKey["challenge"].(string))
	authData := a.data(0x05)
	clientHash := sha256.Sum256(clientData)
	digest := sha256.Sum256(append(append([]byte{}, authData...), clientHash[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, a.key, digest[:])
	require.NoError(a.t, err)
	return map[string]any{
		"id": b64.EncodeToString(a.id), "rawId": b64.EncodeToString(a.id), "type": "public-key",
		"response": map[string]any{
			"clientDataJSON": b64.EncodeToString(clientData), "authenticatorData": b64.EncodeToString(authData),
			"signature": b64.EncodeToString(signature), "userHandle": b64.EncodeToString(a.user),
		},
	}
}

func (a *authenticator) register(c *client, name string) response {
	options := c.expect(200, "POST", "/api/profile/passkeys/begin", map[string]any{"current_password": password}).json(a.t)
	return c.do("POST", "/api/profile/passkeys/finish", map[string]any{"name": name, "credential": a.create(options)})
}

func (a *authenticator) signIn(e *env) (*client, response) {
	c := e.client()
	options := c.expect(200, "POST", "/api/auth/passkey/begin", nil).json(e.t)
	a.counter++
	return c, c.do("POST", "/api/auth/passkey/finish", a.get(options))
}

func TestPasskeys(t *testing.T) {
	e := newEnv(t, config.AuthConfig{SessionDuration: time.Hour, RootURL: siteOrigin + "/"})
	admin := e.setup()
	assert.Equal(t, true, e.client().expect(200, "GET", "/api/auth/status", nil).json(t)["passkeys_enabled"])
	id := admin.createUser("u@example.com", 3)
	user := e.login("u@example.com", password)
	enableTOTP(t, admin) // only to show that another user's settings do not matter

	user.expect(400, "POST", "/api/profile/passkeys/begin", map[string]any{})
	user.expect(400, "POST", "/api/profile/passkeys/begin", map[string]any{"current_password": "wrong password"})
	options := user.expect(200, "POST", "/api/profile/passkeys/begin", map[string]any{"current_password": password}).json(t)
	selection := options["publicKey"].(map[string]any)["authenticatorSelection"].(map[string]any)
	assert.Equal(t, "required", selection["userVerification"])
	assert.Equal(t, "required", selection["residentKey"])

	key := newAuthenticator(t)
	evil := newAuthenticator(t)
	evil.origin = "https://evil.example"
	res := evil.register(user, "Evil")
	assert.Equal(t, 400, res.status, res.body)
	res = key.register(user, "Laptop")
	require.Equal(t, 200, res.status, res.body)
	keyID := res.json(t)["id"]
	// The challenge is used up.
	user.expect(400, "POST", "/api/profile/passkeys/finish", map[string]any{"name": "Again", "credential": map[string]any{}})

	list := user.expect(200, "GET", "/api/profile/passkeys", nil)
	assert.Contains(t, list.body, `"name":"Laptop"`)
	assert.NotContains(t, list.body, "last_used_at")
	assert.EqualValues(t, 1, admin.expect(200, "GET", fmt.Sprintf("/api/users/%d", id), nil).json(t)["passkey_count"])

	signed, res := key.signIn(e)
	require.Equal(t, 200, res.status, res.body)
	assert.Equal(t, "passkey", res.json(t)["method"])
	signed.expect(200, "GET", "/api/profile", nil)
	assert.Contains(t, user.expect(200, "GET", "/api/profile/passkeys", nil).body, "last_used_at")

	// A challenge works once.
	c := e.client()
	options = c.expect(200, "POST", "/api/auth/passkey/begin", nil).json(t)
	key.counter++
	assertion := key.get(options)
	cookie := c.cookie("passkey_login")
	c.expect(200, "POST", "/api/auth/passkey/finish", assertion)
	replay := e.client()
	replay.setCookie("passkey_login", cookie)
	replay.expect(401, "POST", "/api/auth/passkey/finish", assertion)

	key.origin = "https://evil.example"
	_, res = key.signIn(e)
	assert.Equal(t, 401, res.status, "another origin: %s", res.body)
	key.origin = siteOrigin

	// A counter that goes backwards means a copied key.
	key.counter = 0
	_, res = key.signIn(e)
	assert.Equal(t, 401, res.status, "old counter: %s", res.body)
	key.counter = 100

	disabled := map[string]any{"name": "U", "email": "u@example.com", "role_id": 3, "status": "disabled"}
	admin.expect(200, "PUT", fmt.Sprintf("/api/users/%d", id), disabled)
	_, res = key.signIn(e)
	assert.Equal(t, 401, res.status, "disabled: %s", res.body)
	disabled["status"] = "enabled"
	admin.expect(200, "PUT", fmt.Sprintf("/api/users/%d", id), disabled)

	// Still works with password sign-in off.
	_, err := e.db.Exec(context.Background(), `INSERT INTO settings (key, value) VALUES ('security.oidc', '{"enabled":true,"disable_password_login":true}')`)
	require.NoError(t, err)
	user, res = key.signIn(e)
	require.Equal(t, 200, res.status, res.body)

	// Only the owner deletes it.
	admin.expect(404, "DELETE", fmt.Sprintf("/api/profile/passkeys/%v", keyID), nil)
	user.expect(204, "DELETE", fmt.Sprintf("/api/profile/passkeys/%v", keyID), nil)
	_, res = key.signIn(e)
	assert.Equal(t, 401, res.status)
}

func TestPasskeysNeedARootURL(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	admin.expect(404, "POST", "/api/auth/passkey/begin", nil)
	admin.expect(404, "POST", "/api/auth/passkey/finish", map[string]any{})
	admin.expect(404, "GET", "/api/profile/passkeys", nil)
	admin.expect(404, "POST", "/api/profile/passkeys/begin", map[string]any{"current_password": password})
	admin.expect(404, "DELETE", "/api/profile/passkeys/1", nil)
}

func TestAPIUserHasNoProfileHoweverThePathIsWritten(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	created := admin.expect(200, "POST", "/api/users", map[string]any{"type": "api", "name": "bot", "role_id": 1, "status": "enabled"}).json(t)
	token := created["token"].(string)
	for _, path := range []string{"/api/profile", "/api//profile", "/api//profile/sessions"} {
		assert.Equal(t, 403, admin.bearer(token, "GET", path).status, path)
	}
	assert.Equal(t, 200, admin.bearer(token, "GET", "/api/views").status)
}
