package usersdb

import (
	"context"
	_ "embed"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
	//go:embed queries/get_passkeys.sql
	getPasskeysQuery string
	//go:embed queries/insert_passkey.sql
	insertPasskeyQuery string
	//go:embed queries/use_passkey.sql
	usePasskeyQuery string
	//go:embed queries/delete_passkey.sql
	deletePasskeyQuery string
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

// Passkeys is the users.PasskeyRepository view of this repository.
func (r *PostgresUsersRepository) Passkeys() users.PasskeyRepository {
	return passkeyRepository{r}
}

type passkeyRepository struct{ r *PostgresUsersRepository }

type passkeyDto struct {
	ID           int        `db:"id"`
	UserID       int        `db:"user_id"`
	Name         string     `db:"name"`
	CredentialID []byte     `db:"credential_id"`
	Credential   []byte     `db:"credential"`
	CreatedAt    time.Time  `db:"created_at"`
	LastUsedAt   *time.Time `db:"last_used_at"`
}

func (p passkeyRepository) List(ctx context.Context, userID int) ([]users.Passkey, error) {
	rows, err := p.r.db.Query(ctx, getPasskeysQuery, pgx.NamedArgs{"user_id": userID})
	if err != nil {
		return nil, apperrors.InternalError("failed to query passkeys", err)
	}
	dtos, err := pgx.CollectRows(rows, pgx.RowToStructByName[passkeyDto])
	if err != nil {
		return nil, apperrors.InternalError("failed to collect passkeys", err)
	}
	result := make([]users.Passkey, 0, len(dtos))
	for _, d := range dtos {
		result = append(result, users.Passkey{
			ID:         d.ID,
			UserID:     d.UserID,
			Name:       d.Name,
			Credential: users.Credential{ID: d.CredentialID, Data: d.Credential},
			CreatedAt:  d.CreatedAt,
			LastUsedAt: d.LastUsedAt,
		})
	}
	return result, nil
}

func (p passkeyRepository) Create(ctx context.Context, passkey users.Passkey) (users.Passkey, error) {
	err := p.r.db.QueryRow(ctx, insertPasskeyQuery, pgx.NamedArgs{
		"user_id":       passkey.UserID,
		"name":          passkey.Name,
		"credential_id": passkey.Credential.ID,
		"credential":    passkey.Credential.Data,
	}).Scan(&passkey.ID, &passkey.CreatedAt)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
		return users.Passkey{}, apperrors.ConflictError("this passkey is already registered", err)
	}
	if err != nil {
		return users.Passkey{}, apperrors.InternalError("failed to save passkey", err)
	}
	return passkey, nil
}

func (p passkeyRepository) Used(ctx context.Context, c users.Credential) error {
	if _, err := p.r.db.Exec(ctx, usePasskeyQuery, pgx.NamedArgs{"credential_id": c.ID, "credential": c.Data}); err != nil {
		return apperrors.InternalError("failed to update passkey", err)
	}
	return nil
}

func (p passkeyRepository) Delete(ctx context.Context, userID, id int) error {
	tag, err := p.r.db.Exec(ctx, deletePasskeyQuery, pgx.NamedArgs{"user_id": userID, "id": id})
	if err != nil {
		return apperrors.InternalError("failed to delete passkey", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NotFoundError("passkey not found", nil)
	}
	return nil
}
