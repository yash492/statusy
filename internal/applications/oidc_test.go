package applications_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yash492/statusy/internal/applications"
	"github.com/yash492/statusy/internal/config"
)

const clientSecret = "very-secret-client-secret"

var b64 = base64.RawURLEncoding

// fakeProvider is a local OpenID Connect provider. claims and userInfo say who
// signs in next, and how the ID token is wrong.
type fakeProvider struct {
	*httptest.Server
	key *rsa.PrivateKey

	mu       sync.Mutex
	claims   map[string]any
	userInfo map[string]any
	codes    map[string][2]string // code -> nonce, PKCE challenge
}

func newProvider(t *testing.T) *fakeProvider {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	p := &fakeProvider{key: key, codes: map[string][2]string{}}
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{
			"issuer": p.URL, "authorization_endpoint": p.URL + "/authorize", "token_endpoint": p.URL + "/token",
			"jwks_uri": p.URL + "/keys", "userinfo_endpoint": p.URL + "/userinfo",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "1",
			"n": b64.EncodeToString(key.N.Bytes()), "e": b64.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		id, secret, ok := r.BasicAuth()
		if !ok {
			id, secret = r.FormValue("client_id"), r.FormValue("client_secret")
		}
		sent, found := p.codes[r.FormValue("code")]
		delete(p.codes, r.FormValue("code"))
		challenge := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if id != "statusy" || secret != clientSecret || !found || b64.EncodeToString(challenge[:]) != sent[1] {
			// Echoes the request, as a careless provider might.
			w.WriteHeader(http.StatusBadRequest)
			reply(w, map[string]any{"error": "invalid_grant", "error_description": "bad secret " + secret})
			return
		}
		claims := map[string]any{
			"iss": p.URL, "aud": "statusy", "sub": "subject-1", "nonce": sent[0],
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
		}
		for k, v := range p.claims {
			claims[k] = v
		}
		reply(w, map[string]any{"access_token": "access", "token_type": "Bearer", "id_token": p.sign(claims)})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, _ *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		reply(w, p.userInfo)
	})
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	return p
}

func (p *fakeProvider) sign(claims map[string]any) string {
	header, _ := json.Marshal(map[string]any{"alg": "RS256", "kid": "1"})
	body, _ := json.Marshal(claims)
	signed := b64.EncodeToString(header) + "." + b64.EncodeToString(body)
	sum := sha256.Sum256([]byte(signed))
	signature, _ := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA256, sum[:])
	return signed + "." + b64.EncodeToString(signature)
}

func (p *fakeProvider) as(email string, more ...map[string]any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.claims = map[string]any{"email": email, "email_verified": true}
	for _, m := range more {
		for k, v := range m {
			p.claims[k] = v
		}
	}
}

func (p *fakeProvider) settings(change ...map[string]any) map[string]any {
	s := map[string]any{
		"enabled": true, "provider_name": "Fake", "provider_url": p.URL, "client_id": "statusy",
		"client_secret": clientSecret, "redirect_url": "http://statusy.test/api/auth/oidc/callback",
		"disable_password_login": false, "auto_create_users": true, "allowed_domains": []string{},
	}
	for _, m := range change {
		for k, v := range m {
			s[k] = v
		}
	}
	return s
}

// noFollow keeps redirects visible.
func (c *client) noFollow() *client {
	c.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}

func (c *client) cookie(name string) string {
	u, _ := url.Parse(c.env.server.URL + "/api/auth/x")
	for _, k := range c.http.Jar.Cookies(u) {
		if k.Name == name {
			return k.Value
		}
	}
	return ""
}

func (c *client) setCookie(name, value string) {
	u, _ := url.Parse(c.env.server.URL + "/api/auth/x")
	maxAge := 0
	if value == "" {
		maxAge = -1
	}
	c.http.Jar.SetCookies(u, []*http.Cookie{{Name: name, Value: value, Path: "/api/auth", MaxAge: maxAge}})
}

