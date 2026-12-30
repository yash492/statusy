package httphandler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/yash492/statusy/internal/command"
	"github.com/yash492/statusy/internal/domain/users"
	"github.com/yash492/statusy/internal/port/httphandler/generated/api"
)

// (GET /api/auth/status)
func (h Handler) GetAuthStatus(ctx context.Context, _ api.GetAuthStatusRequestObject) (api.GetAuthStatusResponseObject, error) {
	required, err := h.AccountCmd.SetupRequired(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := h.SSOCmd.Settings(ctx)
	if err != nil {
		return nil, err
	}
	return api.GetAuthStatus200JSONResponse{
		SetupRequired:        required,
		PasswordLoginEnabled: !settings.DisablePasswordLogin,
		PasskeysEnabled:      h.PasskeyCmd.Enabled(),
		Oidc:                 api.OIDCStatus{Enabled: settings.Enabled, ProviderName: settings.ProviderName},
	}, nil
}

// (POST /api/auth/setup)
func (h Handler) Setup(ctx context.Context, request api.SetupRequestObject) (api.SetupResponseObject, error) {
	user, err := h.AccountCmd.Setup(ctx, command.SetupParams{
		Name:     request.Body.Name,
		Email:    request.Body.Email,
		Password: request.Body.Password,
	})
	if err != nil {
		return nil, err
	}
	if err := h.signIn(ctx, user, users.MethodPassword); err != nil {
		return nil, err
	}
	return api.Setup200JSONResponse(toMe(user, users.MethodPassword)), nil
}

// (POST /api/auth/login)
func (h Handler) Login(ctx context.Context, request api.LoginRequestObject) (api.LoginResponseObject, error) {
	result, err := h.AccountCmd.Login(ctx, request.Body.Email, request.Body.Password)
	if err != nil {
		return nil, err
	}
	if result.Pending != "" {
		h.setFlowCookie(ctx, totpCookie, result.Pending)
		return api.Login202JSONResponse{TwoFactorRequired: true}, nil
	}
	if err := h.signIn(ctx, result.User, users.MethodPassword); err != nil {
		return nil, err
	}
	return api.Login200JSONResponse(toMe(result.User, users.MethodPassword)), nil
}

func (h Handler) signIn(ctx context.Context, user users.User, method string) error {
	req := current(ctx)
	return h.Sessions.Create(req.w, req.r, user.ID, method)
}

// (POST /api/auth/logout)
func (h Handler) Logout(ctx context.Context, _ api.LogoutRequestObject) (api.LogoutResponseObject, error) {
	req := current(ctx)
	if err := h.Sessions.Destroy(req.w, req.r); err != nil {
		return nil, err
	}
	return api.Logout204Response{}, nil
}

// (GET /api/profile)
func (h Handler) GetProfile(ctx context.Context, _ api.GetProfileRequestObject) (api.GetProfileResponseObject, error) {
	req := current(ctx)
	return api.GetProfile200JSONResponse(toMe(req.user, req.session.Method)), nil
}

// (PUT /api/profile)
func (h Handler) UpdateProfile(ctx context.Context, request api.UpdateProfileRequestObject) (api.UpdateProfileResponseObject, error) {
	user, err := h.AccountCmd.UpdateName(ctx, current(ctx).user.ID, request.Body.Name)
	if err != nil {
		return nil, err
	}
	return api.UpdateProfile200JSONResponse(toMe(user, current(ctx).session.Method)), nil
}

// (PUT /api/profile/password)
func (h Handler) ChangePassword(ctx context.Context, request api.ChangePasswordRequestObject) (api.ChangePasswordResponseObject, error) {
	req := current(ctx)
	err := h.AccountCmd.ChangePassword(ctx, req.user, request.Body.CurrentPassword, request.Body.NewPassword, req.session.ID)
	if err != nil {
		return nil, err
	}
	return api.ChangePassword204Response{}, nil
}

// (GET /api/profile/sessions)
func (h Handler) ListProfileSessions(ctx context.Context, _ api.ListProfileSessionsRequestObject) (api.ListProfileSessionsResponseObject, error) {
	req := current(ctx)
	sessions, err := h.AccountCmd.Sessions(ctx, req.user.ID)
	if err != nil {
		return nil, err
	}
	return api.ListProfileSessions200JSONResponse{Sessions: toSessions(sessions, req.session.ID)}, nil
}

// (DELETE /api/profile/sessions/{sessionHash})
func (h Handler) DeleteProfileSession(ctx context.Context, request api.DeleteProfileSessionRequestObject) (api.DeleteProfileSessionResponseObject, error) {
	if err := h.AccountCmd.EndSession(ctx, current(ctx).user.ID, request.SessionHash); err != nil {
		return nil, err
	}
	return api.DeleteProfileSession204Response{}, nil
}

func toMe(u users.User, method string) api.Me {
	permissions := u.Role.Permissions
	if permissions == nil {
		permissions = []string{}
	}
	return api.Me{
		Id:          u.ID,
		Name:        u.Name,
		Email:       u.Email,
		Role:        api.RoleRef{Id: u.Role.ID, Name: u.Role.Name},
		Permissions: permissions,
		HasPassword: u.HasPassword,
		TotpEnabled: u.TOTPEnabled,
		Method:      api.MeMethod(method),
	}
}

func toSessions(sessions []users.Session, currentID string) []api.Session {
	sum := sha256.Sum256([]byte(currentID))
	currentHash := hex.EncodeToString(sum[:])

	result := make([]api.Session, 0, len(sessions))
	for _, s := range sessions {
		result = append(result, api.Session{
			Id:         s.ID,
			Ip:         s.IP,
			Os:         s.OS,
			Browser:    s.Browser,
			Method:     s.Method,
			CreatedAt:  s.CreatedAt,
			LastActive: s.LastActive,
			IsCurrent:  s.ID == currentHash,
		})
	}
	return result
}
