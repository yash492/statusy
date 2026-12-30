package command

import (
	"context"

	"github.com/yash492/statusy/internal/domain/scheduledmaintenance"
)

type GetScheduledMaintenanceCmd struct {
	scheduledMaintenancesRepo scheduledmaintenance.Repository
}

func NewGetScheduledMaintenanceCmd(scheduledMaintenancesRepo scheduledmaintenance.Repository) GetScheduledMaintenanceCmd {
	return GetScheduledMaintenanceCmd{scheduledMaintenancesRepo: scheduledMaintenancesRepo}
}

func (c GetScheduledMaintenanceCmd) Execute(ctx context.Context, id uint) (scheduledmaintenance.Detail, error) {
	return c.scheduledMaintenancesRepo.GetByID(ctx, id)
}
