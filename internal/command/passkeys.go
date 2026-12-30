package command

import (
	"context"
	"errors"
	"log/slog"

	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/signin"
	"github.com/yash492/statusy/internal/domain/users"
)

const maxPasskeyNameBytes = 100

// PasskeyCmd adds passkeys and signs in with them.
type PasskeyCmd struct {
	lg    *slog.Logger
	users users.Repository
	keys  users.PasskeyRepository
	// nil when auth.root_url is not set.
	passkeys signin.Passkeys
	throttle *loginThrottle
	// Challenges. Kept apart because anyone can start a login, and enough of them
	// push the oldest out.
	registrations *pendingStore[[]byte] // by session
	logins        *pendingStore[[]byte] // by a random token
}

func NewPasskeyCmd(lg *slog.Logger, repo users.Repository, keys users.PasskeyRepository, passkeys signin.Passkeys) PasskeyCmd {
	return PasskeyCmd{
		lg: lg, users: repo, keys: keys, passkeys: passkeys,
		throttle: newLoginThrottle(), registrations: newPendingStore[[]byte](), logins: newPendingStore[[]byte](),
	}
}

func (c PasskeyCmd) Enabled() bool {
	return c.passkeys != nil
}

func (c PasskeyCmd) enabled() error {
	if !c.Enabled() {
		return apperrors.NotFoundError("passkeys are not set up", nil)
	}
	return nil
}

func (c PasskeyCmd) List(ctx context.Context, userID int) ([]users.Passkey, error) {
	if err := c.enabled(); err != nil {
		return nil, err
	}
	return c.keys.List(ctx, userID)
}

func (c PasskeyCmd) owner(ctx context.Context, user users.User) (signin.PasskeyUser, error) {
	keys, err := c.keys.List(ctx, user.ID)
	if err != nil {
		return signin.PasskeyUser{}, err
	}
	result := signin.PasskeyUser{User: user}
	for _, k := range keys {
		result.Credentials = append(result.Credentials, k.Credential)
	}
	return result, nil
}

// BeginRegistration needs the current password of anyone who has one.
func (c PasskeyCmd) BeginRegistration(ctx context.Context, user users.User, sessionID, currentPassword string) ([]byte, error) {
	if err := c.enabled(); err != nil {
		return nil, err
	}
	if user.HasPassword {
		if err := checkCurrentPassword(ctx, c.users, c.throttle, user, currentPassword); err != nil {
			return nil, err
		}
	}
	owner, err := c.owner(ctx, user)
	if err != nil {
		return nil, err
	}
	options, state, err := c.passkeys.BeginRegistration(owner)
	if err != nil {
		return nil, apperrors.InternalError("failed to start adding a passkey", err)
	}
	c.registrations.put(sessionID, state)
	return options, nil
}

func (c PasskeyCmd) FinishRegistration(ctx context.Context, user users.User, sessionID, name string, response []byte) (users.Passkey, error) {
	var none users.Passkey
	if err := c.enabled(); err != nil {
		return none, err
	}
	name, err := validName(name)
	if err != nil {
		return none, err
	}
	if len(name) > maxPasskeyNameBytes {
		return none, apperrors.InvalidInputError("name is too long", nil)
	}
	state, ok := c.registrations.take(sessionID)
	if !ok {
		return none, apperrors.InvalidInputError("adding the passkey took too long, try again", nil)
	}
	owner, err := c.owner(ctx, user)
	if err != nil {
		return none, err
	}
	credential, err := c.passkeys.FinishRegistration(owner, state, response)
	if errors.Is(err, signin.ErrPasskeyRefused) {
		return none, apperrors.InvalidInputError("the passkey was not accepted", err)
	}
	if err != nil {
		return none, apperrors.InternalError("failed to add the passkey", err)
	}
	c.lg.InfoContext(ctx, "passkey added", slog.Int("user_id", user.ID))
	return c.keys.Create(ctx, users.Passkey{UserID: user.ID, Name: name, Credential: credential})
}

func (c PasskeyCmd) Delete(ctx context.Context, userID, id int) error {
	if err := c.enabled(); err != nil {
		return err
	}
	return c.keys.Delete(ctx, userID, id)
}

// BeginLogin returns the options and the token that finishes this attempt.
func (c PasskeyCmd) BeginLogin() (options []byte, token string, err error) {
	if err := c.enabled(); err != nil {
		return nil, "", err
	}
	options, state, err := c.passkeys.BeginLogin()
	if err != nil {
		return nil, "", apperrors.InternalError("failed to start the sign-in", err)
	}
	token = randomToken()
	c.logins.put(token, state)
	return options, token, nil
}

func (c PasskeyCmd) FinishLogin(ctx context.Context, token string, response []byte) (users.User, error) {
	var none users.User
	if err := c.enabled(); err != nil {
		return none, err
	}
	refused := func(err error) error {
		return apperrors.UnauthorizedError("the passkey was not accepted", err)
	}
	state, ok := c.logins.take(token)
	if !ok {
		return none, apperrors.UnauthorizedError("sign-in expired, start again", nil)
	}

	var user users.User
	_, credential, err := c.passkeys.FinishLogin(state, response, func(id int) (signin.PasskeyUser, error) {
		found, err := c.users.Get(ctx, id)
		if err != nil {
			return signin.PasskeyUser{}, err
		}
		if found.Status != users.StatusEnabled || found.Type != users.TypeUser {
			return signin.PasskeyUser{}, errors.New("user may not sign in")
		}
		user = found
		return c.owner(ctx, found)
	})
	if err != nil {
		return none, refused(err)
	}
	if err := c.keys.Used(ctx, credential); err != nil {
		return none, err
	}
	return user, c.users.RecordLogin(ctx, user.ID)
}
