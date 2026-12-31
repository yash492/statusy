package statuspage

import (
	"github.com/yash492/statusy/internal/domain/components"
	"github.com/yash492/statusy/internal/domain/incidents"
	"github.com/yash492/statusy/internal/domain/scheduledmaintenance"
	"github.com/yash492/statusy/internal/domain/services"
)

type StatusPageProvider interface {
	ScrapIncidents() ([]incidents.Incident, error)
	ScrapScheduledMaintenance() ([]scheduledmaintenance.ScheduledMaintenance, error)
	ScrapComponents() (components.AggregateComponents, error)
	Slug() services.ServiceSlug
	ID() uint
	Name() string
	NewWithServiceID(id uint) StatusPageProvider
	GetStatuspageUrl() string
}

// IncidentFetcher is a provider that can also fetch one incident by its ID.
type IncidentFetcher interface {
	ScrapIncident(providerID string) (incidents.Incident, error)
}
