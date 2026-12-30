package applications

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yash492/statusy/internal/adapter/oidc"
	"github.com/yash492/statusy/internal/adapter/pgx/rolesdb"
	"github.com/yash492/statusy/internal/adapter/pgx/settingsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/usersdb"
	"github.com/yash492/statusy/internal/command"
)

const usage = "usage: statusy [enable-password-login | reset-sign-in <email>]"

// RunCommand runs a recovery command against the database.
func RunCommand(ctx context.Context, lg *slog.Logger, readDB, writeDB *pgxpool.Pool, args []string) error {
	usersRepo := usersdb.NewPostgresUsersRepository(writeDB, 0)
	rolesRepo := rolesdb.NewPostgresRolesRepository(readDB, writeDB)
	settingsRepo := settingsdb.NewPostgresSettingsRepository(writeDB)

	switch {
	case len(args) == 1 && args[0] == "enable-password-login":
		sso := command.NewSSOCmd(lg, usersRepo, rolesRepo, settingsRepo, oidc.New())
		if err := sso.EnablePasswordLogin(ctx); err != nil {
			return err
		}
		lg.Info("password sign-in is on")
	case len(args) == 2 && args[0] == "reset-sign-in":
		cmd := command.NewUsersCmd(lg, usersRepo, rolesRepo, usersRepo.Sessions(), settingsRepo)
		if err := cmd.ResetSignInByEmail(ctx, args[1]); err != nil {
			return err
		}
		lg.Info("two-factor and passkeys removed, sessions ended")
	default:
		return errors.New(usage)
	}
	return nil
}
