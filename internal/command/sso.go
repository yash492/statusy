package command

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/url"
	"slices"
	"strings"

	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/roles"
	"github.com/yash492/statusy/internal/domain/signin"
	"github.com/yash492/statusy/internal/domain/users"
)

// The role auto-created users get until one is chosen.
const defaultRoleName = "Viewer"

// SSOCmd is single sign-on and its settings.
type SSOCmd struct {
	lg       *slog.Logger
	users    users.Repository
	roles    roles.Repository
	settings signin.Repository
	provider signin.Provider
}

func NewSSOCmd(lg *slog.Logger, repo users.Repository, rolesRepo roles.Repository, settings signin.Repository, provider signin.Provider) SSOCmd {
	return SSOCmd{lg: lg, users: repo, roles: rolesRepo, settings: settings, provider: provider}
}

// Settings includes the client secret: callers must not return it.
func (c SSOCmd) Settings(ctx context.Context) (signin.OIDC, error) {
	s, err := c.settings.OIDC(ctx)
	if err != nil || s.DefaultRoleID != 0 {
		return s, err
	}
	all, err := c.roles.List(ctx)
	if err != nil {
		return signin.OIDC{}, err
	}
	for _, r := range all {
		if r.Name == defaultRoleName && !r.IsSuperAdmin() {
			s.DefaultRoleID = r.ID
		}
	}
	return s, nil
}

// Save replaces the settings. A blank secret keeps the current one.
func (c SSOCmd) Save(ctx context.Context, actor users.User, method string, next signin.OIDC) (signin.OIDC, error) {
	var none signin.OIDC
	invalid := func(msg string) (signin.OIDC, error) { return none, apperrors.InvalidInputError(msg, nil) }

	// The route asks for this too.
	if !actor.Role.IsSuperAdmin() {
		return none, apperrors.ForbiddenError("only a Super Admin can change SSO settings", nil)
	}
	current, err := c.settings.OIDC(ctx)
	if err != nil {
		return none, err
	}

	next.ProviderName = strings.TrimSpace(next.ProviderName)
	next.ProviderURL = strings.TrimSpace(next.ProviderURL)
	next.ClientID = strings.TrimSpace(next.ClientID)
	next.RedirectURL = strings.TrimSpace(next.RedirectURL)
	if next.ClientSecret == "" {
		// Otherwise the stored secret could be sent to a new address.
		if current.ClientSecret != "" && next.ProviderURL != current.ProviderURL {
			return invalid("enter the client secret again to change the provider URL")
		}
		next.ClientSecret = current.ClientSecret
	}

	domains := []string{}
	for _, d := range next.AllowedDomains {
		d = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(d)), "@")
		if d == "" || slices.Contains(domains, d) {
			continue
		}
		if strings.ContainsAny(d, "@/ \x00") {
			return invalid("allowed domains look like example.com")
		}
		domains = append(domains, d)
	}
	next.AllowedDomains = domains

	if next.DefaultRoleID == roles.SuperAdminID {
		return invalid("Super Admin cannot be the default role")
	}
	if next.DefaultRoleID != 0 {
		if _, err := c.roles.Get(ctx, next.DefaultRoleID); err != nil {
			return invalid("the default role does not exist")
		}
	}

	if next.DisablePasswordLogin {
		if !next.Enabled {
			return invalid("password sign-in can only be turned off while SSO is on")
		}
		if !current.DisablePasswordLogin && method != users.MethodOIDC {
			return none, apperrors.ForbiddenError("sign in through SSO to turn password sign-in off", nil)
		}
	}

	if next.Enabled {
		if next.ProviderName == "" || next.ClientID == "" || next.ClientSecret == "" {
			return invalid("provider name, client ID and client secret are required")
		}
		if !isWebURL(next.ProviderURL) || !isWebURL(next.RedirectURL) {
			return invalid("provider URL and redirect URL must be http(s) URLs")
		}
		if err := c.provider.Check(ctx, next.ProviderURL); err != nil {
			c.lg.WarnContext(ctx, "SSO provider discovery failed", slog.Any("err", err))
			return invalid("could not reach the provider at that URL")
		}
	}

	c.lg.InfoContext(ctx, "saving SSO settings", slog.Int("by", actor.ID), slog.Bool("enabled", next.Enabled),
		slog.Bool("disable_password_login", next.DisablePasswordLogin))
	if err := c.settings.SaveOIDC(ctx, next); err != nil {
		return none, err
	}
	return c.Settings(ctx)
}

