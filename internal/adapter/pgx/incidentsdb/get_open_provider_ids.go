package incidentsdb

import (
	"context"
	_ "embed"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/yash492/statusy/internal/common/apperrors"
)

//go:embed queries/get_open_provider_ids.sql
var getOpenProviderIDsQuery string

func (c *PostgresIncidentRepository) GetOpenProviderIDs(ctx context.Context, serviceID uint) ([]string, error) {
	// CollectRows reports the error of Query too.
	rows, _ := c.readDB.Query(ctx, getOpenProviderIDsQuery, pgx.NamedArgs{"service_id": serviceID})
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		c.lg.ErrorContext(ctx, "error querying open incidents", slog.Any("service_id", serviceID), slog.Any("err", err))
		return nil, apperrors.InternalError("failed to query open incidents", err)
	}
	return ids, nil
}
