package command

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"

	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/roles"
	"github.com/yash492/statusy/internal/domain/signin"
	"github.com/yash492/statusy/internal/domain/users"
)

// UsersCmd is user management. actor is always the signed-in user.
type UsersCmd struct {
	lg       *slog.Logger
	users    users.Repository
	roles    roles.Repository
	sessions users.SessionRepository
	settings signin.Repository
}

func NewUsersCmd(lg *slog.Logger, repo users.Repository, rolesRepo roles.Repository, sessions users.SessionRepository, settings signin.Repository) UsersCmd {
	return UsersCmd{lg: lg, users: repo, roles: rolesRepo, sessions: sessions, settings: settings}
}

type UserParams struct {
	Type     users.Type // only read on create; empty means a person
	Name     string
	Email    string
	RoleID   int
	Status   users.Status
	Password *string // optional on update
}

func (c UsersCmd) List(ctx context.Context) ([]users.User, error) {
	return c.users.List(ctx)
}

func (c UsersCmd) Get(ctx context.Context, id int) (users.User, error) {
	return c.users.Get(ctx, id)
}

// Create returns the token too for an API user. It is not stored and cannot be
// shown again.
func (c UsersCmd) Create(ctx context.Context, actor users.User, p UserParams) (users.User, string, error) {
	var none users.User
	if p.Type == "" {
		p.Type = users.TypeUser
	}
	if p.Type != users.TypeUser && p.Type != users.TypeAPI {
		return none, "", apperrors.InvalidInputError("type must be user or api", nil)
	}
	user, err := c.build(ctx, actor, p)
	if err != nil {
		return none, "", err
	}

	var token string
	var tokenHash *string
	if p.Type == users.TypeAPI {
		token = randomToken()
		hash := hashToken(token)
		tokenHash = &hash
	} else if p.Password == nil {
		settings, err := c.settings.OIDC(ctx)
		if err != nil {
			return none, "", err
		}
		if !settings.Enabled {
			return none, "", apperrors.InvalidInputError("password is required", nil)
		}
	}
	c.lg.InfoContext(ctx, "creating user", slog.Int("by", actor.ID), slog.Int("role_id", user.Role.ID), slog.String("type", string(p.Type)))
	created, err := c.users.Create(ctx, user, p.Password, tokenHash)
	if err != nil {
		return none, "", err
	}
	return created, token, nil
}

func (c UsersCmd) Update(ctx context.Context, actor users.User, id int, p UserParams) (users.User, error) {
	target, err := c.coveredTarget(ctx, actor, id)
	if err != nil {
		return users.User{}, err
	}
	p.Type = target.Type
	user, err := c.build(ctx, actor, p)
	if err != nil {
		return users.User{}, err
	}
	user.ID = id
	if id == actor.ID && user.Status != users.StatusEnabled {
		return users.User{}, apperrors.ConflictError("you cannot disable yourself", nil)
	}
	// The profile asks for the current password, so that a borrowed session is
	// not enough.
	if id == actor.ID && p.Password != nil {
		return users.User{}, apperrors.ConflictError("change your own password from your profile", nil)
	}
	c.lg.InfoContext(ctx, "updating user", slog.Int("by", actor.ID), slog.Int("user_id", id))
	return c.users.Update(ctx, user, p.Password)
}

// RegenerateToken ends the old token at once. Holding a token is being that
// user, so the actor must cover their role.
func (c UsersCmd) RegenerateToken(ctx context.Context, actor users.User, id int) (string, error) {
	target, err := c.coveredTarget(ctx, actor, id)
	if err != nil {
		return "", err
	}
	if target.Type != users.TypeAPI {
		return "", apperrors.InvalidInputError("only API users have a token", nil)
	}
	token := randomToken()
	c.lg.InfoContext(ctx, "regenerating token", slog.Int("by", actor.ID), slog.Int("user_id", id))
	if err := c.users.SetTokenHash(ctx, id, hashToken(token)); err != nil {
		return "", err
	}
	return token, nil
}

// ResetSignInMethods removes TOTP and passkeys and ends the user's sessions.
func (c UsersCmd) ResetSignInMethods(ctx context.Context, actor users.User, id int) error {
	if _, err := c.coveredTarget(ctx, actor, id); err != nil {
		return err
	}
	if id == actor.ID {
		return apperrors.ConflictError("change your own sign-in methods from your profile", nil)
	}
	c.lg.InfoContext(ctx, "resetting sign-in methods", slog.Int("by", actor.ID), slog.Int("user_id", id))
	return c.users.ResetSignIn(ctx, id)
}

