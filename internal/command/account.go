package command

import (
	"context"
	"log/slog"
	"net/mail"
	"strings"
	"unicode"

	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/signin"
	"github.com/yash492/statusy/internal/domain/users"
)

const (
	minPasswordBytes = 8
	// bcrypt ignores anything past 72 bytes.
	maxPasswordBytes = 72
	maxEmailBytes    = 254
)

// AccountCmd covers setup, signing in and a user's own profile.
type AccountCmd struct {
	lg       *slog.Logger
	users    users.Repository
	sessions users.SessionRepository
	totp     users.TOTPRepository
	settings signin.Repository
	throttle *loginThrottle
	// Wrong codes count against the user, however often they start again.
	codeThrottle *loginThrottle
	pending      *pendingStore[pendingLogin]
}

func NewAccountCmd(lg *slog.Logger, repo users.Repository, sessions users.SessionRepository, totp users.TOTPRepository, settings signin.Repository) AccountCmd {
	return AccountCmd{
		lg: lg, users: repo, sessions: sessions, totp: totp, settings: settings,
		throttle: newLoginThrottle(), codeThrottle: newLoginThrottle(),
		pending: newPendingStore[pendingLogin](),
	}
}

func (c AccountCmd) SetupRequired(ctx context.Context) (bool, error) {
	n, err := c.users.Count(ctx)
	return n == 0, err
}

type SetupParams struct {
	Name     string
	Email    string
	Password string
}

// Setup creates the first user as Super Admin.
func (c AccountCmd) Setup(ctx context.Context, p SetupParams) (users.User, error) {
	required, err := c.SetupRequired(ctx)
	if err != nil {
		return users.User{}, err
	}
	// Repeated under a lock by the repository; this only picks the better error.
	if !required {
		return users.User{}, apperrors.ConflictError("setup has already been completed", nil)
	}

	name, err := validName(p.Name)
	if err != nil {
		return users.User{}, err
	}
	email, err := validEmail(p.Email)
	if err != nil {
		return users.User{}, err
	}
	if err := validPassword(p.Password); err != nil {
		return users.User{}, err
	}

	user, err := c.users.Setup(ctx, users.User{Name: name, Email: email, Status: users.StatusEnabled}, p.Password)
	if err != nil {
		return users.User{}, err
	}
	c.lg.InfoContext(ctx, "first-run setup completed", slog.Int("user_id", user.ID))
	return user, c.users.RecordLogin(ctx, user.ID)
}

// LoginResult is a signed-in user, or, when they have two-factor on, the token
// of a sign-in waiting for its code.
type LoginResult struct {
	User    users.User
	Pending string
}

// Login gives the same error for an unknown email, a wrong password and a
// disabled user.
func (c AccountCmd) Login(ctx context.Context, email, password string) (LoginResult, error) {
	var none LoginResult
	invalid := apperrors.UnauthorizedError("invalid email or password", nil)

	if err := c.passwordLoginAllowed(ctx); err != nil {
		return none, err
	}
	email = normalizeEmail(email)
	if len(email) > maxEmailBytes || len(password) > maxPasswordBytes ||
		strings.ContainsRune(email, 0) || strings.ContainsRune(password, 0) {
		return none, invalid
	}
	if !c.throttle.allow(email) {
		return none, errTooManyAttempts()
	}

	user, ok, err := c.users.Authenticate(ctx, email, password)
	if err != nil {
		return none, err
	}
	if !ok || user.Status != users.StatusEnabled {
		return none, invalid
	}
	if user.TOTPEnabled {
		token := randomToken()
		c.pending.put(token, pendingLogin{userID: user.ID, updatedAt: user.UpdatedAt})
		return LoginResult{Pending: token}, nil
	}
	return LoginResult{User: user}, c.users.RecordLogin(ctx, user.ID)
}

func errTooManyAttempts() error {
	return apperrors.RateLimitedError("too many attempts, try again in a minute", nil)
}

