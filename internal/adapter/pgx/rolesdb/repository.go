package rolesdb

import (
	"context"
	_ "embed"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/roles"
)

var _ roles.Repository = &PostgresRolesRepository{}

type PostgresRolesRepository struct {
	readDB  *pgxpool.Pool
	writeDB *pgxpool.Pool
}

func NewPostgresRolesRepository(readDB, writeDB *pgxpool.Pool) *PostgresRolesRepository {
	return &PostgresRolesRepository{readDB: readDB, writeDB: writeDB}
}

//go:embed queries/get_roles.sql
var getRolesQuery string

//go:embed queries/insert_role.sql
var insertRoleQuery string

//go:embed queries/update_role.sql
var updateRoleQuery string

//go:embed queries/delete_role.sql
var deleteRoleQuery string

type roleDto struct {
	ID          int      `db:"id"`
	Name        string   `db:"name"`
	Permissions []string `db:"permissions"`
	UserCount   int      `db:"user_count"`
}

func (r *PostgresRolesRepository) List(ctx context.Context) ([]roles.Role, error) {
	return query(ctx, r.readDB, 0)
}

func (r *PostgresRolesRepository) Get(ctx context.Context, id int) (roles.Role, error) {
	// Read from the primary: this backs permission checks on writes.
	found, err := query(ctx, r.writeDB, id)
	if err != nil {
		return roles.Role{}, err
	}
	if id == 0 || len(found) == 0 {
		return roles.Role{}, apperrors.NotFoundError("role not found", nil)
	}
	return found[0], nil
}

func query(ctx context.Context, db *pgxpool.Pool, id int) ([]roles.Role, error) {
	rows, err := db.Query(ctx, getRolesQuery, pgx.NamedArgs{"id": id})
	if err != nil {
		return nil, apperrors.InternalError("failed to query roles", err)
	}

	dtos, err := pgx.CollectRows(rows, pgx.RowToStructByName[roleDto])
	if err != nil {
		return nil, apperrors.InternalError("failed to collect roles", err)
	}

	result := make([]roles.Role, 0, len(dtos))
	for _, d := range dtos {
		role := roles.Role{ID: d.ID, Name: d.Name, Permissions: d.Permissions, UserCount: d.UserCount}
		if role.IsSuperAdmin() {
			role.Permissions = roles.Permissions
		}
		result = append(result, role)
	}
	return result, nil
}

func (r *PostgresRolesRepository) Create(ctx context.Context, role roles.Role) (roles.Role, error) {
	err := r.writeDB.QueryRow(ctx, insertRoleQuery, pgx.NamedArgs{
		"name":        role.Name,
		"permissions": role.Permissions,
	}).Scan(&role.ID)
	if err != nil {
		return roles.Role{}, writeError(err, "failed to create role")
	}
	return r.Get(ctx, role.ID)
}

func (r *PostgresRolesRepository) Update(ctx context.Context, role roles.Role) (roles.Role, error) {
	tag, err := r.writeDB.Exec(ctx, updateRoleQuery, pgx.NamedArgs{
		"id":          role.ID,
		"name":        role.Name,
		"permissions": role.Permissions,
	})
	if err != nil {
		return roles.Role{}, writeError(err, "failed to update role")
	}
	if tag.RowsAffected() == 0 {
		return roles.Role{}, apperrors.NotFoundError("role not found", nil)
	}
	return r.Get(ctx, role.ID)
}

func (r *PostgresRolesRepository) Delete(ctx context.Context, id int) error {
	tag, err := r.writeDB.Exec(ctx, deleteRoleQuery, pgx.NamedArgs{"id": id})
	if err != nil {
		// 23001 (restrict_violation) is what Postgres 18 reports for ON DELETE RESTRICT.
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && (pgErr.Code == "23001" || pgErr.Code == "23503") {
			return apperrors.ConflictError("role is assigned to users", err)
		}
		return apperrors.InternalError("failed to delete role", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NotFoundError("role not found", nil)
	}
	return nil
}

func writeError(err error, msg string) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
		return apperrors.ConflictError("a role with this name already exists", err)
	}
	return apperrors.InternalError(msg, err)
}
