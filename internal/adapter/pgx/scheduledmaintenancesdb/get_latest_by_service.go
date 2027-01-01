package scheduledmaintenancesdb

import (
	"context"
	_ "embed"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/components"
	"github.com/yash492/statusy/internal/domain/scheduledmaintenance"
)

//go:embed queries/get_latest_scheduled_maintenances_by_service.sql
var getLatestMaintenanceQuery string

type latestMaintenanceDto struct {
	ID                uint      `db:"id"`
	Title             string    `db:"title"`
	Link              string    `db:"link"`
	ProviderCreatedAt time.Time `db:"provider_created_at"`
	StartsAt          time.Time `db:"starts_at"`
	EndsAt            time.Time `db:"ends_at"`
	Updates           []struct {
		Status      string    `json:"status"`
		Description string    `json:"description"`
		StatusTime  time.Time `json:"status_time"`
	} `db:"updates"`
	Components []string `db:"components"`
}

// GetLatestByService returns those updated last, newest first.
func (c *PostgresScheduledMaintenanceRepository) GetLatestByService(ctx context.Context, serviceID uint, limit int) ([]scheduledmaintenance.Detail, error) {
	fail := func(err error) ([]scheduledmaintenance.Detail, error) {
		c.lg.ErrorContext(ctx, "error getting latest scheduled maintenances", slog.Any("service_id", serviceID), slog.Any("err", err))
		return nil, apperrors.InternalError("failed to get latest scheduled maintenances", err)
	}

	rows, err := c.readDB.Query(ctx, getLatestMaintenanceQuery, pgx.NamedArgs{"service_id": serviceID, "limit": limit})
	if err != nil {
		return fail(err)
	}
	dtos, err := pgx.CollectRows(rows, pgx.RowToStructByName[latestMaintenanceDto])
	if err != nil {
		return fail(err)
	}

	results := make([]scheduledmaintenance.Detail, 0, len(dtos))
	for _, d := range dtos {
		detail := scheduledmaintenance.Detail{
			ID:                d.ID,
			Title:             d.Title,
			Status:            d.Updates[0].Status,
			Link:              d.Link,
			ProviderCreatedAt: d.ProviderCreatedAt,
			StartsAt:          d.StartsAt,
			EndsAt:            d.EndsAt,
		}
		for _, u := range d.Updates {
			detail.Updates = append(detail.Updates, scheduledmaintenance.TimelineUpdate{
				Status:      u.Status,
				Description: u.Description,
				StatusTime:  u.StatusTime,
			})
		}
		for _, name := range d.Components {
			detail.Components = append(detail.Components, components.Affected{Name: name})
		}
		results = append(results, detail)
	}
	return results, nil
}
