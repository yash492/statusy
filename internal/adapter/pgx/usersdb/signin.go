package usersdb

import (
	"context"
	_ "embed"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/users"
)

var (
	//go:embed queries/get_totp.sql
	getTOTPQuery string
	//go:embed queries/save_pending_totp.sql
	savePendingTOTPQuery string
	//go:embed queries/use_totp_step.sql
	useTOTPStepQuery string
	//go:embed queries/delete_totp.sql
	deleteTOTPQuery string
)

// TOTP is the users.TOTPRepository view of this repository.
func (r *PostgresUsersRepository) TOTP() users.TOTPRepository {
	return totpRepository{r}
}

type totpRepository struct{ r *PostgresUsersRepository }

func (t totpRepository) Get(ctx context.Context, userID int) (users.TOTP, bool, error) {
	var totp users.TOTP
	err := t.r.db.QueryRow(ctx, getTOTPQuery, pgx.NamedArgs{"user_id": userID}).Scan(&totp.Secret, &totp.Confirmed)
	if errors.Is(err, pgx.ErrNoRows) {
		return users.TOTP{}, false, nil
	}
	if err != nil {
		return users.TOTP{}, false, apperrors.InternalError("failed to get two-factor settings", err)
	}
	return totp, true, nil
}

func (t totpRepository) SavePending(ctx context.Context, userID int, secret string) (bool, error) {
	tag, err := t.r.db.Exec(ctx, savePendingTOTPQuery, pgx.NamedArgs{"user_id": userID, "secret": secret})
	if err != nil {
		// The error may carry the parameters, so it is not wrapped.
		return false, apperrors.InternalError("failed to save two-factor secret", nil)
	}
	return tag.RowsAffected() == 1, nil
}

func (t totpRepository) UseStep(ctx context.Context, userID int, step int64) (bool, error) {
	tag, err := t.r.db.Exec(ctx, useTOTPStepQuery, pgx.NamedArgs{"user_id": userID, "step": step})
	if err != nil {
		return false, apperrors.InternalError("failed to use two-factor code", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (t totpRepository) Delete(ctx context.Context, userID int) error {
	if _, err := t.r.db.Exec(ctx, deleteTOTPQuery, pgx.NamedArgs{"user_id": userID}); err != nil {
		return apperrors.InternalError("failed to turn off two-factor", err)
	}
	return nil
}