// startSSO follows the login redirect and lets the provider issue a code.
func (p *fakeProvider) startSSO(c *client, next string) (callback string) {
	t := c.env.t
	t.Helper()
	res := c.expect(302, "GET", "/api/auth/oidc/login?next="+url.QueryEscape(next), nil)
	to, err := url.Parse(res.header.Get("Location"))
	require.NoError(t, err)
	q := to.Query()
	require.Equal(t, p.URL+"/authorize", to.Scheme+"://"+to.Host+to.Path)
	require.Equal(t, "S256", q.Get("code_challenge_method"))
	require.NotEmpty(t, q.Get("nonce"))
	code := rand.Text()
	p.mu.Lock()
	p.codes[code] = [2]string{q.Get("nonce"), q.Get("code_challenge")}
	p.mu.Unlock()
	return "/api/auth/oidc/callback?code=" + code + "&state=" + url.QueryEscape(q.Get("state"))
}

// sso signs in a new browser and returns where it was sent.
func (p *fakeProvider) sso(e *env, next string) (*client, string) {
	c := e.client().noFollow()
	callback := p.startSSO(c, next)
	return c, c.expect(302, "GET", callback, nil).header.Get("Location")
}

func (e *env) refusedSSO(p *fakeProvider, why string) {
	e.t.Helper()
	c, location := p.sso(e, "/views")
	assert.Equal(e.t, "/login?error=sso", location, why)
	c.expect(401, "GET", "/api/profile", nil)
}

