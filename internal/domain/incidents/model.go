package incidents

import (
	"time"

	"github.com/yash492/statusy/internal/common/nullable"
	"github.com/yash492/statusy/internal/domain/components"
)

type IncidentUpdate struct {
	Description    string
	ProviderID     string
	Status         string
	ProviderStatus string
	StatusTime     time.Time
}

type Incident struct {
	Name              string
	Link              string
	ServiceID         uint
	ProviderImpact    nullable.Nullable[string]
	Impact            nullable.Nullable[string]
	ProviderID        string
	ProviderCreatedAt time.Time
	Updates           []IncidentUpdate
	Components        []components.Component
	// RecoveredAt holds, by provider ID, the components that recovered before or with the incident.
	RecoveredAt map[string]time.Time
}
