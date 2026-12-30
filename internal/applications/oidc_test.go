package applications_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	} {
		assert.Equal(t, 400, admin.do("PUT", path, p.settings(bad)).status, name)
	}

	saved := admin.expect(200, "PUT", path, p.settings())
	assert.NotContains(t, saved.body, clientSecret)
	assert.Equal(t, true, saved.json(t)["client_secret_set"])
	assert.NotContains(t, admin.expect(200, "GET", path, nil).body, clientSecret)
	// Blank keeps the secret, but not for a different provider address.
	admin.expect(200, "PUT", path, p.settings(map[string]any{"client_secret": ""}))
	admin.expect(400, "PUT", path, p.settings(map[string]any{"client_secret": "", "provider_url": newProvider(t).URL}))

}
