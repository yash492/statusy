package usersdb

import (
	"context"
	_ "embed"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/roles"
	"github.com/yash492/statusy/internal/domain/users"
)

var _ users.Repository = &PostgresUsersRepository{}

// PostgresUsersRepository reads from the primary too: every request is
// authorised from these rows, so replica lag would delay revocation.
type PostgresUsersRepository struct {
	db         *pgxpool.Pool
	sessionTTL time.Duration
	// checking holds a slot per password being checked. Each check keeps a
	// connection busy for a while, so without a limit anyone could take the whole
	// pool by trying to sign in.
	checking chan struct{}
}

// passwordCheckWait is how long a check waits for a slot before it is refused.
const passwordCheckWait = 2 * time.Second

func NewPostgresUsersRepository(writeDB *pgxpool.Pool, sessionTTL time.Duration) *PostgresUsersRepository {
	return &PostgresUsersRepository{
		db: writeDB, sessionTTL: sessionTTL,
		checking: make(chan struct{}, max(1, writeDB.Config().MaxConns/4)),
	}
}

var (
	//go:embed queries/count_users.sql
	countUsersQuery string
	//go:embed queries/lock_users.sql
	lockUsersQuery string
	//go:embed queries/insert_setup_roles.sql
	insertSetupRolesQuery string
	//go:embed queries/get_users.sql
	getUsersQuery string
	//go:embed queries/insert_user.sql
	insertUserQuery string
	//go:embed queries/update_user.sql
	updateUserQuery string
	//go:embed queries/delete_user.sql
	deleteUserQuery string
	//go:embed queries/authenticate.sql
	authenticateQuery string
	//go:embed queries/check_password.sql
	checkPasswordQuery string
	//go:embed queries/record_login.sql
	recordLoginQuery string
	//go:embed queries/update_name.sql
	updateNameQuery string
	//go:embed queries/update_password.sql
	updatePasswordQuery string
	//go:embed queries/get_sessions.sql
	getSessionsQuery string
	//go:embed queries/delete_session.sql
	deleteSessionQuery string
	//go:embed queries/delete_user_sessions.sql
	deleteUserSessionsQuery string
	//go:embed queries/set_token_hash.sql
	setTokenHashQuery string
	//go:embed queries/reset_sign_in.sql
	resetSignInQuery string
)

type userDto struct {
	ID              int        `db:"id"`
	Email           string     `db:"email"`
	Name            string     `db:"name"`
	Status          string     `db:"status"`
	HasPassword     bool       `db:"has_password"`
	LoggedInAt      *time.Time `db:"loggedin_at"`
	CreatedAt       time.Time  `db:"created_at"`
	RoleID          int        `db:"role_id"`
	RoleName        string     `db:"role_name"`
	RolePermissions []string   `db:"role_permissions"`
	Type            string     `db:"type"`
	TOTPEnabled     bool       `db:"totp_enabled"`
	PasskeyCount    int        `db:"passkey_count"`
	UpdatedAt       time.Time  `db:"updated_at"`
}

func (d userDto) toDomain() users.User {
	role := roles.Role{ID: d.RoleID, Name: d.RoleName, Permissions: d.RolePermissions}
	if role.IsSuperAdmin() {
		role.Permissions = roles.Permissions
	}
	return users.User{
		ID:           d.ID,
		Email:        d.Email,
		Name:         d.Name,
		Status:       users.Status(d.Status),
		Role:         role,
		HasPassword:  d.HasPassword,
		LoggedInAt:   d.LoggedInAt,
		CreatedAt:    d.CreatedAt,
		Type:         users.Type(d.Type),
		TOTPEnabled:  d.TOTPEnabled,
		PasskeyCount: d.PasskeyCount,
		UpdatedAt:    d.UpdatedAt,
	}
}

func (r *PostgresUsersRepository) Count(ctx context.Context) (int, error) {
	var n int
	if err := r.db.QueryRow(ctx, countUsersQuery).Scan(&n); err != nil {
		return 0, apperrors.InternalError("failed to count users", err)
	}
	return n, nil
}

