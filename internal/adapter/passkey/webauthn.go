// Package passkey runs WebAuthn ceremonies for one site.
package passkey

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/yash492/statusy/internal/domain/signin"
	"github.com/yash492/statusy/internal/domain/users"
)

// Lifetime is how long a challenge stays usable.
const Lifetime = 5 * time.Minute

var _ signin.Passkeys = &Passkeys{}

type Passkeys struct {
	web *webauthn.WebAuthn
}

// rpOrigin drops the default port (:443 for https, :80 for http), which
// browsers omit from the Origin header.
func rpOrigin(u *url.URL) string {
	host := u.Host
	if (u.Scheme == "https" && u.Port() == "443") || (u.Scheme == "http" && u.Port() == "80") {
		host = u.Hostname()
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
	}
	return strings.ToLower(u.Scheme + "://" + host)
}

// New fixes the allowed origin from the configured root URL.
func New(rootURL string) (*Passkeys, error) {
	u, err := url.Parse(rootURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, fmt.Errorf("auth.root_url must be an http(s) URL, got %q", rootURL)
	}
	timeout := webauthn.TimeoutConfig{Enforce: true, Timeout: Lifetime, TimeoutUVD: Lifetime}
	web, err := webauthn.New(&webauthn.Config{
		RPID:          u.Hostname(),
		RPDisplayName: "Statusy",
		RPOrigins:     []string{rpOrigin(u)},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{Login: timeout, Registration: timeout},
	})
	if err != nil {
		return nil, err
	}
	return &Passkeys{web: web}, nil
}

// user adapts a PasskeyUser to the library.
type user struct {
	signin.PasskeyUser
	credentials []webauthn.Credential
}

func newUser(u signin.PasskeyUser) (user, error) {
	result := user{PasskeyUser: u, credentials: make([]webauthn.Credential, len(u.Credentials))}
	for i, c := range u.Credentials {
		if err := json.Unmarshal(c.Data, &result.credentials[i]); err != nil {
			return user{}, fmt.Errorf("stored passkey is unreadable: %w", err)
		}
	}
	return result, nil
}

func (u user) WebAuthnID() []byte                         { return []byte(strconv.Itoa(u.User.ID)) }
func (u user) WebAuthnName() string                       { return u.User.Email }
func (u user) WebAuthnDisplayName() string                { return u.User.Name }
func (u user) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

func credential(c *webauthn.Credential) (users.Credential, error) {
	data, err := json.Marshal(c)
	return users.Credential{ID: c.ID, Data: data}, err
}

func encode(options any, session *webauthn.SessionData) ([]byte, []byte, error) {
	o, err := json.Marshal(options)
	if err != nil {
		return nil, nil, err
	}
	s, err := json.Marshal(session)
	return o, s, err
}

func refused(err error) error {
	return fmt.Errorf("%w: %v", signin.ErrPasskeyRefused, err)
}

func (p *Passkeys) BeginRegistration(owner signin.PasskeyUser) ([]byte, []byte, error) {
	u, err := newUser(owner)
	if err != nil {
		return nil, nil, err
	}
	options, session, err := p.web.BeginRegistration(u,
		webauthn.WithExclusions(webauthn.Credentials(u.credentials).CredentialDescriptors()))
	if err != nil {
		return nil, nil, err
	}
	return encode(options, session)
}

func (p *Passkeys) FinishRegistration(owner signin.PasskeyUser, state, response []byte) (users.Credential, error) {
	u, err := newUser(owner)
	if err != nil {
		return users.Credential{}, err
	}
	var session webauthn.SessionData
	if err := json.Unmarshal(state, &session); err != nil {
		return users.Credential{}, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return users.Credential{}, refused(err)
	}
	c, err := p.web.CreateCredential(u, session, parsed)
	if err != nil {
		return users.Credential{}, refused(err)
	}
	return credential(c)
}

func (p *Passkeys) BeginLogin() ([]byte, []byte, error) {
	options, session, err := p.web.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, nil, err
	}
	return encode(options, session)
}

func (p *Passkeys) FinishLogin(state, response []byte, lookup func(int) (signin.PasskeyUser, error)) (int, users.Credential, error) {
	var none users.Credential
	var session webauthn.SessionData
	if err := json.Unmarshal(state, &session); err != nil {
		return 0, none, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return 0, none, refused(err)
	}
	var id int
	_, c, err := p.web.ValidatePasskeyLogin(func(_, userHandle []byte) (webauthn.User, error) {
		n, err := strconv.Atoi(string(userHandle))
		if err != nil {
			return nil, err
		}
		owner, err := lookup(n)
		if err != nil {
			return nil, err
		}
		id = n
		return newUser(owner)
	}, session, parsed)
	if err != nil {
		return 0, none, refused(err)
	}
	// The sign counter went backwards: the key may have been copied.
	if c.Authenticator.CloneWarning {
		return 0, none, refused(fmt.Errorf("sign counter went backwards"))
	}
	updated, err := credential(c)
	return id, updated, err
}
