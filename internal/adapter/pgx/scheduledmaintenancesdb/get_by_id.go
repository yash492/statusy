package scheduledmaintenancesdb

import (
	"context"
	_ "embed"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/components"
	"github.com/yash492/statusy/internal/domain/scheduledmaintenance"
	"github.com/yash492/statusy/internal/domain/services"
)

//go:embed queries/get_scheduled_maintenance_by_id.sql
var getScheduledMaintenanceByIDQuery string

//go:embed queries/get_scheduled_maintenance_updates.sql
var getScheduledMaintenanceUpdatesQuery string

//go:embed queries/get_scheduled_maintenance_components.sql
var getScheduledMaintenanceComponentsQuery string

type scheduledMaintenanceDetailDto struct {
	ID                uint      `db:"id"`
	Title             string    `db:"title"`
	Status            string    `db:"status"`
	Impact            *string   `db:"impact"`
	Link              string    `db:"link"`
	ProviderCreatedAt time.Time `db:"provider_created_at"`
	StartsAt          time.Time `db:"starts_at"`
	EndsAt            time.Time `db:"ends_at"`
	ServiceID         uint      `db:"service_id"`
	ServiceName       string    `db:"service_name"`
	ServiceSlug       string    `db:"service_slug"`
}

type timelineUpdateDto struct {
	Status         string    `db:"status"`
	ProviderStatus string    `db:"provider_status"`
	Description    string    `db:"description"`
	StatusTime     time.Time `db:"status_time"`
}

type affectedComponentDto struct {
	ID        uint    `db:"id"`
	Name      string  `db:"name"`
	GroupName *string `db:"group_name"`
}

func (c *PostgresScheduledMaintenanceRepository) GetByID(ctx context.Context, id uint) (scheduledmaintenance.Detail, error) {
	fail := func(err error) (scheduledmaintenance.Detail, error) {
		if errors.Is(err, pgx.ErrNoRows) {
			return scheduledmaintenance.Detail{}, apperrors.NotFoundError("scheduled maintenance not found", err)
		}
		c.lg.ErrorContext(ctx, "error getting scheduled maintenance", slog.Any("id", id), slog.Any("err", err))
		return scheduledmaintenance.Detail{}, apperrors.InternalError("failed to get scheduled maintenance", err)
	}
	args := pgx.NamedArgs{"id": int64(id)} // a negative id wraps back and matches nothing

	rows, err := c.readDB.Query(ctx, getScheduledMaintenanceByIDQuery, args)
	if err != nil {
		return fail(err)
	}
	head, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[scheduledMaintenanceDetailDto])
	if err != nil {
		return fail(err)
	}

	rows, err = c.readDB.Query(ctx, getScheduledMaintenanceUpdatesQuery, args)
	if err != nil {
		return fail(err)
	}
	updates, err := pgx.CollectRows(rows, pgx.RowToStructByName[timelineUpdateDto])
	if err != nil {
		return fail(err)
	}

	rows, err = c.readDB.Query(ctx, getScheduledMaintenanceComponentsQuery, args)
	if err != nil {
		return fail(err)
	}
	affected, err := pgx.CollectRows(rows, pgx.RowToStructByName[affectedComponentDto])
	if err != nil {
		return fail(err)
	}

	detail := scheduledmaintenance.Detail{
		ID:                head.ID,
		Title:             head.Title,
		Status:            head.Status,
		Impact:            head.Impact,
		Link:              head.Link,
		ProviderCreatedAt: head.ProviderCreatedAt,
		StartsAt:          head.StartsAt,
		EndsAt:            head.EndsAt,
		Service:           services.Ref{ID: head.ServiceID, Name: head.ServiceName, Slug: head.ServiceSlug},
		Updates:           make([]scheduledmaintenance.TimelineUpdate, 0, len(updates)),
		Components:        make([]components.Affected, 0, len(affected)),
	}
	for _, u := range updates {
		detail.Updates = append(detail.Updates, scheduledmaintenance.TimelineUpdate(u))
	}
	for _, c := range affected {
		detail.Components = append(detail.Components, components.Affected{ID: c.ID, Name: c.Name, GroupName: c.GroupName})
	}
	return detail, nil
}
