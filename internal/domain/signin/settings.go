// Package signin holds how people may sign in, and the ports to the protocols
// that do it.
package signin

import (
	"context"
)

// OIDC is the single sign-on settings.
type OIDC struct {
	Enabled         bool     `json:"enabled"`
	ProviderName    string   `json:"provider_name"`
	ProviderURL     string   `json:"provider_url"`
	ClientID        string   `json:"client_id"`
	ClientSecret    string   `json:"client_secret"`
	RedirectURL     string   `json:"redirect_url"`
	AutoCreateUsers bool     `json:"auto_create_users"`
	DefaultRoleID   int      `json:"default_role_id"` // 0: the Viewer role
	AllowedDomains  []string `json:"allowed_domains"`
}

type Repository interface {
	OIDC(ctx context.Context) (OIDC, error)
	SaveOIDC(ctx context.Context, settings OIDC) error
}

type Provider interface {
	// Check fetches the provider's discovery document.
	Check(ctx context.Context, providerURL string) error
}