func TestSSO(t *testing.T) {
	e := newEnv(t)
	p := newProvider(t)
	admin := e.setup()
	const path = "/api/settings/oidc"

	// Off: the button is hidden and the route only bounces.
	status := e.client().expect(200, "GET", "/api/auth/status", nil).json(t)
	assert.Equal(t, map[string]any{"enabled": false, "provider_name": ""}, status["oidc"])
	assert.Equal(t, true, status["password_login_enabled"])
	assert.Equal(t, false, status["passkeys_enabled"])
	assert.Equal(t, "/login?error=sso", e.client().noFollow().expect(302, "GET", "/api/auth/oidc/login", nil).header.Get("Location"))

	defaults := admin.expect(200, "GET", path, nil).json(t)
	assert.Equal(t, true, defaults["auto_create_users"])
	assert.EqualValues(t, 3, defaults["default_role_id"], "Viewer")
	assert.Equal(t, false, defaults["client_secret_set"])

	// Only a Super Admin changes them; settings:get only reads.
	reader, _ := e.userWith(admin, "reader", "settings:get", "users:manage", "roles:manage")
	reader.expect(200, "GET", path, nil)
	reader.expect(403, "PUT", path, p.settings())

	for name, bad := range map[string]map[string]any{
		"unreachable":  {"provider_url": "http://127.0.0.1:1"},
		"no secret":    {"client_secret": ""},
		"super admin":  {"default_role_id": 1},
		"no such role": {"default_role_id": 999},
		"bad redirect": {"redirect_url": "/callback"},
		"lockout":      {"enabled": false, "disable_password_login": true},
	} {
		assert.Equal(t, 400, admin.do("PUT", path, p.settings(bad)).status, name)
	}
	admin.expect(403, "PUT", path, p.settings(map[string]any{"disable_password_login": true}))

	saved := admin.expect(200, "PUT", path, p.settings())
	assert.NotContains(t, saved.body, clientSecret)
	assert.Equal(t, true, saved.json(t)["client_secret_set"])
	assert.NotContains(t, admin.expect(200, "GET", path, nil).body, clientSecret)
	assert.NotContains(t, e.client().expect(200, "GET", "/api/auth/status", nil).body, clientSecret)
	// Blank keeps the secret, but not for a different provider address.
	admin.expect(200, "PUT", path, p.settings(map[string]any{"client_secret": ""}))
	admin.expect(400, "PUT", path, p.settings(map[string]any{"client_secret": "", "provider_url": newProvider(t).URL}))

	// An existing user, matched by lower-cased email.
	admin.createUser("known@example.com", 2)
	p.as("Known@Example.com")
	known, location := p.sso(e, "/views/abc?tab=1#x")
	assert.Equal(t, "/views/abc?tab=1", location[:len("/views/abc?tab=1")])
	me := known.expect(200, "GET", "/api/profile", nil).json(t)
	assert.Equal(t, "known@example.com", me["email"])
	assert.Equal(t, "oidc", me["method"])
	assert.Equal(t, "", known.cookie("oidc_state"), "flow cookies are cleared")

	for _, next := range []string{"https://evil.example", "//evil.example", `/\evil.example`, "/\t/evil.example", "javascript:alert(1)", "evil", ""} {
		_, location := p.sso(e, next)
		assert.Equal(t, "/", location, "next=%q", next)
	}
	// The cookie is checked again on the way back.
	tampered := e.client().noFollow()
	callback := p.startSSO(tampered, "/views")
	tampered.setCookie("oidc_next", url.QueryEscape("//evil.example"))
	assert.Equal(t, "/", tampered.expect(302, "GET", callback, nil).header.Get("Location"))

	// Missing and wrong state, nonce and PKCE verifier.
	for _, name := range []string{"oidc_state", "oidc_nonce", "oidc_verifier"} {
		for _, value := range []string{"", "wrong"} {
			c := e.client().noFollow()
			callback := p.startSSO(c, "/")
			c.setCookie(name, value)
			assert.Equal(t, "/login?error=sso", c.expect(302, "GET", callback, nil).header.Get("Location"), "%s=%q", name, value)
			c.expect(401, "GET", "/api/profile", nil)
		}
	}
	c := e.client().noFollow()
	callback = p.startSSO(c, "/")
	code := callback[:strings.Index(callback, "&state=")]
	assert.Equal(t, "/login?error=sso", c.expect(302, "GET", code, nil).header.Get("Location"), "no state")
	c = e.client().noFollow()
	callback = p.startSSO(c, "/")
	assert.Equal(t, "/login?error=sso", e.client().noFollow().expect(302, "GET", callback, nil).header.Get("Location"), "another browser")

	// Bad ID tokens.
	for name, claims := range map[string]map[string]any{
		"audience":   {"aud": "someone-else"},
		"issuer":     {"iss": "http://other.example"},
		"expired":    {"exp": time.Now().Add(-time.Hour).Unix()},
		"nonce":      {"nonce": "other"},
		"unverified": {"email_verified": false},
	} {
		p.as("known@example.com", claims)
		e.refusedSSO(p, name)
	}

	// Email from UserInfo when the token has none; it must be the same subject.
	p.as("", map[string]any{"email": nil, "email_verified": nil})
	p.userInfo = map[string]any{"sub": "someone-else", "email": "known@example.com", "email_verified": true}
	e.refusedSSO(p, "userinfo subject")
	p.userInfo = map[string]any{"sub": "subject-1", "email": "known@example.com", "email_verified": false}
	e.refusedSSO(p, "unverified in userinfo")
	p.userInfo = map[string]any{"sub": "subject-1", "email": "known@example.com", "email_verified": true}
	_, location = p.sso(e, "/ok")
	assert.Equal(t, "/ok", location)

	// Unknown emails are created with the default role.
	p.as("new.person@example.com", map[string]any{"name": "New Person"})
	created, location := p.sso(e, "/")
	require.Equal(t, "/", location)
	me = created.expect(200, "GET", "/api/profile", nil).json(t)
	assert.Equal(t, "New Person", me["name"])
	assert.Equal(t, false, me["has_password"])
	assert.Equal(t, "Viewer", me["role"].(map[string]any)["name"])
	p.as("nameless@example.com")
	nameless, _ := p.sso(e, "/")
	assert.Equal(t, "nameless", nameless.expect(200, "GET", "/api/profile", nil).json(t)["name"])
	// No password means no password sign-in, and no two-factor or passkey setup by password.
	e.client().expect(401, "POST", "/api/auth/login", map[string]any{"email": "nameless@example.com", "password": password})
	nameless.expect(400, "POST", "/api/profile/totp", map[string]any{"current_password": ""})

	admin.expect(200, "PUT", path, p.settings(map[string]any{"allowed_domains": []string{" @Corp.example "}}))
	p.as("outsider@example.com")
	e.refusedSSO(p, "domain")
	p.as("insider@corp.example")
	_, location = p.sso(e, "/")
	assert.Equal(t, "/", location)
	p.as("known@example.com")
	_, location = p.sso(e, "/")
	assert.Equal(t, "/", location, "existing users are not limited by domain")

	admin.expect(200, "PUT", path, p.settings(map[string]any{"auto_create_users": false}))
	p.as("nobody@example.com")
	e.refusedSSO(p, "auto-creation off")

	// Disabled users.
	p.as("known@example.com")
	_, err := e.db.Exec(t.Context(), "UPDATE users SET status = 'disabled' WHERE email = 'known@example.com'")
	require.NoError(t, err)
	e.refusedSSO(p, "disabled")

	// With SSO on, users can be created without a password.
	admin.expect(200, "POST", "/api/users", map[string]any{"name": "S", "email": "sso-only@example.com", "password": "", "role_id": 3, "status": "enabled"})

	// Password sign-in can only be turned off from an SSO session.
	admin.expect(403, "PUT", path, p.settings(map[string]any{"disable_password_login": true}))
	p.as("admin@example.com")
	ssoAdmin, _ := p.sso(e, "/")
	ssoAdmin.expect(200, "PUT", path, p.settings(map[string]any{"disable_password_login": true}))
	assert.Equal(t, false, e.client().expect(200, "GET", "/api/auth/status", nil).json(t)["password_login_enabled"])
	e.client().expect(403, "POST", "/api/auth/login", map[string]any{"email": "admin@example.com", "password": password})
	admin.expect(403, "PUT", "/api/profile/password", map[string]any{"current_password": password, "new_password": "another password"})
	admin.expect(403, "POST", "/api/users", userBody("pw@example.com", 3))
	// Already off: any Super Admin session may keep it that way.
	admin.expect(200, "PUT", path, p.settings(map[string]any{"disable_password_login": true}))

	// The server command restores it.
	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	require.Error(t, applications.RunCommand(t.Context(), lg, e.db, e.db, []string{"nope"}))
	require.NoError(t, applications.RunCommand(t.Context(), lg, e.db, e.db, []string{"enable-password-login"}))
	e.login("admin@example.com", password)

	// Neither the secret nor a code reaches the log, even when the provider
	// echoes the secret back.
	admin.expect(200, "PUT", path, p.settings(map[string]any{"client_secret": clientSecret + "-wrong"}))
	p.as("admin@example.com")
	e.refusedSSO(p, "wrong secret")
	logs := e.logs.String()
	assert.Contains(t, logs, "code exchange refused")
	assert.NotContains(t, logs, clientSecret)
	assert.NotContains(t, logs, "code=")
}

