package httphandler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/signin"
	"github.com/yash492/statusy/internal/domain/users"
	"github.com/yash492/statusy/internal/port/httphandler/generated/api"
)

// Short-lived cookies that carry a sign-in from one request to the next.
const (
	totpCookie     = "totp_login"
	passkeyCookie  = "passkey_login"
	stateCookie    = "oidc_state"
	nonceCookie    = "oidc_nonce"
	verifierCookie = "oidc_verifier"
	nextCookie     = "oidc_next"

	flowLifetime = 5 * time.Minute
	ssoFailed    = "/login?error=sso"
)

func (h Handler) flowCookie(name, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: name, Value: value, Path: "/api/auth", MaxAge: maxAge,
		HttpOnly: true, Secure: h.SecureCookies, SameSite: http.SameSiteLaxMode,
	}
}

func (h Handler) setFlowCookie(ctx context.Context, name, value string) {
	http.SetCookie(current(ctx).w, h.flowCookie(name, value, int(flowLifetime.Seconds())))
}

func (h Handler) clearFlowCookie(ctx context.Context, name string) {
	http.SetCookie(current(ctx).w, h.flowCookie(name, "", -1))
}

func cookieValue(ctx context.Context, name string) string {
	c, err := current(ctx).r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

// localPath returns next if it names a page of this site, and / if not.
func localPath(next string) string {
	// Browsers drop control characters and read \ as /, so either could turn a
	// path into another site's address.
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") ||
		strings.ContainsFunc(next, func(r rune) bool { return r == '\\' || unicode.IsControl(r) }) {
		return "/"
	}
	u, err := url.Parse(next)
	if err != nil || u.IsAbs() || u.Host != "" {
		return "/"
	}
	return next
}

// (GET /api/auth/oidc/login)
func (h Handler) OidcLogin(ctx context.Context, request api.OidcLoginRequestObject) (api.OidcLoginResponseObject, error) {
	to, flow, err := h.SSOCmd.Start(ctx)
	if err != nil {
		h.Logger.WarnContext(ctx, "SSO sign-in could not start", slog.Any("err", err))
		return redirectTo(ssoFailed), nil
	}
	next := "/"
	if request.Params.Next != nil {
		next = localPath(*request.Params.Next)
	}
	h.setFlowCookie(ctx, stateCookie, flow.State)
	h.setFlowCookie(ctx, nonceCookie, flow.Nonce)
	h.setFlowCookie(ctx, verifierCookie, flow.Verifier)
	// Escaped: a cookie value cannot hold every character a path can.
	h.setFlowCookie(ctx, nextCookie, url.QueryEscape(next))
	return redirectTo(to), nil
}

func redirectTo(location string) api.OidcLogin302Response {
	return api.OidcLogin302Response{Headers: api.OidcLogin302ResponseHeaders{Location: location}}
}

func callbackRedirect(location string) api.OidcCallback302Response {
	return api.OidcCallback302Response{Headers: api.OidcCallback302ResponseHeaders{Location: location}}
}

// (GET /api/auth/oidc/callback)
func (h Handler) OidcCallback(ctx context.Context, request api.OidcCallbackRequestObject) (api.OidcCallbackResponseObject, error) {
	flow := signin.Flow{
		State:    cookieValue(ctx, stateCookie),
		Nonce:    cookieValue(ctx, nonceCookie),
		Verifier: cookieValue(ctx, verifierCookie),
	}
	next, _ := url.QueryUnescape(cookieValue(ctx, nextCookie))
	for _, name := range []string{stateCookie, nonceCookie, verifierCookie, nextCookie} {
		h.clearFlowCookie(ctx, name)
	}

	deref := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	// The browser only hears that it failed; why is in the log.
	fail := func(reason any) (api.OidcCallbackResponseObject, error) {
		h.Logger.WarnContext(ctx, "SSO sign-in failed", slog.Any("reason", reason))
		return callbackRedirect(ssoFailed), nil
	}
	if reason := deref(request.Params.Error); reason != "" {
		return fail("provider returned " + reason)
	}
	user, err := h.SSOCmd.Finish(ctx, flow, deref(request.Params.State), deref(request.Params.Code))
	if err != nil {
		return fail(err.Error())
	}
	if err := h.signIn(ctx, user, users.MethodOIDC); err != nil {
		return fail(err.Error())
	}
	return callbackRedirect(localPath(next)), nil
}

// (POST /api/auth/login/totp)
func (h Handler) LoginTotp(ctx context.Context, request api.LoginTotpRequestObject) (api.LoginTotpResponseObject, error) {
	user, err := h.AccountCmd.LoginTOTP(ctx, cookieValue(ctx, totpCookie), request.Body.Code)
	if err != nil {
		return nil, err
	}
	h.clearFlowCookie(ctx, totpCookie)
	if err := h.signIn(ctx, user, users.MethodPassword); err != nil {
		return nil, err
	}
	return api.LoginTotp200JSONResponse(toMe(user, users.MethodPassword)), nil
}

// toJSONObject passes the WebAuthn library's JSON through unchanged.
func toJSONObject(raw []byte) (map[string]any, error) {
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, apperrors.InternalError("failed to encode the passkey options", err)
	}
	return object, nil
}

