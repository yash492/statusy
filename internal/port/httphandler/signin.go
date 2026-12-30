package httphandler

import (
	"context"

	"github.com/yash492/statusy/internal/domain/signin"
	"github.com/yash492/statusy/internal/port/httphandler/generated/api"
)

func toOIDCSettings(s signin.OIDC) api.OIDCSettings {
	result := api.OIDCSettings{
		Enabled:         s.Enabled,
		ProviderName:    s.ProviderName,
		ProviderUrl:     s.ProviderURL,
		ClientId:        s.ClientID,
		ClientSecretSet: s.ClientSecret != "",
		RedirectUrl:     s.RedirectURL,
		AutoCreateUsers: s.AutoCreateUsers,
		AllowedDomains:  s.AllowedDomains,
	}
	if result.AllowedDomains == nil {
		result.AllowedDomains = []string{}
	}
	if s.DefaultRoleID != 0 {
		result.DefaultRoleId = &s.DefaultRoleID
	}
	return result
}

// (GET /api/settings/oidc)
func (h Handler) GetOidcSettings(ctx context.Context, _ api.GetOidcSettingsRequestObject) (api.GetOidcSettingsResponseObject, error) {
	settings, err := h.SSOCmd.Settings(ctx)
	if err != nil {
		return nil, err
	}
	return api.GetOidcSettings200JSONResponse(toOIDCSettings(settings)), nil
}

// (PUT /api/settings/oidc)
func (h Handler) UpdateOidcSettings(ctx context.Context, request api.UpdateOidcSettingsRequestObject) (api.UpdateOidcSettingsResponseObject, error) {
	body, req := request.Body, current(ctx)
	next := signin.OIDC{
		Enabled:         body.Enabled,
		ProviderName:    body.ProviderName,
		ProviderURL:     body.ProviderUrl,
		ClientID:        body.ClientId,
		RedirectURL:     body.RedirectUrl,
		AutoCreateUsers: body.AutoCreateUsers,
		AllowedDomains:  body.AllowedDomains,
	}
	if body.ClientSecret != nil {
		next.ClientSecret = *body.ClientSecret
	}
	if body.DefaultRoleId != nil {
		next.DefaultRoleID = *body.DefaultRoleId
	}
	saved, err := h.SSOCmd.Save(ctx, req.user, next)
	if err != nil {
		return nil, err
	}
	return api.UpdateOidcSettings200JSONResponse(toOIDCSettings(saved)), nil
}
