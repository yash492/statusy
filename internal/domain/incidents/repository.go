package incidents

import (
	"context"
	"time"

	"github.com/yash492/statusy/internal/common/nullable"
)

type IncidentParams struct {
	// ComponentsUnmatched is set when the provider lists components and none of them is known.
	ComponentsUnmatched bool
	Severity            Severity
	Title               string
	Link                string
	ProviderImpact      nullable.Nullable[string]
	Impact              nullable.Nullable[string]
	ServiceID           uint
	ProviderID          string
	ProviderCreatedAt   time.Time
}

type IncidentResult struct {
	ID                uint
	Title             string
	Link              string
	ProviderImpact    nullable.Nullable[string]
	Impact            nullable.Nullable[string]
	ServiceID         uint
	ProviderID        string
	ProviderCreatedAt time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
	DeletedAt         nullable.Nullable[time.Time]
}

type IncidentByServiceParams struct {
	ServiceID         uint
	ComponentIDs      []int
	ComponentGroupIDs []int
	Limit             int
	Offset            int
}

type IncidentByServiceResult struct {
	ID                uint
	ServiceID         uint
	Title             string
	Status            string
	Link              string
	ProviderCreatedAt time.Time
	TotalCount        int64
	ResolvedAt        *time.Time
}

type IncidentUpdateParams struct {
	IncidentID     uint
	Description    string
	ProviderID     string
	ProviderStatus string
	Status         string
	StatusTime     time.Time
}

type IncidentUpdateResult struct {
	ID             uint
	IncidentID     uint
	Description    string
	ProviderID     string
	ProviderStatus string
	Status         string
	StatusTime     time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	DeletedAt      nullable.Nullable[time.Time]
}

type IncidentComponentParams struct {
	IncidentID  uint
	ComponentID uint
	RecoveredAt *time.Time // nil while the component is affected
}

type IncidentComponentResult struct {
	ID          uint
	IncidentID  uint
	ComponentID uint
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   nullable.Nullable[time.Time]
}

type Repository interface {
	SaveAll(ctx context.Context, params []IncidentParams) ([]IncidentResult, error)
	GetByService(ctx context.Context, params IncidentByServiceParams) ([]IncidentByServiceResult, error)
	UpdateResolutionStatus(ctx context.Context, serviceIDs []uint) error
	GetByID(ctx context.Context, id uint) (Detail, error)
	GetLatestByService(ctx context.Context, serviceID uint, limit int) ([]Detail, error)
	// GetOpenProviderIDs returns the provider IDs of the unresolved incidents of a service.
	GetOpenProviderIDs(ctx context.Context, serviceID uint) ([]string, error)
}

type UpdatesRepository interface {
	SaveAll(ctx context.Context, params []IncidentUpdateParams) ([]IncidentUpdateResult, error)
}

type ComponentsRepository interface {
	SaveAll(ctx context.Context, params []IncidentComponentParams) ([]IncidentComponentResult, error)
}
