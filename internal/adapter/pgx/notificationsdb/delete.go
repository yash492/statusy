package notificationsdb

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/yash492/statusy/internal/common/apperrors"
)

//go:embed queries/delete_view_notification.sql
var deleteViewNotificationQuery string

// Delete view notification destination soft/hard delete
func (r *PostgresNotificationsRepository) Delete(ctx context.Context, viewID, id uint) error {
	tag, err := r.writeDB.Exec(ctx, deleteViewNotificationQuery, id, viewID)
	if err != nil {
		return fmt.Errorf("failed to soft delete view notification: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NotFoundError("notification not found", nil)
	}
	return nil
}
