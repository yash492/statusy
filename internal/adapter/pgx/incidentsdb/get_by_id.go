package incidentsdb

import (
	"context"
	_ "embed"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/components"
	"github.com/yash492/statusy/internal/domain/incidents"
	"github.com/yash492/statusy/internal/domain/services"
)

//go:embed queries/get_incident_by_id.sql
var getIncidentByIDQuery string

//go:embed queries/get_incident_updates.sql
var getIncidentUpdatesQuery string

//go:embed queries/get_incident_components.sql
var getIncidentComponentsQuery string

type incidentDetailDto struct {
	ID                uint       `db:"id"`
	Title             string     `db:"title"`
	Status            string     `db:"status"`
	Impact            *string    `db:"impact"`
	Link              string     `db:"link"`
	ProviderCreatedAt time.Time  `db:"provider_created_at"`
	ResolvedAt        *time.Time `db:"resolved_at"`
	ServiceID         uint       `db:"service_id"`
	ServiceName       string     `db:"service_name"`
	ServiceSlug       string     `db:"service_slug"`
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
	Recovered bool    `db:"recovered"`
}

func (c *PostgresIncidentRepository) GetByID(ctx context.Context, id uint) (incidents.Detail, error) {
	fail := func(err error) (incidents.Detail, error) {
		if errors.Is(err, pgx.ErrNoRows) {
			return incidents.Detail{}, apperrors.NotFoundError("incident not found", err)
		}
		c.lg.ErrorContext(ctx, "error getting incident", slog.Any("id", id), slog.Any("err", err))
		return incidents.Detail{}, apperrors.InternalError("failed to get incident", err)
	}
	args := pgx.NamedArgs{"id": int64(id)} // a negative id wraps back and matches nothing

	rows, err := c.readDB.Query(ctx, getIncidentByIDQuery, args)
	if err != nil {
		return fail(err)
	}
	head, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[incidentDetailDto])
	if err != nil {
		return fail(err)
	}

	rows, err = c.readDB.Query(ctx, getIncidentUpdatesQuery, args)
	if err != nil {
		return fail(err)
	}
	updates, err := pgx.CollectRows(rows, pgx.RowToStructByName[timelineUpdateDto])
	if err != nil {
		return fail(err)
	}

	rows, err = c.readDB.Query(ctx, getIncidentComponentsQuery, args)
	if err != nil {
		return fail(err)
	}
	affected, err := pgx.CollectRows(rows, pgx.RowToStructByName[affectedComponentDto])
	if err != nil {
		return fail(err)
	}

	detail := incidents.Detail{
		ID:                head.ID,
		Title:             head.Title,
		Status:            head.Status,
		Impact:            head.Impact,
		Link:              head.Link,
		ProviderCreatedAt: head.ProviderCreatedAt,
		ResolvedAt:        head.ResolvedAt,
		Service:           services.Ref{ID: head.ServiceID, Name: head.ServiceName, Slug: head.ServiceSlug},
		Updates:           make([]incidents.TimelineUpdate, 0, len(updates)),
		Components:        make([]components.Affected, 0, len(affected)),
	}
	for _, u := range updates {
		detail.Updates = append(detail.Updates, incidents.TimelineUpdate(u))
	}
	for _, c := range affected {
		detail.Components = append(detail.Components, components.Affected(c))
	}
	return detail, nil
}
