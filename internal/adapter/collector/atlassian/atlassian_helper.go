package atlassian

import (
	"cmp"
	"slices"
	"time"

	"github.com/samber/lo"
	"github.com/yash492/statusy/internal/common/nullable"
	"github.com/yash492/statusy/internal/common/statusnormalizer"
	"github.com/yash492/statusy/internal/domain/components"
	"github.com/yash492/statusy/internal/domain/incidents"
	"github.com/yash492/statusy/internal/domain/scheduledmaintenance"
)

// impactSeverities maps the incident impact to how much it counts. Unmapped ones, like critical, count in full.
var impactSeverities = map[string]incidents.Severity{
	"none":        incidents.SeverityMinor,
	"minor":       incidents.SeverityMinor,
	"maintenance": incidents.SeverityMinor,
	"major":       incidents.SeverityMajor,
}

func FetchComponentsHelper(req ComponentsReq) components.AggregateComponents {

	ungroupedComponents := []components.Component{}
	groupedComponentsIDNameMap := map[string]string{}
	componentsToBeGrouped := []Component{}
	groupedComponents := map[string]components.ComponentGroup{}

	for _, atlassianComponent := range req.Components {
		if atlassianComponent.GroupID == nil {
			if !atlassianComponent.Group {
				ungroupedComponents = append(ungroupedComponents, components.Component{
					Name:       atlassianComponent.Name,
					ProviderID: atlassianComponent.ID,
				})

			} else if atlassianComponent.Group {
				groupedComponentsIDNameMap[atlassianComponent.ID] = atlassianComponent.Name
			}
		} else {
			componentsToBeGrouped = append(componentsToBeGrouped, atlassianComponent)
		}
	}

	for _, altassianComponent := range componentsToBeGrouped {
		if altassianComponent.GroupID == nil {
			continue
		}
		componentGroupName, listed := groupedComponentsIDNameMap[*altassianComponent.GroupID]
		// Some pages point to groups they never list, which would have no name.
		if !listed {
			ungroupedComponents = append(ungroupedComponents, components.Component{
				Name:       altassianComponent.Name,
				ProviderID: altassianComponent.ID,
			})
			continue
		}
		componentGroupID := *altassianComponent.GroupID
		groupedComponent, ok := groupedComponents[*altassianComponent.GroupID]
		if !ok {
			groupedComponent = components.ComponentGroup{
				Name:       componentGroupName,
				ProviderID: componentGroupID,
				Components: []components.Component{},
			}
		}
		component := components.Component{
			Name:       altassianComponent.Name,
			ProviderID: altassianComponent.ID,
		}

		groupedComponent.Components = append(groupedComponent.Components, component)
		groupedComponents[*altassianComponent.GroupID] = groupedComponent

	}

	return components.AggregateComponents{
		UngroupedComponents: ungroupedComponents,
		GroupedComponents:   lo.Values(groupedComponents),
	}
}

// shownAt is the time the page shows for an update, which a company can backdate.
func shownAt(update IncidentUpdate) time.Time {
	return cmp.Or(update.DisplayAt, update.CreatedAt)
}

// timeline returns the updates in the order they were posted, with DisplayAt set to the time each one counts from.
// The one posted last is the current state, so it must not count from before another, whatever the page shows.
func timeline(updates []IncidentUpdate) []IncidentUpdate {
	ordered := slices.Clone(updates)
	// The feed lists the newest first.
	slices.Reverse(ordered)
	slices.SortStableFunc(ordered, func(a, b IncidentUpdate) int { return a.CreatedAt.Compare(b.CreatedAt) })

	var latest time.Time
	for i, update := range ordered {
		ordered[i].DisplayAt = shownAt(update)
		if ordered[i].DisplayAt.After(latest) {
			latest = ordered[i].DisplayAt
		}
	}
	if len(ordered) > 0 {
		ordered[len(ordered)-1].DisplayAt = latest
	}
	return ordered
}

