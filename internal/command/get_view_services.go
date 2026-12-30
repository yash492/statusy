package command

import (
	"context"
	"log/slog"
	"time"

	"github.com/yash492/statusy/internal/domain/views"
)

type GetViewServicesCmd struct {
	logger    *slog.Logger
	viewsRepo views.Repository
}

func NewGetViewServicesCmd(logger *slog.Logger, viewsRepo views.Repository) GetViewServicesCmd {
	return GetViewServicesCmd{
		logger:    logger,
		viewsRepo: viewsRepo,
	}
}

type GetViewServicesParams struct {
	PublicID   string
	Search     string
	PageNumber int
	PageSize   int
}

type GetViewServicesResult struct {
	Services   []views.ViewServiceStatus
	TotalCount int64
	UpCount    int64
	DownCount  int64
}

func (c GetViewServicesCmd) Execute(ctx context.Context, params GetViewServicesParams) (GetViewServicesResult, error) {
	view, err := c.viewsRepo.GetByPublicID(ctx, params.PublicID)
	if err != nil {
		return GetViewServicesResult{}, err
	}

	pageNumber := params.PageNumber
	if pageNumber <= 0 {
		pageNumber = 1
	}

	pageSize := params.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	offset := (pageNumber - 1) * pageSize

	services, totalCount, upCount, downCount, err := c.viewsRepo.GetViewServices(ctx, view.ID, params.Search, pageSize, offset)
	if err != nil {
		return GetViewServicesResult{}, err
	}

	now := time.Now()
	ids := make([]uint, len(services))
	for i, s := range services {
		ids[i] = s.ID
	}
	histories, err := c.viewsRepo.GetServiceHistories(ctx, view.ID, ids, views.HistoryStart(now))
	if err != nil {
		return GetViewServicesResult{}, err
	}
	uptime := make(map[uint]float64, len(histories))
	for _, h := range histories {
		uptime[h.Service.ID] = h.Uptime(now)
	}
	for i := range services {
		services[i].Uptime90d = uptime[services[i].ID]
	}

	return GetViewServicesResult{
		Services:   services,
		TotalCount: totalCount,
		UpCount:    upCount,
		DownCount:  downCount,
	}, nil
}
