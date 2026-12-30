package command

import (
	"context"
	"time"

	"github.com/yash492/statusy/internal/domain/views"
)

const (
	overviewLimit        = 100
	maintenanceLookahead = 14 * 24 * time.Hour
)

type GetViewOverviewCmd struct {
	viewsRepo views.Repository
}

func NewGetViewOverviewCmd(viewsRepo views.Repository) GetViewOverviewCmd {
	return GetViewOverviewCmd{viewsRepo: viewsRepo}
}

type GetViewOverviewResult struct {
	TotalCount           int64
	UpCount              int64
	DownCount            int64
	ActiveIncidents      []views.ActiveIncident
	UpcomingMaintenances []views.UpcomingMaintenance
}

func (c GetViewOverviewCmd) Execute(ctx context.Context, publicID string) (GetViewOverviewResult, error) {
	var result GetViewOverviewResult
	view, err := c.viewsRepo.GetByPublicID(ctx, publicID)
	if err != nil {
		return result, err
	}

	result.TotalCount, result.UpCount, result.DownCount, err = c.viewsRepo.CountViewServices(ctx, view.ID, "")
	if err != nil {
		return result, err
	}

	result.ActiveIncidents, err = c.viewsRepo.GetActiveIncidents(ctx, view.ID, overviewLimit)
	if err != nil {
		return result, err
	}

	now := time.Now()
	result.UpcomingMaintenances, err = c.viewsRepo.GetUpcomingMaintenances(ctx, view.ID, now, now.Add(maintenanceLookahead), overviewLimit)
	return result, err
}
