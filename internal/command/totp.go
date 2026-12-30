package command

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/users"
)

const (
	totpPeriod      = 30 // seconds, the library's default
	pendingAttempts = 5
)

// pendingLogin is a password sign-in waiting for its code. updatedAt drops it if
// the user is changed meanwhile.
type pendingLogin struct {
	userID    int
	updatedAt time.Time
}

type TOTPSetup struct {
	Secret string
	URL    string
}

// SetupTOTP makes a secret that does nothing until a code confirms it.
func (c AccountCmd) SetupTOTP(ctx context.Context, user users.User, currentPassword string) (TOTPSetup, error) {
	var none TOTPSetup
	if err := c.checkCurrentPassword(ctx, user, currentPassword); err != nil {
		return none, err
	}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "Statusy", AccountName: user.Email})
	if err != nil {
		return none, apperrors.InternalError("failed to make a two-factor secret", err)
	}
	saved, err := c.totp.SavePending(ctx, user.ID, key.Secret())
	if err != nil {
		return none, err
	}
	if !saved {
		return none, apperrors.ConflictError("two-factor is already on", nil)
	}
	return TOTPSetup{Secret: key.Secret(), URL: key.URL()}, nil
}

func (c AccountCmd) ConfirmTOTP(ctx context.Context, user users.User, code string) error {
	secret, found, err := c.totp.Get(ctx, user.ID)
	if err != nil {
		return err
	}
	if !found || secret.Confirmed {
		return apperrors.ConflictError("there is no two-factor setup to confirm", nil)
	}
	ok, err := c.useCode(ctx, user.ID, secret.Secret, code)
	if err != nil {
		return err
	}
	if !ok {
		return apperrors.InvalidInputError("that code is not right", nil)
	}
	c.lg.InfoContext(ctx, "two-factor turned on", slog.Int("user_id", user.ID))
	return nil
}

func (c AccountCmd) DisableTOTP(ctx context.Context, user users.User, currentPassword string) error {
	if err := c.checkCurrentPassword(ctx, user, currentPassword); err != nil {
		return err
	}
	c.lg.InfoContext(ctx, "two-factor turned off", slog.Int("user_id", user.ID))
	return c.totp.Delete(ctx, user.ID)
}

// LoginTOTP finishes the sign-in named by token.
func (c AccountCmd) LoginTOTP(ctx context.Context, token, code string) (users.User, error) {
	var none users.User
	expired := apperrors.UnauthorizedError("sign-in expired, start again", nil)

	if err := c.passwordLoginAllowed(ctx); err != nil {
		return none, err
	}
	pending, ok := c.pending.attempt(token, pendingAttempts)
	if !ok {
		return none, expired
	}
	user, err := c.CurrentUser(ctx, pending.userID)
	if err != nil || !user.UpdatedAt.Equal(pending.updatedAt) {
		c.pending.delete(token)
		return none, expired
	}
	secret, found, err := c.totp.Get(ctx, user.ID)
	if err != nil {
		return none, err
	}
	if !found || !secret.Confirmed {
		c.pending.delete(token)
		return none, expired
	}
	if ok, err = c.useCode(ctx, user.ID, secret.Secret, code); err != nil {
		return none, err
	}
	if !ok {
		return none, apperrors.UnauthorizedError("that code is not right", nil)
	}
	// Only one request can take it, so one password entry makes one session.
	if _, ok := c.pending.take(token); !ok {
		return none, expired
	}
	return user, c.users.RecordLogin(ctx, user.ID)
}

// useCode accepts a code from the previous, current or next time step, once.
func (c AccountCmd) useCode(ctx context.Context, userID int, secret, code string) (bool, error) {
	if !c.codeThrottle.allow(strconv.Itoa(userID)) {
		return false, errTooManyAttempts()
	}
	code = strings.TrimSpace(code)
	now := time.Now().Unix() / totpPeriod
	for step := now - 1; step <= now+1; step++ {
		want, err := totp.GenerateCode(secret, time.Unix(step*totpPeriod, 0))
		if err != nil {
			return false, apperrors.InternalError("failed to check the code", nil)
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return c.totp.UseStep(ctx, userID, step)
		}
	}
	return false, nil
}