// (POST /api/auth/passkey/begin)
func (h Handler) BeginPasskeyLogin(ctx context.Context, _ api.BeginPasskeyLoginRequestObject) (api.BeginPasskeyLoginResponseObject, error) {
	raw, token, err := h.PasskeyCmd.BeginLogin()
	if err != nil {
		return nil, err
	}
	options, err := toJSONObject(raw)
	if err != nil {
		return nil, err
	}
	h.setFlowCookie(ctx, passkeyCookie, token)
	return api.BeginPasskeyLogin200JSONResponse(options), nil
}

// (POST /api/auth/passkey/finish)
func (h Handler) FinishPasskeyLogin(ctx context.Context, request api.FinishPasskeyLoginRequestObject) (api.FinishPasskeyLoginResponseObject, error) {
	response, err := json.Marshal(request.Body)
	if err != nil {
		return nil, apperrors.InvalidInputError("invalid credential", err)
	}
	user, err := h.PasskeyCmd.FinishLogin(ctx, cookieValue(ctx, passkeyCookie), response)
	if err != nil {
		return nil, err
	}
	h.clearFlowCookie(ctx, passkeyCookie)
	if err := h.signIn(ctx, user, users.MethodPasskey); err != nil {
		return nil, err
	}
	return api.FinishPasskeyLogin200JSONResponse(toMe(user, users.MethodPasskey)), nil
}

// (POST /api/profile/totp)
func (h Handler) SetupTotp(ctx context.Context, request api.SetupTotpRequestObject) (api.SetupTotpResponseObject, error) {
	setup, err := h.AccountCmd.SetupTOTP(ctx, current(ctx).user, request.Body.CurrentPassword)
	if err != nil {
		return nil, err
	}
	return api.SetupTotp200JSONResponse{Secret: setup.Secret, OtpauthUrl: setup.URL}, nil
}

// (POST /api/profile/totp/confirm)
func (h Handler) ConfirmTotp(ctx context.Context, request api.ConfirmTotpRequestObject) (api.ConfirmTotpResponseObject, error) {
	if err := h.AccountCmd.ConfirmTOTP(ctx, current(ctx).user, request.Body.Code); err != nil {
		return nil, err
	}
	return api.ConfirmTotp204Response{}, nil
}

// (DELETE /api/profile/totp)
func (h Handler) DisableTotp(ctx context.Context, request api.DisableTotpRequestObject) (api.DisableTotpResponseObject, error) {
	if err := h.AccountCmd.DisableTOTP(ctx, current(ctx).user, request.Body.CurrentPassword); err != nil {
		return nil, err
	}
	return api.DisableTotp204Response{}, nil
}

