package usersdb

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/yash492/statusy/internal/common/apperrors"
	"github.com/yash492/statusy/internal/domain/users"
)

type sessionDto struct {
	ID         string     `db:"id"`
	IP         string     `db:"ip"`
	OS         string     `db:"os"`
	Browser    string     `db:"browser"`
	Method     string     `db:"method"`
	CreatedAt  time.Time  `db:"created_at"`
	LastActive *time.Time `db:"last_active"`
}

// Sessions is the users.SessionRepository view of this repository.
func (r *PostgresUsersRepository) Sessions() users.SessionRepository {
	return sessionRepository{r}
}

type sessionRepository struct {
	r *PostgresUsersRepository
}

func (s sessionRepository) List(ctx context.Context, userID int) ([]users.Session, error) {
	rows, err := s.r.db.Query(ctx, getSessionsQuery, pgx.NamedArgs{
		"user_id": strconv.Itoa(userID),
		"ttl":     s.r.sessionTTL.Seconds(),
	})
	if err != nil {
		return nil, apperrors.InternalError("failed to query sessions", err)
	}

	dtos, err := pgx.CollectRows(rows, pgx.RowToStructByName[sessionDto])
	if err != nil {
		return nil, apperrors.InternalError("failed to collect sessions", err)
	}

	result := make([]users.Session, 0, len(dtos))
	for _, d := range dtos {
		result = append(result, users.Session(d))
	}
	return result, nil
}

func (s sessionRepository) Delete(ctx context.Context, userID int, hash string) error {
	tag, err := s.r.db.Exec(ctx, deleteSessionQuery, pgx.NamedArgs{"user_id": strconv.Itoa(userID), "hash": hash})
	if err != nil {
		return apperrors.InternalError("failed to delete session", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NotFoundError("session not found", nil)
	}
	return nil
}

func (s sessionRepository) DeleteAll(ctx context.Context, userID int) error {
	if _, err := s.r.db.Exec(ctx, deleteUserSessionsQuery, pgx.NamedArgs{"user_id": strconv.Itoa(userID), "keep_id": ""}); err != nil {
		return apperrors.InternalError("failed to delete sessions", err)
	}
	return nil
}
