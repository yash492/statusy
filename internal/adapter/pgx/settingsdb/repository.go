// Package settingsdb stores settings changed in the app.
package settingsdb

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/signin"
)

const oidcKey = "security.oidc"

var (
	//go:embed queries/get_setting.sql
	getSettingQuery string
	//go:embed queries/save_setting.sql
	saveSettingQuery string
)

var _ signin.Repository = &PostgresSettingsRepository{}

// PostgresSettingsRepository reads from the primary: these rows decide who may
// sign in.
type PostgresSettingsRepository struct {
	db *pgxpool.Pool
}

func NewPostgresSettingsRepository(writeDB *pgxpool.Pool) *PostgresSettingsRepository {
	return &PostgresSettingsRepository{db: writeDB}
}

// OIDC returns the defaults until something is saved.
func (r *PostgresSettingsRepository) OIDC(ctx context.Context) (signin.OIDC, error) {
	settings := signin.OIDC{AutoCreateUsers: true}
	var value []byte
	err := r.db.QueryRow(ctx, getSettingQuery, pgx.NamedArgs{"key": oidcKey}).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return settings, nil
	}
	if err == nil {
		err = json.Unmarshal(value, &settings)
	}
	if err != nil {
		return signin.OIDC{}, apperrors.InternalError("failed to get SSO settings", err)
	}
	return settings, nil
}

func (r *PostgresSettingsRepository) SaveOIDC(ctx context.Context, settings signin.OIDC) error {
	value, err := json.Marshal(settings)
	if err == nil {
		_, err = r.db.Exec(ctx, saveSettingQuery, pgx.NamedArgs{"key": oidcKey, "value": value})
	}
	if err != nil {
		// Not wrapped: the parameters hold the client secret.
		return apperrors.InternalError("failed to save SSO settings", nil)
	}
	return nil
}
