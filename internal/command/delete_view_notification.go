package command

import (
	"context"
	"log/slog"

	"github.com/yash492/statusy/internal/domain/notifications"
	"github.com/yash492/statusy/internal/domain/views"
)

type DeleteViewNotification struct {
	ViewPublicID string
	ID           uint
}

type DeleteViewNotificationHandler struct {
	lg        *slog.Logger
	repo      notifications.NotificationsRepository
	viewsRepo views.Repository
}

func NewDeleteViewNotificationHandler(lg *slog.Logger, repo notifications.NotificationsRepository, viewsRepo views.Repository) DeleteViewNotificationHandler {
	return DeleteViewNotificationHandler{
		lg:        lg,
		repo:      repo,
		viewsRepo: viewsRepo,
	}
}

func (h DeleteViewNotificationHandler) Handle(ctx context.Context, cmd DeleteViewNotification) error {
	view, err := h.viewsRepo.GetByPublicID(ctx, cmd.ViewPublicID)
	if err != nil {
		return err
	}

	h.lg.Info("Deleting view notification destination", slog.Uint64("id", uint64(cmd.ID)))
	return h.repo.Delete(ctx, view.ID, cmd.ID)
}
