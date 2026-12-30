package command

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/notifications"
	"github.com/yash492/statusy/internal/domain/views"
)

type EditViewNotification struct {
	ViewPublicID string
	ID           uint
	Name         string
	Type         notifications.NotificationType
	Config       json.RawMessage
}

type EditViewNotificationHandler struct {
	lg        *slog.Logger
	repo      notifications.NotificationsRepository
	viewsRepo views.Repository
}

func NewEditViewNotificationHandler(lg *slog.Logger, repo notifications.NotificationsRepository, viewsRepo views.Repository) EditViewNotificationHandler {
	return EditViewNotificationHandler{
		lg:        lg,
		repo:      repo,
		viewsRepo: viewsRepo,
	}
}

func (h EditViewNotificationHandler) Handle(ctx context.Context, cmd EditViewNotification) (notifications.ViewNotification, error) {
	view, err := h.viewsRepo.GetByPublicID(ctx, cmd.ViewPublicID)
	if err != nil {
		return notifications.ViewNotification{}, err
	}

	h.lg.Info("Editing view notification destination", slog.Uint64("id", uint64(cmd.ID)))
	vn := notifications.ViewNotification{
		ID:     cmd.ID,
		ViewID: view.ID,
		Name:   cmd.Name,
		Type:   cmd.Type,
		Config: cmd.Config,
	}
	if err := vn.Validate(); err != nil {
		return notifications.ViewNotification{}, apperrors.InvalidInputError(err.Error(), err)
	}
	return h.repo.Update(ctx, vn)
}
