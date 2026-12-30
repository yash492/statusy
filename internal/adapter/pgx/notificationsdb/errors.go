package notificationsdb

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/yash492/statusy/internal/common/apperrors"
)

func saveError(err error) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
		return apperrors.ConflictError("this view already has a notification with that name", err)
	}
	return apperrors.InternalError("failed to save the notification", err)
}
