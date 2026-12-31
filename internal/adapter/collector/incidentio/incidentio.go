package incidentio

import (
	"time"

	"github.com/yash492/statusy/internal/common/nullable"
	"github.com/yash492/statusy/internal/common/statusnormalizer"
	"github.com/yash492/statusy/internal/domain/components"
	"github.com/yash492/statusy/internal/domain/incidents"
	"github.com/yash492/statusy/internal/domain/scheduledmaintenance"
)

// StatusReq represents the statuspage summary JSON response.
// The Summary API is accessed via a GET request using the Resty client.
// The response JSON contains components and component structure items, which are parsed by the helper.
type StatusReq struct {
	Summary Summary `json:"summary"`
}

type Summary struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	PublicURL  string      `json:"public_url"`
	Components []Component `json:"components"`
	Structure  Structure   `json:"structure"`
}

type Component struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	StatusPageID string `json:"status_page_id"`
}

type Structure struct {
	ID           string          `json:"id"`
	StatusPageID string          `json:"status_page_id"`
	Items        []StructureItem `json:"items"`
}

type StructureItem struct {
	Group     *Group          `json:"group,omitempty"`
	Component *GroupComponent `json:"component,omitempty"`
}

type Group struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Components []GroupComponent `json:"components"`
}

type GroupComponent struct {
	ComponentID string `json:"component_id"`
	Name        string `json:"name"`
}

// IncidentsReq represents the incidents history JSON response.
type IncidentsReq struct {
	Incidents []Incident `json:"incidents"`
}

type Incident struct {
	ID                 string              `json:"id"`
	Name               string              `json:"name"`
	Status             string              `json:"status"`
	PublishedAt        time.Time           `json:"published_at"`
	Updates            []Update            `json:"updates"`
	AffectedComponents []AffectedComponent `json:"affected_components"`
	ComponentImpacts   []ComponentImpact   `json:"component_impacts"`
	StatusSummaries    []StatusSummary     `json:"status_summaries"`
	Type               string              `json:"type"`
}

type Update struct {
	ID                string            `json:"id"`
	PublishedAt       time.Time         `json:"published_at"`
	MessageString     string            `json:"message_string"`
	ToStatus          string            `json:"to_status"`
	ComponentStatuses []ComponentStatus `json:"component_statuses"`
}

type ComponentStatus struct {
	ComponentID string `json:"component_id"`
	Status      string `json:"status"`
}

type AffectedComponent struct {
	ComponentID   string `json:"component_id"`
	Status        string `json:"status"`
	CurrentStatus string `json:"current_status"`
}

// ComponentImpact is one stretch of time a component was affected. A nil EndAt means it still is.
type ComponentImpact struct {
	ComponentID string     `json:"component_id"`
	EndAt       *time.Time `json:"end_at,omitempty"`
}

type StatusSummary struct {
	StartAt              time.Time  `json:"start_at"`
	EndAt                *time.Time `json:"end_at,omitempty"`
	WorstComponentStatus string     `json:"worst_component_status"`
}

// statusSeverities maps the worst component status to how much an incident counts. A full outage counts in full.
var statusSeverities = map[string]incidents.Severity{
	"":                     incidents.SeverityMinor,
	"none":                 incidents.SeverityMinor,
	"operational":          incidents.SeverityMinor,
	"degraded_performance": incidents.SeverityMinor,
	"partial_outage":       incidents.SeverityMajor,
}

// FetchComponentsHelper parses StatusReq, mapping groups and components to the domain models.
func FetchComponentsHelper(req StatusReq) components.AggregateComponents {
	groupedComponents := []components.ComponentGroup{}
	groupedComponentIDs := make(map[string]bool)

	for _, item := range req.Summary.Structure.Items {
		if item.Group != nil {
			g := components.ComponentGroup{
				Name:       item.Group.Name,
				ProviderID: item.Group.ID,
				Components: []components.Component{},
			}
			for _, c := range item.Group.Components {
				g.Components = append(g.Components, components.Component{
					Name:       c.Name,
					ProviderID: c.ComponentID,
				})
				groupedComponentIDs[c.ComponentID] = true
			}
			groupedComponents = append(groupedComponents, g)
		}
	}

	ungroupedComponents := []components.Component{}
	ungroupedComponentIDs := make(map[string]bool)
	for _, c := range req.Summary.Components {
		if !groupedComponentIDs[c.ID] {
			ungroupedComponents = append(ungroupedComponents, components.Component{
				Name:       c.Name,
				ProviderID: c.ID,
			})
			ungroupedComponentIDs[c.ID] = true
		}
	}

	// Some status pages only list their ungrouped components in the structure, summary.components is empty for them.
	for _, item := range req.Summary.Structure.Items {
		if item.Component != nil && !groupedComponentIDs[item.Component.ComponentID] && !ungroupedComponentIDs[item.Component.ComponentID] {
			ungroupedComponents = append(ungroupedComponents, components.Component{
				Name:       item.Component.Name,
				ProviderID: item.Component.ComponentID,
			})
			ungroupedComponentIDs[item.Component.ComponentID] = true
		}
	}

	return components.AggregateComponents{
		GroupedComponents:   groupedComponents,
		UngroupedComponents: ungroupedComponents,
	}
}

