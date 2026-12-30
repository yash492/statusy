package command

import (
	"context"

	"github.com/yash492/statusy/internal/domain/incidents"
)

type GetIncidentCmd struct {
	incidentsRepo incidents.Repository
}

func NewGetIncidentCmd(incidentsRepo incidents.Repository) GetIncidentCmd {
	return GetIncidentCmd{incidentsRepo: incidentsRepo}
}

func (c GetIncidentCmd) Execute(ctx context.Context, id uint) (incidents.Detail, error) {
	return c.incidentsRepo.GetByID(ctx, id)
}