// EnablePasswordLogin is the way back in from the server, if the provider breaks.
func (c SSOCmd) EnablePasswordLogin(ctx context.Context) error {
	s, err := c.settings.OIDC(ctx)
	if err != nil {
		return err
	}
	s.DisablePasswordLogin = false
	return c.settings.SaveOIDC(ctx, s)
}

func isWebURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// Start returns where to send the browser and what to remember until it is back.
func (c SSOCmd) Start(ctx context.Context) (string, signin.Flow, error) {
	s, err := c.settings.OIDC(ctx)
	if err != nil {
		return "", signin.Flow{}, err
	}
	if !s.Enabled {
		return "", signin.Flow{}, errors.New("SSO is off")
	}
	flow := signin.Flow{State: randomToken(), Nonce: randomToken(), Verifier: randomToken()}
	to, err := c.provider.AuthURL(ctx, s, flow)
	return to, flow, err
}

// Finish signs in whoever the provider vouches for. flow comes from the
// browser's cookies and state from the provider's redirect.
func (c SSOCmd) Finish(ctx context.Context, flow signin.Flow, state, code string) (users.User, error) {
	var none users.User
	s, err := c.settings.OIDC(ctx)
	if err != nil {
		return none, err
	}
	if !s.Enabled {
		return none, errors.New("SSO is off")
	}
	if flow.State == "" || subtle.ConstantTimeCompare([]byte(flow.State), []byte(state)) != 1 {
		return none, errors.New("state does not match")
	}
	if flow.Nonce == "" || flow.Verifier == "" || code == "" {
		return none, errors.New("sign-in cookies or code are missing")
	}

	identity, err := c.provider.Exchange(ctx, s, flow, code)
	if err != nil {
		return none, err
	}
	if !identity.EmailVerified {
		return none, errors.New("the provider has not verified the email")
	}
	email, err := validEmail(identity.Email)
	if err != nil {
		return none, errors.New("the provider sent no usable email")
	}

	user, err := c.users.GetByEmail(ctx, email)
	if appErr, ok := errors.AsType[*apperrors.AppError](err); ok && appErr.Type == apperrors.TypeNotFound {
		user, err = c.create(ctx, email, identity.Name)
	}
	if err != nil {
		return none, err
	}
	if user.Status != users.StatusEnabled || user.Type != users.TypeUser {
		return none, errors.New("user may not sign in")
	}
	return user, c.users.RecordLogin(ctx, user.ID)
}

func (c SSOCmd) create(ctx context.Context, email, name string) (users.User, error) {
	var none users.User
	s, err := c.Settings(ctx)
	if err != nil {
		return none, err
	}
	if !s.AutoCreateUsers {
		return none, errors.New("no account for this email and auto-creation is off")
	}
	_, domain, _ := strings.Cut(email, "@")
	if len(s.AllowedDomains) > 0 && !slices.Contains(s.AllowedDomains, domain) {
		return none, errors.New("email domain is not allowed")
	}
	if s.DefaultRoleID == 0 || s.DefaultRoleID == roles.SuperAdminID {
		return none, errors.New("there is no default role")
	}
	if name, err = validName(name); err != nil {
		name, _, _ = strings.Cut(email, "@")
	}

	c.lg.InfoContext(ctx, "creating user from SSO", slog.Int("role_id", s.DefaultRoleID))
	user, err := c.users.Create(ctx, users.User{
		Type:   users.TypeUser,
		Email:  email,
		Name:   name,
		Status: users.StatusEnabled,
		Role:   roles.Role{ID: s.DefaultRoleID},
	}, nil, nil)
	// Two sign-ins at once: the other one made the account.
	if appErr, ok := errors.AsType[*apperrors.AppError](err); ok && appErr.Type == apperrors.TypeConflict {
		return c.users.GetByEmail(ctx, email)
	}
	return user, err
}
