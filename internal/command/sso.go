package command

import (
	"context"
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

// SSOCmd is the single sign-on settings.
type SSOCmd struct {
	lg       *slog.Logger
	roles    roles.Repository
	settings signin.Repository
	provider signin.Provider
}

func NewSSOCmd(lg *slog.Logger, rolesRepo roles.Repository, settings signin.Repository, provider signin.Provider) SSOCmd {
	return SSOCmd{lg: lg, roles: rolesRepo, settings: settings, provider: provider}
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
func (c SSOCmd) Save(ctx context.Context, actor users.User, next signin.OIDC) (signin.OIDC, error) {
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

	c.lg.InfoContext(ctx, "saving SSO settings", slog.Int("by", actor.ID), slog.Bool("enabled", next.Enabled))
	if err := c.settings.SaveOIDC(ctx, next); err != nil {
		return none, err
	}
	return c.Settings(ctx)
}

func isWebURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