func toPasskey(k users.Passkey) api.Passkey {
	return api.Passkey{Id: k.ID, Name: k.Name, CreatedAt: k.CreatedAt, LastUsedAt: k.LastUsedAt}
}

// (GET /api/profile/passkeys)
func (h Handler) ListPasskeys(ctx context.Context, _ api.ListPasskeysRequestObject) (api.ListPasskeysResponseObject, error) {
	keys, err := h.PasskeyCmd.List(ctx, current(ctx).user.ID)
	if err != nil {
		return nil, err
	}
	result := make(api.ListPasskeys200JSONResponse, 0, len(keys))
	for _, k := range keys {
		result = append(result, toPasskey(k))
	}
	return result, nil
}

// (POST /api/profile/passkeys/begin)
func (h Handler) BeginPasskeyRegistration(ctx context.Context, request api.BeginPasskeyRegistrationRequestObject) (api.BeginPasskeyRegistrationResponseObject, error) {
	req := current(ctx)
	password := ""
	if request.Body.CurrentPassword != nil {
		password = *request.Body.CurrentPassword
	}
	raw, err := h.PasskeyCmd.BeginRegistration(ctx, req.user, req.session.ID, password)
	if err != nil {
		return nil, err
	}
	options, err := toJSONObject(raw)
	if err != nil {
		return nil, err
	}
	return api.BeginPasskeyRegistration200JSONResponse(options), nil
}

// (POST /api/profile/passkeys/finish)
func (h Handler) FinishPasskeyRegistration(ctx context.Context, request api.FinishPasskeyRegistrationRequestObject) (api.FinishPasskeyRegistrationResponseObject, error) {
	req := current(ctx)
	response, err := json.Marshal(request.Body.Credential)
	if err != nil {
		return nil, apperrors.InvalidInputError("invalid credential", err)
	}
	key, err := h.PasskeyCmd.FinishRegistration(ctx, req.user, req.session.ID, request.Body.Name, response)
	if err != nil {
		return nil, err
	}
	return api.FinishPasskeyRegistration200JSONResponse(toPasskey(key)), nil
}

// (DELETE /api/profile/passkeys/{passkeyId})
func (h Handler) DeletePasskey(ctx context.Context, request api.DeletePasskeyRequestObject) (api.DeletePasskeyResponseObject, error) {
	if err := h.PasskeyCmd.Delete(ctx, current(ctx).user.ID, request.PasskeyId); err != nil {
		return nil, err
	}
	return api.DeletePasskey204Response{}, nil
}

func toOIDCSettings(s signin.OIDC) api.OIDCSettings {
	result := api.OIDCSettings{
		Enabled:              s.Enabled,
		ProviderName:         s.ProviderName,
		ProviderUrl:          s.ProviderURL,
		ClientId:             s.ClientID,
		ClientSecretSet:      s.ClientSecret != "",
		RedirectUrl:          s.RedirectURL,
		DisablePasswordLogin: s.DisablePasswordLogin,
		AutoCreateUsers:      s.AutoCreateUsers,
		AllowedDomains:       s.AllowedDomains,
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
		Enabled:              body.Enabled,
		ProviderName:         body.ProviderName,
		ProviderURL:          body.ProviderUrl,
		ClientID:             body.ClientId,
		RedirectURL:          body.RedirectUrl,
		DisablePasswordLogin: body.DisablePasswordLogin,
		AutoCreateUsers:      body.AutoCreateUsers,
		AllowedDomains:       body.AllowedDomains,
	}
	if body.ClientSecret != nil {
		next.ClientSecret = *body.ClientSecret
	}
	if body.DefaultRoleId != nil {
		next.DefaultRoleID = *body.DefaultRoleId
	}
	saved, err := h.SSOCmd.Save(ctx, req.user, req.session.Method, next)
	if err != nil {
		return nil, err
	}
	return api.UpdateOidcSettings200JSONResponse(toOIDCSettings(saved)), nil
}
