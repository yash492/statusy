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
	// PostedAt is when the update was written, if that can differ from StatusTime. It is not stored.
	PostedAt time.Time
}

// Severity is how much an incident counts in status and uptime.
type Severity string

const (
	// SeverityUnknown counts in full, for providers without a clear scale.
	SeverityUnknown Severity = ""
	// SeverityMinor does not lower uptime.
	SeverityMinor Severity = "minor"
	// SeverityMajor counts for the component groups it affects.
	SeverityMajor Severity = "major"
)

type Incident struct {
	Severity          Severity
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