func (c AccountCmd) passwordLoginAllowed(ctx context.Context) error {
	return passwordLoginAllowed(ctx, c.settings)
}

func passwordLoginAllowed(ctx context.Context, repo signin.Repository) error {
	settings, err := repo.OIDC(ctx)
	if err != nil {
		return err
	}
	if settings.DisablePasswordLogin {
		return apperrors.ForbiddenError("password sign-in is turned off", nil)
	}
	return nil
}

// CurrentUser loads the user of a session, rejecting deleted and disabled ones.
func (c AccountCmd) CurrentUser(ctx context.Context, id int) (users.User, error) {
	user, err := c.users.Get(ctx, id)
	if appErr, ok := err.(*apperrors.AppError); ok && appErr.Type == apperrors.TypeNotFound {
		return users.User{}, apperrors.UnauthorizedError("not signed in", err)
	}
	if err != nil {
		return users.User{}, err
	}
	if user.Status != users.StatusEnabled {
		return users.User{}, apperrors.UnauthorizedError("not signed in", nil)
	}
	return user, nil
}

func (c AccountCmd) UpdateName(ctx context.Context, userID int, name string) (users.User, error) {
	name, err := validName(name)
	if err != nil {
		return users.User{}, err
	}
	if err := c.users.UpdateName(ctx, userID, name); err != nil {
		return users.User{}, err
	}
	return c.users.Get(ctx, userID)
}

// ChangePassword keeps the session it was made from and ends the others.
func (c AccountCmd) ChangePassword(ctx context.Context, user users.User, current, next, sessionID string) error {
	if err := c.passwordLoginAllowed(ctx); err != nil {
		return err
	}
	if err := c.checkCurrentPassword(ctx, user, current); err != nil {
		return err
	}
	if err := validPassword(next); err != nil {
		return err
	}
	return c.users.SetPassword(ctx, user.ID, next, sessionID)
}

// checkCurrentPassword confirms who is at the keyboard before a sensitive change.
func (c AccountCmd) checkCurrentPassword(ctx context.Context, user users.User, current string) error {
	return checkCurrentPassword(ctx, c.users, c.throttle, user, current)
}

func checkCurrentPassword(ctx context.Context, repo users.Repository, throttle *loginThrottle, user users.User, current string) error {
	if !throttle.allow(user.Email) {
		return errTooManyAttempts()
	}
	ok := len(current) <= maxPasswordBytes && !strings.ContainsRune(current, 0)
	if ok {
		var err error
		if ok, err = repo.CheckPassword(ctx, user.ID, current); err != nil {
			return err
		}
	}
	if !ok {
		// Not 401: the session itself is fine.
		return apperrors.InvalidInputError("current password is incorrect", nil)
	}
	return nil
}

func (c AccountCmd) Sessions(ctx context.Context, userID int) ([]users.Session, error) {
	return c.sessions.List(ctx, userID)
}

// EndSession ends one of the user's own sessions, named by its hash.
func (c AccountCmd) EndSession(ctx context.Context, userID int, hash string) error {
	return c.sessions.Delete(ctx, userID, hash)
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validEmail(email string) (string, error) {
	// Lower-casing turns some other letters into plain ones, which could make one
	// address match another's account.
	if strings.ContainsFunc(email, func(r rune) bool { return r > unicode.MaxASCII }) {
		return "", apperrors.InvalidInputError("enter a valid email address", nil)
	}
	email = normalizeEmail(email)
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > maxEmailBytes || strings.ContainsRune(email, 0) {
		return "", apperrors.InvalidInputError("enter a valid email address", nil)
	}
	return email, nil
}

func validName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsRune(name, 0) {
		return "", apperrors.InvalidInputError("name cannot be empty", nil)
	}
	return name, nil
}

func validPassword(password string) error {
	if len(password) < minPasswordBytes || len(password) > maxPasswordBytes || strings.ContainsRune(password, 0) {
		return apperrors.InvalidInputError("password must be 8 to 72 characters (accents and emoji count as more than one)", nil)
	}
	return nil
}
