package command

import (
	"context"
	"log/slog"
	"slices"

	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/roles"
	"github.com/yash492/statusy/internal/domain/users"
)

// RolesCmd is role management. actor is always the signed-in user.
type RolesCmd struct {
	lg    *slog.Logger
	roles roles.Repository
}

func NewRolesCmd(lg *slog.Logger, repo roles.Repository) RolesCmd {
	return RolesCmd{lg: lg, roles: repo}
}

func (c RolesCmd) List(ctx context.Context) ([]roles.Role, error) {
	return c.roles.List(ctx)
}

func (c RolesCmd) Create(ctx context.Context, actor users.User, name string, permissions []string) (roles.Role, error) {
	role, err := buildRole(actor, name, permissions)
	if err != nil {
		return roles.Role{}, err
	}
	c.lg.InfoContext(ctx, "creating role", slog.Int("by", actor.ID))
	return c.roles.Create(ctx, role)
}

func (c RolesCmd) Update(ctx context.Context, actor users.User, id int, name string, permissions []string) (roles.Role, error) {
	current, err := c.roles.Get(ctx, id)
	if err != nil {
		return roles.Role{}, err
	}
	if current.IsSuperAdmin() {
		return roles.Role{}, apperrors.ConflictError("the Super Admin role cannot be edited", nil)
	}
	// Both what the role grants now and what it would grant.
	if !actor.Role.Covers(current) {
		return roles.Role{}, apperrors.ForbiddenError("you cannot edit a role with permissions you do not have", nil)
	}
	role, err := buildRole(actor, name, permissions)
	if err != nil {
		return roles.Role{}, err
	}
	role.ID = id
	c.lg.InfoContext(ctx, "updating role", slog.Int("by", actor.ID), slog.Int("role_id", id))
	return c.roles.Update(ctx, role)
}

func (c RolesCmd) Delete(ctx context.Context, actor users.User, id int) error {
	if id == roles.SuperAdminID {
		return apperrors.ConflictError("the Super Admin role cannot be deleted", nil)
	}
	current, err := c.roles.Get(ctx, id)
	if err != nil {
		return err
	}
	if !actor.Role.Covers(current) {
		return apperrors.ForbiddenError("you cannot delete a role with permissions you do not have", nil)
	}
	c.lg.InfoContext(ctx, "deleting role", slog.Int("by", actor.ID), slog.Int("role_id", id))
	return c.roles.Delete(ctx, id)
}

func buildRole(actor users.User, name string, permissions []string) (roles.Role, error) {
	name, err := validName(name)
	if err != nil {
		return roles.Role{}, err
	}
	for _, p := range permissions {
		if !slices.Contains(roles.Permissions, p) {
			return roles.Role{}, apperrors.InvalidInputError("unknown permission: "+p, nil)
		}
	}

	// Stored in display order, without duplicates.
	role := roles.Role{Name: name, Permissions: []string{}}
	for _, p := range roles.Permissions {
		if slices.Contains(permissions, p) {
			role.Permissions = append(role.Permissions, p)
		}
	}
	if !actor.Role.Covers(role) {
		return roles.Role{}, apperrors.ForbiddenError("you cannot grant permissions you do not have", nil)
	}
	return role, nil
}
