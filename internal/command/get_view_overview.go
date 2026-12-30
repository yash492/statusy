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
	Counts               views.StatusCounts
	ActiveIncidents      []views.ActiveIncident
	UpcomingMaintenances []views.UpcomingMaintenance
}

func (c GetViewOverviewCmd) Execute(ctx context.Context, publicID string) (GetViewOverviewResult, error) {
	var result GetViewOverviewResult
	view, err := c.viewsRepo.GetByPublicID(ctx, publicID)
	if err != nil {
		return result, err
	}

	now := time.Now()
	histories, err := c.viewsRepo.GetOpenHistories(ctx, view.ID, "", now)
	if err != nil {
		return result, err
	}
	result.Counts = views.CountStatuses(histories)

	result.ActiveIncidents, err = c.viewsRepo.GetActiveIncidents(ctx, view.ID, overviewLimit)
	if err != nil {
		return result, err
	}

	statuses := make(map[uint]string, len(histories))
	for _, h := range histories {
		statuses[h.Service.ID] = h.Status()
	}
	for i := range result.ActiveIncidents {
		result.ActiveIncidents[i].ServiceStatus = statuses[result.ActiveIncidents[i].Service.ID]
	}

	result.UpcomingMaintenances, err = c.viewsRepo.GetUpcomingMaintenances(ctx, view.ID, now, now.Add(maintenanceLookahead), overviewLimit)
	return result, err
}
