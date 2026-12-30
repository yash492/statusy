package httphandler

import (
	"context"

	"github.com/yash492/statusy/internal/command"
	"github.com/yash492/statusy/internal/domain/roles"
	"github.com/yash492/statusy/internal/domain/users"
	"github.com/yash492/statusy/internal/port/httphandler/generated/api"
)

// (GET /api/users)
func (h Handler) ListUsers(ctx context.Context, _ api.ListUsersRequestObject) (api.ListUsersResponseObject, error) {
	result, err := h.UsersCmd.List(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]api.User, 0, len(result))
	for _, u := range result {
		list = append(list, toUser(u))
	}
	return api.ListUsers200JSONResponse{Users: list}, nil
}

// (GET /api/users/{userId})
func (h Handler) GetUser(ctx context.Context, request api.GetUserRequestObject) (api.GetUserResponseObject, error) {
	user, err := h.UsersCmd.Get(ctx, request.UserId)
	if err != nil {
		return nil, err
	}
	return api.GetUser200JSONResponse(toUser(user)), nil
}

// (POST /api/users)
func (h Handler) CreateUser(ctx context.Context, request api.CreateUserRequestObject) (api.CreateUserResponseObject, error) {
	user, err := h.UsersCmd.Create(ctx, current(ctx).user, command.UserParams{
		Name:     request.Body.Name,
		Email:    request.Body.Email,
		RoleID:   request.Body.RoleId,
		Status:   users.Status(request.Body.Status),
		Password: nonEmpty(request.Body.Password),
	})
	if err != nil {
		return nil, err
	}
	return api.CreateUser200JSONResponse(toUser(user)), nil
}

// nonEmpty treats a blank form field as absent.
func nonEmpty(s *string) *string {
	if s != nil && *s == "" {
		return nil
	}
	return s
}

// (PUT /api/users/{userId})
func (h Handler) UpdateUser(ctx context.Context, request api.UpdateUserRequestObject) (api.UpdateUserResponseObject, error) {
	params := command.UserParams{
		Name:   request.Body.Name,
		RoleID: request.Body.RoleId,
		Status: users.Status(request.Body.Status),
		// A blank field on the form keeps the current password.
		Password: nonEmpty(request.Body.Password),
	}
	params.Email = request.Body.Email
	user, err := h.UsersCmd.Update(ctx, current(ctx).user, request.UserId, params)
	if err != nil {
		return nil, err
	}
	return api.UpdateUser200JSONResponse(toUser(user)), nil
}

// (DELETE /api/users/{userId}/sign-in-methods)
func (h Handler) ResetUserSignInMethods(ctx context.Context, request api.ResetUserSignInMethodsRequestObject) (api.ResetUserSignInMethodsResponseObject, error) {
	if err := h.UsersCmd.ResetSignInMethods(ctx, current(ctx).user, request.UserId); err != nil {
		return nil, err
	}
	return api.ResetUserSignInMethods204Response{}, nil
}

// (DELETE /api/users/{userId})
func (h Handler) DeleteUser(ctx context.Context, request api.DeleteUserRequestObject) (api.DeleteUserResponseObject, error) {
	if err := h.UsersCmd.Delete(ctx, current(ctx).user, request.UserId); err != nil {
		return nil, err
	}
	return api.DeleteUser204Response{}, nil
}

// (GET /api/users/{userId}/sessions)
func (h Handler) ListUserSessions(ctx context.Context, request api.ListUserSessionsRequestObject) (api.ListUserSessionsResponseObject, error) {
	sessions, err := h.UsersCmd.Sessions(ctx, request.UserId)
	if err != nil {
		return nil, err
	}
	return api.ListUserSessions200JSONResponse{Sessions: toSessions(sessions, current(ctx).session.ID)}, nil
}

// (DELETE /api/users/{userId}/sessions)
func (h Handler) DeleteUserSessions(ctx context.Context, request api.DeleteUserSessionsRequestObject) (api.DeleteUserSessionsResponseObject, error) {
	if err := h.UsersCmd.EndSessions(ctx, current(ctx).user, request.UserId); err != nil {
		return nil, err
	}
	return api.DeleteUserSessions204Response{}, nil
}

// (GET /api/roles)
func (h Handler) ListRoles(ctx context.Context, _ api.ListRolesRequestObject) (api.ListRolesResponseObject, error) {
	result, err := h.RolesCmd.List(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]api.Role, 0, len(result))
	for _, r := range result {
		list = append(list, toRole(r))
	}
	return api.ListRoles200JSONResponse{Roles: list}, nil
}

// (POST /api/roles)
func (h Handler) CreateRole(ctx context.Context, request api.CreateRoleRequestObject) (api.CreateRoleResponseObject, error) {
	role, err := h.RolesCmd.Create(ctx, current(ctx).user, request.Body.Name, request.Body.Permissions)
	if err != nil {
		return nil, err
	}
	return api.CreateRole200JSONResponse(toRole(role)), nil
}

// (PUT /api/roles/{roleId})
func (h Handler) UpdateRole(ctx context.Context, request api.UpdateRoleRequestObject) (api.UpdateRoleResponseObject, error) {
	role, err := h.RolesCmd.Update(ctx, current(ctx).user, request.RoleId, request.Body.Name, request.Body.Permissions)
	if err != nil {
		return nil, err
	}
	return api.UpdateRole200JSONResponse(toRole(role)), nil
}

// (DELETE /api/roles/{roleId})
func (h Handler) DeleteRole(ctx context.Context, request api.DeleteRoleRequestObject) (api.DeleteRoleResponseObject, error) {
	if err := h.RolesCmd.Delete(ctx, current(ctx).user, request.RoleId); err != nil {
		return nil, err
	}
	return api.DeleteRole204Response{}, nil
}

func toUser(u users.User) api.User {
	return api.User{
		TotpEnabled:  u.TOTPEnabled,
		PasskeyCount: u.PasskeyCount,
		Id:           u.ID,
		Name:         u.Name,
		Email:        u.Email,
		Status:       api.UserStatus(u.Status),
		Role:         api.RoleRef{Id: u.Role.ID, Name: u.Role.Name},
		LoggedinAt:   u.LoggedInAt,
		CreatedAt:    u.CreatedAt,
		HasPassword:  u.HasPassword,
	}
}

func toRole(r roles.Role) api.Role {
	permissions := r.Permissions
	if permissions == nil {
		permissions = []string{}
	}
	return api.Role{
		Id:           r.ID,
		Name:         r.Name,
		Permissions:  permissions,
		IsSuperAdmin: r.IsSuperAdmin(),
		UserCount:    r.UserCount,
	}
}
