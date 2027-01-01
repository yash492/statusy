package command

import (
	"context"
	"time"

	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/views"
)

type GetViewServiceStatusCmd struct {
	viewsRepo views.Repository
}

func NewGetViewServiceStatusCmd(viewsRepo views.Repository) GetViewServiceStatusCmd {
	return GetViewServiceStatusCmd{viewsRepo: viewsRepo}
}

type GetViewServiceStatusResult struct {
	Service    views.ServiceRef
	Status     string
	Uptime     float64
	UptimeDays int
	Days       []views.Day
}

func (c GetViewServiceStatusCmd) Execute(ctx context.Context, publicID string, serviceID uint) (GetViewServiceStatusResult, error) {
	view, err := c.viewsRepo.GetByPublicID(ctx, publicID)
	if err != nil {
		return GetViewServiceStatusResult{}, err
	}

	now := time.Now()
	histories, err := c.viewsRepo.GetServiceHistories(ctx, view.ID, []uint{serviceID}, views.HistoryStart(now))
	if err != nil {
		return GetViewServiceStatusResult{}, err
	}
	if len(histories) == 0 {
		return GetViewServiceStatusResult{}, apperrors.NotFoundError("service not found in this view", nil)
	}

	history := histories[0]
	return GetViewServiceStatusResult{
		Service:    history.Service,
		Status:     history.Status(),
		Uptime:     history.Uptime(now),
		UptimeDays: history.UptimeDays(now),
		Days:       history.Days(now),
	}, nil
}