// startOf is the earliest time the page shows for an incident. It can be long after the incident was created.
func startOf(incident Incident) time.Time {
	if len(incident.IncidentUpdates) == 0 {
		return incident.CreatedAt
	}
	return shownAt(lo.MinBy(incident.IncidentUpdates, func(a, b IncidentUpdate) bool {
		return shownAt(a).Before(shownAt(b))
	}))
}

func FetchIncidentsHelper(req IncidentReq) []incidents.Incident {
	incidentList := []incidents.Incident{}
	for _, incidentReq := range req.Incidents {
		incident := incidents.Incident{
			Name:              incidentReq.Name,
			Severity:          impactSeverities[incidentReq.Impact],
			Link:              incidentReq.Shortlink,
			ProviderImpact:    nullable.SetValue(incidentReq.Impact, incidentReq.Impact != ""),
			Impact:            nullable.SetValue(incidentReq.Impact, incidentReq.Impact != ""),
			ProviderID:        incidentReq.ID,
			ProviderCreatedAt: startOf(incidentReq),
		}

		incident.Updates = lo.Map(timeline(incidentReq.IncidentUpdates), func(update IncidentUpdate, _ int) incidents.IncidentUpdate {
			return incidents.IncidentUpdate{
				Description:    update.Body,
				ProviderID:     update.ID,
				Status:         statusnormalizer.NormalizeIncidentStatus(update.Status),
				ProviderStatus: update.Status,
				StatusTime:     update.DisplayAt,
				PostedAt:       update.CreatedAt,
			}
		})

		incident.Components = lo.Map(incidentReq.IncidentComponents, func(component IncidentComponent, _ int) components.Component {
			return components.Component{
				Name:       component.Name,
				ProviderID: component.ID,
			}
		})
		incidentList = append(incidentList, incident)
	}

	return incidentList
}

func FetchScheduledMaintenanceHelper(req ScheduledMaintenanceReq) []scheduledmaintenance.ScheduledMaintenance {
	scheduledMaintenanceList := []scheduledmaintenance.ScheduledMaintenance{}
	for _, scheduledMaintenanceReq := range req.ScheduledMaintenances {
		scheduledMaintenance := scheduledmaintenance.ScheduledMaintenance{
			Name:              scheduledMaintenanceReq.Name,
			Link:              scheduledMaintenanceReq.Shortlink,
			StartsAt:          scheduledMaintenanceReq.ScheduledFor,
			EndsAt:            scheduledMaintenanceReq.ScheduledUntil,
			ProviderImpact:    nullable.SetValue(scheduledMaintenanceReq.Impact, scheduledMaintenanceReq.Impact != ""),
			Impact:            nullable.SetValue(scheduledMaintenanceReq.Impact, scheduledMaintenanceReq.Impact != ""),
			ProviderID:        scheduledMaintenanceReq.ID,
			ProviderCreatedAt: scheduledMaintenanceReq.CreatedAt,
		}

		scheduledMaintenance.Updates = lo.Map(timeline(scheduledMaintenanceReq.IncidentUpdates), func(update IncidentUpdate, _ int) scheduledmaintenance.ScheduledMaintenanceUpdate {
			return scheduledmaintenance.ScheduledMaintenanceUpdate{
				Description:    update.Body,
				ProviderID:     update.ID,
				ProviderStatus: update.Status,
				Status:         statusnormalizer.NormalizeMaintenanceStatus(update.Status),
				StatusTime:     update.DisplayAt,
				PostedAt:       update.CreatedAt,
			}
		})

		scheduledMaintenance.Components = lo.Map(scheduledMaintenanceReq.IncidentComponents, func(component IncidentComponent, _ int) components.Component {
			return components.Component{
				Name:       component.Name,
				ProviderID: component.ID,
			}
		})

		scheduledMaintenanceList = append(scheduledMaintenanceList, scheduledMaintenance)

	}

	return scheduledMaintenanceList
}