// FetchIncidentsHelper parses IncidentsReq, mapping historical incidents and updates to the domain models.
func FetchIncidentsHelper(req IncidentsReq, statusPageUrl string) []incidents.Incident {
	incidentList := []incidents.Incident{}
	for _, incidentReq := range req.Incidents {
		if incidentReq.Type != "" && incidentReq.Type != "incident" {
			continue
		}

		// An incident can be published well after its impact began.
		startedAt := incidentReq.PublishedAt
		worstImpact := ""
		for _, summary := range incidentReq.StatusSummaries {
			worstImpact = getWorseStatus(worstImpact, summary.WorstComponentStatus)
			if !summary.StartAt.IsZero() && summary.StartAt.Before(startedAt) {
				startedAt = summary.StartAt
			}
		}

		incident := incidents.Incident{
			Name:              incidentReq.Name,
			Severity:          statusSeverities[worstImpact],
			Link:              statusPageUrl + "/incidents/" + incidentReq.ID,
			ProviderImpact:    nullable.SetValue(worstImpact, worstImpact != ""),
			Impact:            nullable.SetValue(worstImpact, worstImpact != ""),
			ProviderID:        incidentReq.ID,
			ProviderCreatedAt: startedAt,
			Components:        []components.Component{},
			RecoveredAt:       recoveredAt(incidentReq.ComponentImpacts),
		}

		for _, comp := range incidentReq.AffectedComponents {
			incident.Components = append(incident.Components, components.Component{
				ProviderID: comp.ComponentID,
			})
		}

		incident.Updates = make([]incidents.IncidentUpdate, len(incidentReq.Updates))
		for idx, update := range incidentReq.Updates {
			incident.Updates[idx] = incidents.IncidentUpdate{
				Description:    update.MessageString,
				ProviderID:     update.ID,
				ProviderStatus: update.ToStatus,
				Status:         statusnormalizer.NormalizeIncidentStatus(update.ToStatus),
				StatusTime:     update.PublishedAt,
			}
		}

		incidentList = append(incidentList, incident)
	}

	return incidentList
}

// FetchScheduledMaintenancesHelper parses IncidentsReq, filtering and mapping historical scheduled maintenance windows to domain models.
func FetchScheduledMaintenancesHelper(req IncidentsReq, statusPageUrl string) []scheduledmaintenance.ScheduledMaintenance {
	maintenanceList := []scheduledmaintenance.ScheduledMaintenance{}
	for _, incidentReq := range req.Incidents {
		if incidentReq.Type != "maintenance" {
			continue
		}

		var startsAt time.Time
		var endsAt time.Time

		// A window can be split over several summaries, and its end is unknown while one of them is open.
		openEnded := false
		for _, summary := range incidentReq.StatusSummaries {
			if startsAt.IsZero() || summary.StartAt.Before(startsAt) {
				startsAt = summary.StartAt
			}
			if summary.EndAt == nil {
				openEnded = true
			} else if summary.EndAt.After(endsAt) {
				endsAt = *summary.EndAt
			}
		}
		if openEnded {
			endsAt = time.Time{}
		}

		if startsAt.IsZero() {
			startsAt = incidentReq.PublishedAt
		}
		if endsAt.IsZero() {
			endsAt = startsAt.Add(2 * time.Hour)
		}

		worstImpact := ""
		for _, summary := range incidentReq.StatusSummaries {
			worstImpact = getWorseStatus(worstImpact, summary.WorstComponentStatus)
		}

		maintenance := scheduledmaintenance.ScheduledMaintenance{
			Name:              incidentReq.Name,
			Link:              statusPageUrl + "/incidents/" + incidentReq.ID,
			StartsAt:          startsAt,
			EndsAt:            endsAt,
			ProviderImpact:    nullable.SetValue(worstImpact, worstImpact != ""),
			Impact:            nullable.SetValue(worstImpact, worstImpact != ""),
			ProviderID:        incidentReq.ID,
			ProviderCreatedAt: incidentReq.PublishedAt,
			Components:        []components.Component{},
		}

		for _, comp := range incidentReq.AffectedComponents {
			maintenance.Components = append(maintenance.Components, components.Component{
				ProviderID: comp.ComponentID,
			})
		}

		maintenance.Updates = make([]scheduledmaintenance.ScheduledMaintenanceUpdate, len(incidentReq.Updates))
		for idx, update := range incidentReq.Updates {
			maintenance.Updates[idx] = scheduledmaintenance.ScheduledMaintenanceUpdate{
				Description:    update.MessageString,
				ProviderID:     update.ID,
				Status:         statusnormalizer.NormalizeMaintenanceStatus(update.ToStatus),
				ProviderStatus: update.ToStatus,
				StatusTime:     update.PublishedAt,
			}
		}

		maintenanceList = append(maintenanceList, maintenance)
	}

	return maintenanceList
}

// recoveredAt returns when each component whose impacts have all ended recovered.
func recoveredAt(impacts []ComponentImpact) map[string]time.Time {
	recovered := map[string]time.Time{}
	open := map[string]bool{}
	for _, impact := range impacts {
		if impact.EndAt == nil {
			open[impact.ComponentID] = true
		} else if impact.EndAt.After(recovered[impact.ComponentID]) {
			recovered[impact.ComponentID] = *impact.EndAt
		}
	}
	for id := range open {
		delete(recovered, id)
	}
	return recovered
}

func getWorseStatus(current, next string) string {
	severity := map[string]int{
		"none":                 0,
		"operational":          1,
		"degraded_performance": 2,
		"partial_outage":       3,
		"full_outage":          4,
	}

	if severity[next] > severity[current] {
		return next
	}
	return current
}
