package views

import (
	"context"
	"time"

	"github.com/yash492/statusy/internal/domain/services"
)

type Repository interface {
	GetDefault(ctx context.Context) (View, error)
	GetAll(ctx context.Context, search string) ([]View, int64, error)
	GetByPublicID(ctx context.Context, publicID string) (View, error)
	Save(ctx context.Context, view View) (View, error)
	GetViewServices(ctx context.Context, viewID uint, search string, limit int, offset int) ([]ViewServiceStatus, error)
	GetActiveIncidents(ctx context.Context, viewID uint, limit int) ([]ActiveIncident, error)
	// GetUpcomingMaintenances returns those not completed that end after from or are still under way, and start before until.
	GetUpcomingMaintenances(ctx context.Context, viewID uint, from, until time.Time, limit int) ([]UpcomingMaintenance, error)
	// GetServiceHistories returns one entry per requested service that is in the view.
	GetServiceHistories(ctx context.Context, viewID uint, serviceIDs []uint, since time.Time) ([]ServiceHistory, error)
	// GetOpenHistories returns one entry per service of the view, with its open incidents only.
	GetOpenHistories(ctx context.Context, viewID uint, search string, now time.Time) ([]ServiceHistory, error)
	GetUnconfiguredServices(ctx context.Context, viewID uint, search string) ([]services.ServiceResult, error)
	GetViewService(ctx context.Context, viewID uint, serviceID uint) (ViewService, error)
	AddViewService(ctx context.Context, vs ViewService, componentIDs []int, componentGroupIDs []int) (ViewService, error)
	UpdateViewService(ctx context.Context, vs ViewService, componentIDs []int, componentGroupIDs []int) (ViewService, error)
	DeleteViewService(ctx context.Context, viewID uint, serviceID uint) error

	UpdateView(ctx context.Context, view View) (View, error)
	DeleteView(ctx context.Context, viewID uint) error
	CountViews(ctx context.Context) (int, error)
}