// ResetSignInByEmail is the same from the server, with nobody signed in.
func (c UsersCmd) ResetSignInByEmail(ctx context.Context, email string) error {
	user, err := c.users.GetByEmail(ctx, normalizeEmail(email))
	if err != nil {
		return err
	}
	return c.users.ResetSignIn(ctx, user.ID)
}

// Authenticate returns the API user holding token.
func (c UsersCmd) Authenticate(ctx context.Context, token string) (users.User, error) {
	unauthorized := apperrors.UnauthorizedError("invalid token", nil)
	if token == "" {
		return users.User{}, unauthorized
	}
	user, err := c.users.GetByTokenHash(ctx, hashToken(token))
	if appErr, ok := err.(*apperrors.AppError); ok && appErr.Type == apperrors.TypeNotFound {
		return users.User{}, unauthorized
	}
	if err != nil {
		return users.User{}, err
	}
	if user.Type != users.TypeAPI || user.Status != users.StatusEnabled {
		return users.User{}, unauthorized
	}
	return user, nil
}

// hashToken needs no salt or stretching: the token is 32 random bytes.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (c UsersCmd) Delete(ctx context.Context, actor users.User, id int) error {
	if _, err := c.coveredTarget(ctx, actor, id); err != nil {
		return err
	}
	if id == actor.ID {
		return apperrors.ConflictError("you cannot delete yourself", nil)
	}
	c.lg.InfoContext(ctx, "deleting user", slog.Int("by", actor.ID), slog.Int("user_id", id))
	return c.users.Delete(ctx, id)
}

func (c UsersCmd) Sessions(ctx context.Context, id int) ([]users.Session, error) {
	if _, err := c.users.Get(ctx, id); err != nil {
		return nil, err
	}
	return c.sessions.List(ctx, id)
}

func (c UsersCmd) EndSessions(ctx context.Context, actor users.User, id int) error {
	if _, err := c.coveredTarget(ctx, actor, id); err != nil {
		return err
	}
	return c.sessions.DeleteAll(ctx, id)
}

// target loads a user the actor is about to change.
func (c UsersCmd) target(ctx context.Context, actor users.User, id int) (users.User, error) {
	user, err := c.users.Get(ctx, id)
	if err != nil {
		return users.User{}, err
	}
	if user.Role.IsSuperAdmin() && !actor.Role.IsSuperAdmin() {
		return users.User{}, apperrors.ForbiddenError("only a Super Admin can change a Super Admin", nil)
	}
	return user, nil
}

func (c UsersCmd) coveredTarget(ctx context.Context, actor users.User, id int) (users.User, error) {
	user, err := c.target(ctx, actor, id)
	if err != nil {
		return users.User{}, err
	}
	if !actor.Role.Covers(user.Role) {
		return users.User{}, apperrors.ForbiddenError("you cannot do this for a user with permissions you do not have", nil)
	}
	return user, nil
}

// build validates p, including that the actor may hand out its role.
func (c UsersCmd) build(ctx context.Context, actor users.User, p UserParams) (users.User, error) {
	name, err := validName(p.Name)
	if err != nil {
		return users.User{}, err
	}
	var email string
	if p.Type == users.TypeAPI {
		if p.Password != nil {
			return users.User{}, apperrors.InvalidInputError("API users have no password", nil)
		}
	} else if email, err = validEmail(p.Email); err != nil {
		return users.User{}, err
	}
	if p.Status != users.StatusEnabled && p.Status != users.StatusDisabled {
		return users.User{}, apperrors.InvalidInputError("status must be enabled or disabled", nil)
	}
	if p.Password != nil {
		if err := passwordLoginAllowed(ctx, c.settings); err != nil {
			return users.User{}, err
		}
		if err := validPassword(*p.Password); err != nil {
			return users.User{}, err
		}
	}

	role, err := c.roles.Get(ctx, p.RoleID)
	if err != nil {
		if appErr, ok := err.(*apperrors.AppError); ok && appErr.Type == apperrors.TypeNotFound {
			return users.User{}, apperrors.InvalidInputError("role does not exist", err)
		}
		return users.User{}, err
	}
	if !actor.Role.Covers(role) {
		return users.User{}, apperrors.ForbiddenError("you cannot assign a role with permissions you do not have", nil)
	}

	return users.User{Type: p.Type, Name: name, Email: email, Status: p.Status, Role: role}, nil
}
