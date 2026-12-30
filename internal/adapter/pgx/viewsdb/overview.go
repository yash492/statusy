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

//go:embed queries/get_view_service_histories.sql
var getViewServiceHistoriesQuery string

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

type serviceHistoryDto struct {
	ServiceID       uint       `db:"service_id"`
	ServiceName     string     `db:"service_name"`
	ServiceSlug     string     `db:"service_slug"`
	CreatedAt       time.Time  `db:"created_at"`
	FirstIncidentAt *time.Time `db:"first_incident_at"`
	StartedAt       *time.Time `db:"started_at"`
	ResolvedAt      *time.Time `db:"resolved_at"`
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

func (r *PostgresViewsRepository) GetServiceHistories(ctx context.Context, viewID uint, serviceIDs []uint, since time.Time) ([]views.ServiceHistory, error) {
	ids := make([]int, len(serviceIDs))
	for i, id := range serviceIDs {
		ids[i] = int(id)
	}
	dtos, err := queryRows[serviceHistoryDto](ctx, r, "service histories", getViewServiceHistoriesQuery, pgx.NamedArgs{
		"view_id":     viewID,
		"service_ids": ids,
		"since":       since,
	})
	if err != nil {
		return nil, err
	}

	// One row per incident, or a single row without one.
	var result []views.ServiceHistory
	index := make(map[uint]int, len(serviceIDs))
	for _, d := range dtos {
		at, seen := index[d.ServiceID]
		if !seen {
			at = len(result)
			index[d.ServiceID] = at
			result = append(result, views.ServiceHistory{
				Service:         views.ServiceRef{ID: d.ServiceID, Name: d.ServiceName, Slug: d.ServiceSlug},
				CreatedAt:       d.CreatedAt,
				FirstIncidentAt: d.FirstIncidentAt,
			})
		}
		if d.StartedAt != nil {
			result[at].Incidents = append(result[at].Incidents, views.Interval{Start: *d.StartedAt, End: d.ResolvedAt})
		}
	}
	return result, nil
}
