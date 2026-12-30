package views

import (
	"context"
	"time"

	"github.com/yash492/statusy/internal/domain/services"
)

type Repository interface {
	GetDefault(ctx context.Context) (View, error)
	GetAll(ctx context.Context, search string, limit int) ([]View, int64, error)
	GetByPublicID(ctx context.Context, publicID string) (View, error)
	Save(ctx context.Context, view View) (View, error)
	GetServicesByViewID(ctx context.Context, viewID uint) ([]ViewServiceStatus, error)
	GetViewServices(ctx context.Context, viewID uint, search string, limit int, offset int) ([]ViewServiceStatus, int64, int64, int64, error)
	CountViewServices(ctx context.Context, viewID uint, search string) (total int64, up int64, down int64, err error)
	GetActiveIncidents(ctx context.Context, viewID uint, limit int) ([]ActiveIncident, error)
	// GetUpcomingMaintenances returns those ending after from and starting before until.
	GetUpcomingMaintenances(ctx context.Context, viewID uint, from, until time.Time, limit int) ([]UpcomingMaintenance, error)
	// GetServiceHistories returns one entry per requested service that is in the view.
	GetServiceHistories(ctx context.Context, viewID uint, serviceIDs []uint, since time.Time) ([]ServiceHistory, error)
	GetUnconfiguredServices(ctx context.Context, viewID uint, search string) ([]services.ServiceResult, error)
	GetViewService(ctx context.Context, viewID uint, serviceID uint) (ViewService, error)
	AddViewService(ctx context.Context, vs ViewService, componentIDs []int, componentGroupIDs []int) (ViewService, error)
	UpdateViewService(ctx context.Context, vs ViewService, componentIDs []int, componentGroupIDs []int) (ViewService, error)
	DeleteViewService(ctx context.Context, viewID uint, serviceID uint) error

	UpdateView(ctx context.Context, view View) (View, error)
	DeleteView(ctx context.Context, viewID uint) error
	CountViews(ctx context.Context) (int, error)
}