func TestSecureFlowCookies(t *testing.T) {
	e := newEnv(t, config.AuthConfig{SessionDuration: time.Hour, SecureCookies: true})
	p := newProvider(t)
	admin := e.client()
	res := admin.expect(200, "POST", "/api/auth/setup", map[string]any{"name": "A", "email": "a@example.com", "password": password})
	admin.setCookieHeader(res)
	admin.expect(200, "PUT", "/api/settings/oidc", p.settings())
	res = e.client().noFollow().expect(302, "GET", "/api/auth/oidc/login", nil)
	cookies := res.header.Values("Set-Cookie")
	require.Len(t, cookies, 4)
	for _, c := range cookies {
		for _, want := range []string{"HttpOnly", "Secure", "SameSite=Lax", "Path=/api/auth", "Max-Age=300"} {
			assert.Contains(t, c, want)
		}
	}
}

// setCookieHeader carries a Secure session cookie over the test's plain HTTP.
func (c *client) setCookieHeader(res response) {
	value, _, _ := strings.Cut(res.header.Get("Set-Cookie"), ";")
	name, value, _ := strings.Cut(value, "=")
	u, _ := url.Parse(c.env.server.URL)
	c.http.Jar.SetCookies(u, []*http.Cookie{{Name: name, Value: value, Path: "/"}})
}
