package viewsdb

import (
	"context"
	_ "embed"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/views"
)

//go:embed queries/get_view_active_incidents.sql
var getViewActiveIncidentsQuery string

//go:embed queries/get_view_upcoming_maintenances.sql
var getViewUpcomingMaintenancesQuery string

type activeIncidentDto struct {
	ID          uint      `db:"id"`
	Title       string    `db:"title"`
	Status      string    `db:"status"`
	StartedAt   time.Time `db:"started_at"`
	ServiceID   uint      `db:"service_id"`
	ServiceName string    `db:"service_name"`
	ServiceSlug string    `db:"service_slug"`
}

type upcomingMaintenanceDto struct {
	ID          uint      `db:"id"`
	Title       string    `db:"title"`
	Status      string    `db:"status"`
	StartsAt    time.Time `db:"starts_at"`
	EndsAt      time.Time `db:"ends_at"`
	ServiceID   uint      `db:"service_id"`
	ServiceName string    `db:"service_name"`
	ServiceSlug string    `db:"service_slug"`
}

func queryRows[T any](ctx context.Context, r *PostgresViewsRepository, what, query string, args pgx.NamedArgs) ([]T, error) {
	rows, err := r.readDB.Query(ctx, query, args)
	if err == nil {
		var dtos []T
		if dtos, err = pgx.CollectRows(rows, pgx.RowToStructByName[T]); err == nil {
			return dtos, nil
		}
	}
	r.lg.ErrorContext(ctx, "error querying "+what, slog.Any("err", err))
	return nil, apperrors.InternalError("failed to query "+what, err)
}

func (r *PostgresViewsRepository) GetActiveIncidents(ctx context.Context, viewID uint, limit int) ([]views.ActiveIncident, error) {
	dtos, err := queryRows[activeIncidentDto](ctx, r, "active incidents", getViewActiveIncidentsQuery, pgx.NamedArgs{
		"view_id": viewID,
		"limit":   limit,
	})
	if err != nil {
		return nil, err
	}

	result := make([]views.ActiveIncident, 0, len(dtos))
	for _, d := range dtos {
		result = append(result, views.ActiveIncident{
			ID:        d.ID,
			Title:     d.Title,
			Status:    d.Status,
			StartedAt: d.StartedAt,
			Service:   views.ServiceRef{ID: d.ServiceID, Name: d.ServiceName, Slug: d.ServiceSlug},
		})
	}
	return result, nil
}

func (r *PostgresViewsRepository) GetUpcomingMaintenances(ctx context.Context, viewID uint, from, until time.Time, limit int) ([]views.UpcomingMaintenance, error) {
	dtos, err := queryRows[upcomingMaintenanceDto](ctx, r, "upcoming maintenances", getViewUpcomingMaintenancesQuery, pgx.NamedArgs{
		"view_id": viewID,
		"from":    from,
		"until":   until,
		"limit":   limit,
	})
	if err != nil {
		return nil, err
	}

	result := make([]views.UpcomingMaintenance, 0, len(dtos))
	for _, d := range dtos {
		result = append(result, views.UpcomingMaintenance{
			ID:       d.ID,
			Title:    d.Title,
			Status:   d.Status,
			StartsAt: d.StartsAt,
			EndsAt:   d.EndsAt,
			Service:  views.ServiceRef{ID: d.ServiceID, Name: d.ServiceName, Slug: d.ServiceSlug},
		})
	}
	return result, nil
}
