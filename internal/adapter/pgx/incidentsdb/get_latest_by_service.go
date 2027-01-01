package incidentsdb

import (
	"context"
	_ "embed"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/components"
	"github.com/yash492/statusy/internal/domain/incidents"
)

//go:embed queries/get_latest_incidents_by_service.sql
var getLatestIncidentQuery string

type latestIncidentDto struct {
	ID                uint      `db:"id"`
	Title             string    `db:"title"`
	Link              string    `db:"link"`
	ProviderCreatedAt time.Time `db:"provider_created_at"`
	Updates           []struct {
		Status      string    `json:"status"`
		Description string    `json:"description"`
		StatusTime  time.Time `json:"status_time"`
	} `db:"updates"`
	Components []string `db:"components"`
}

// GetLatestByService returns those updated last, newest first.
func (c *PostgresIncidentRepository) GetLatestByService(ctx context.Context, serviceID uint, limit int) ([]incidents.Detail, error) {
	fail := func(err error) ([]incidents.Detail, error) {
		c.lg.ErrorContext(ctx, "error getting latest incidents", slog.Any("service_id", serviceID), slog.Any("err", err))
		return nil, apperrors.InternalError("failed to get latest incidents", err)
	}

	rows, err := c.readDB.Query(ctx, getLatestIncidentQuery, pgx.NamedArgs{"service_id": serviceID, "limit": limit})
	if err != nil {
		return fail(err)
	}
	dtos, err := pgx.CollectRows(rows, pgx.RowToStructByName[latestIncidentDto])
	if err != nil {
		return fail(err)
	}

	results := make([]incidents.Detail, 0, len(dtos))
	for _, d := range dtos {
		detail := incidents.Detail{
			ID:                d.ID,
			Title:             d.Title,
			Status:            d.Updates[0].Status,
			Link:              d.Link,
			ProviderCreatedAt: d.ProviderCreatedAt,
		}
		for _, u := range d.Updates {
			detail.Updates = append(detail.Updates, incidents.TimelineUpdate{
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