func (r *PostgresUsersRepository) Setup(ctx context.Context, user users.User, password string) (users.User, error) {
	err := r.locked(ctx, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, countUsersQuery).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return apperrors.ConflictError("setup has already been completed", nil)
		}

		admin, member, viewer := roles.SetupRoles[0], roles.SetupRoles[1], roles.SetupRoles[2]
		if _, err := tx.Exec(ctx, insertSetupRolesQuery, pgx.NamedArgs{
			"admin_name":         admin.Name,
			"admin_permissions":  admin.Permissions,
			"member_name":        member.Name,
			"member_permissions": member.Permissions,
			"viewer_name":        viewer.Name,
			"viewer_permissions": viewer.Permissions,
		}); err != nil {
			return err
		}

		user.Role.ID = roles.SuperAdminID
		user.Type = users.TypeUser
		return insertUser(ctx, tx, &user, &password, nil)
	})
	if err != nil {
		return users.User{}, userError(err, "failed to set up")
	}
	return r.Get(ctx, user.ID)
}

// checkPassword runs a query that hashes a password, once there is a slot for it.
func (r *PostgresUsersRepository) checkPassword(ctx context.Context, query string, args pgx.NamedArgs, dest ...any) error {
	select {
	case r.checking <- struct{}{}:
		defer func() { <-r.checking }()
	case <-time.After(passwordCheckWait):
		return apperrors.RateLimitedError("too many sign-ins right now, try again in a moment", nil)
	case <-ctx.Done():
		return apperrors.InternalError("failed to check password", ctx.Err())
	}
	if err := r.db.QueryRow(ctx, query, args).Scan(dest...); err != nil {
		return apperrors.InternalError("failed to check password", err)
	}
	return nil
}

func (r *PostgresUsersRepository) Authenticate(ctx context.Context, email, password string) (users.User, bool, error) {
	var id int
	var ok bool
	err := r.checkPassword(ctx, authenticateQuery, pgx.NamedArgs{"email": email, "password": password}, &id, &ok)
	if err != nil {
		return users.User{}, false, err
	}
	if !ok {
		return users.User{}, false, nil
	}
	user, err := r.Get(ctx, id)
	if err != nil {
		return users.User{}, false, err
	}
	return user, true, nil
}

func (r *PostgresUsersRepository) CheckPassword(ctx context.Context, id int, password string) (bool, error) {
	var ok bool
	err := r.checkPassword(ctx, checkPasswordQuery, pgx.NamedArgs{"id": id, "password": password}, &ok)
	return ok, err
}

func (r *PostgresUsersRepository) RecordLogin(ctx context.Context, id int) error {
	if _, err := r.db.Exec(ctx, recordLoginQuery, pgx.NamedArgs{"id": id}); err != nil {
		return apperrors.InternalError("failed to record login", err)
	}
	return nil
}

func (r *PostgresUsersRepository) List(ctx context.Context) ([]users.User, error) {
	return r.query(ctx, userFilter{})
}

func (r *PostgresUsersRepository) Get(ctx context.Context, id int) (users.User, error) {
	if id == 0 {
		return users.User{}, apperrors.NotFoundError("user not found", nil)
	}
	return r.one(ctx, userFilter{id: id})
}

func (r *PostgresUsersRepository) GetByEmail(ctx context.Context, email string) (users.User, error) {
	if email == "" {
		return users.User{}, apperrors.NotFoundError("user not found", nil)
	}
	return r.one(ctx, userFilter{email: email})
}

func (r *PostgresUsersRepository) GetByTokenHash(ctx context.Context, hash string) (users.User, error) {
	if hash == "" {
		return users.User{}, apperrors.NotFoundError("user not found", nil)
	}
	return r.one(ctx, userFilter{tokenHash: hash})
}

// userFilter narrows a user query; zero fields match everyone.
type userFilter struct {
	id        int
	email     string
	tokenHash string
}

func (r *PostgresUsersRepository) one(ctx context.Context, f userFilter) (users.User, error) {
	found, err := r.query(ctx, f)
	if err != nil {
		return users.User{}, err
	}
	if len(found) == 0 {
		return users.User{}, apperrors.NotFoundError("user not found", nil)
	}
	return found[0], nil
}

func (r *PostgresUsersRepository) query(ctx context.Context, f userFilter) ([]users.User, error) {
	rows, err := r.db.Query(ctx, getUsersQuery, pgx.NamedArgs{"id": f.id, "email": f.email, "token_hash": f.tokenHash})
	if err != nil {
		return nil, apperrors.InternalError("failed to query users", err)
	}

	dtos, err := pgx.CollectRows(rows, pgx.RowToStructByName[userDto])
	if err != nil {
		return nil, apperrors.InternalError("failed to collect users", err)
	}

	result := make([]users.User, 0, len(dtos))
	for _, d := range dtos {
		result = append(result, d.toDomain())
	}
	return result, nil
}

func (r *PostgresUsersRepository) Create(ctx context.Context, user users.User, password, tokenHash *string) (users.User, error) {
	if err := insertUser(ctx, r.db, &user, password, tokenHash); err != nil {
		return users.User{}, userError(err, "failed to create user")
	}
	return r.Get(ctx, user.ID)
}

func (r *PostgresUsersRepository) SetTokenHash(ctx context.Context, id int, hash string) error {
	tag, err := r.db.Exec(ctx, setTokenHashQuery, pgx.NamedArgs{"id": id, "hash": hash})
	if err != nil {
		return apperrors.InternalError("failed to set the token", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NotFoundError("API user not found", nil)
	}
	return nil
}

func (r *PostgresUsersRepository) ResetSignIn(ctx context.Context, id int) error {
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, resetSignInQuery, pgx.NamedArgs{"id": id}); err != nil {
			return err
		}
		return deleteUserSessions(ctx, tx, id, "")
	})
	if err != nil {
		return apperrors.InternalError("failed to reset sign-in", err)
	}
	return nil
}

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func insertUser(ctx context.Context, db queryRower, user *users.User, password, tokenHash *string) error {
	return db.QueryRow(ctx, insertUserQuery, pgx.NamedArgs{
		"email":      user.Email,
		"name":       user.Name,
		"password":   password,
		"role_id":    user.Role.ID,
		"status":     string(user.Status),
		"type":       string(user.Type),
		"token_hash": tokenHash,
	}).Scan(&user.ID)
}

func (r *PostgresUsersRepository) Update(ctx context.Context, user users.User, password *string) (users.User, error) {
	err := r.locked(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, updateUserQuery, pgx.NamedArgs{
			"id":       user.ID,
			"email":    user.Email,
			"name":     user.Name,
			"role_id":  user.Role.ID,
			"status":   string(user.Status),
			"password": password,
		})
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return r.unchanged(ctx, user.ID)
		}
		if password == nil && user.Status == users.StatusEnabled {
			return nil
		}
		return deleteUserSessions(ctx, tx, user.ID, "")
	})
	if err != nil {
		return users.User{}, userError(err, "failed to update user")
	}
	return r.Get(ctx, user.ID)
}

func (r *PostgresUsersRepository) Delete(ctx context.Context, id int) error {
	err := r.locked(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, deleteUserQuery, pgx.NamedArgs{"id": id})
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return r.unchanged(ctx, id)
		}
		return deleteUserSessions(ctx, tx, id, "")
	})
	if err != nil {
		return userError(err, "failed to delete user")
	}
	return nil
}

// unchanged explains why a guarded statement matched no row.
func (r *PostgresUsersRepository) unchanged(ctx context.Context, id int) error {
	if _, err := r.Get(ctx, id); err != nil {
		return err
	}
	return apperrors.ConflictError("the last enabled Super Admin cannot be deleted, disabled or demoted", nil)
}

func (r *PostgresUsersRepository) UpdateName(ctx context.Context, id int, name string) error {
	if _, err := r.db.Exec(ctx, updateNameQuery, pgx.NamedArgs{"id": id, "name": name}); err != nil {
		return apperrors.InternalError("failed to update name", err)
	}
	return nil
}

func (r *PostgresUsersRepository) SetPassword(ctx context.Context, id int, password, keepSessionID string) error {
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, updatePasswordQuery, pgx.NamedArgs{"id": id, "password": password}); err != nil {
			return err
		}
		return deleteUserSessions(ctx, tx, id, keepSessionID)
	})
	if err != nil {
		return apperrors.InternalError("failed to change password", err)
	}
	return nil
}

func (r *PostgresUsersRepository) locked(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, lockUsersQuery); err != nil {
			return err
		}
		return fn(tx)
	})
}

func deleteUserSessions(ctx context.Context, tx pgx.Tx, userID int, keepID string) error {
	_, err := tx.Exec(ctx, deleteUserSessionsQuery, pgx.NamedArgs{"user_id": strconv.Itoa(userID), "keep_id": keepID})
	return err
}

func userError(err error, msg string) error {
	if _, ok := errors.AsType[*apperrors.AppError](err); ok {
		return err
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		switch pgErr.Code {
		case "23505":
			return apperrors.ConflictError("a user with this email already exists", err)
		case "23503":
			return apperrors.InvalidInputError("role does not exist", err)
		}
	}
	return apperrors.InternalError(msg, err)
}
