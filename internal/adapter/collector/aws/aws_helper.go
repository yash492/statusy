package aws

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/samber/lo"
	"github.com/yash492/statusy/internal/common/nullable"
	"github.com/yash492/statusy/internal/common/statusnormalizer"
	"github.com/yash492/statusy/internal/domain/components"
	"github.com/yash492/statusy/internal/domain/incidents"
)

const (
	globalGroupID   = "global"
	globalGroupName = "Global"
	resolvedPrefix  = "[RESOLVED]"
	// providerStatusResolved is the event_log status AWS uses once an event is over.
	providerStatusResolved = "0"
)

// awsImpacts maps the AWS event status to the label used by the AWS Health Dashboard.
var awsImpacts = map[string]string{
	"1": "impacted",
	"2": "degraded",
	"3": "disrupted",
}

// awsSeverities maps the AWS event status to how much it counts. Only a disruption is an outage.
var awsSeverities = map[string]incidents.Severity{
	"1": incidents.SeverityMinor,
	"2": incidents.SeverityMinor,
	"3": incidents.SeverityMajor,
}

// ServicesReq represents services.json: one row per service and region.
type ServicesReq []ServiceRow

type ServiceRow struct {
	Service     string  `json:"service"`
	ServiceName string  `json:"service_name"`
	RegionID    string  `json:"region_id"`
	RegionName  *string `json:"region_name"`
}

// HistoryEventsReq represents historyevents.json, keyed by "<service>-<region>".
// Active events are part of it as well, so currentevents is not needed.
// Events are decoded one by one, so a malformed one does not hold up the rest.
type HistoryEventsReq map[string][]json.RawMessage

type HistoryEvent struct {
	ARN              string                     `json:"arn"`
	Summary          string                     `json:"summary"`
	Status           json.Number                `json:"status"`
	Date             json.Number                `json:"date"`
	EventLog         []EventLog                 `json:"event_log"`
	ImpactedServices map[string]ImpactedService `json:"impacted_services"`
	StatusChanges    []ServiceStatusChange      `json:"impacted_service_status_changes"`
}

// ServiceStatusChange is one step in the life of an impacted service. Not every event lists them.
type ServiceStatusChange struct {
	Service   string      `json:"service"`
	Current   json.Number `json:"current_status"`
	Timestamp json.Number `json:"timestamp"` // milliseconds, unlike the other times
}

type EventLog struct {
	Message   string      `json:"message"`
	Status    json.Number `json:"status"`
	Timestamp json.Number `json:"timestamp"`
}

type ImpactedService struct {
	ServiceName string `json:"service_name"`
	// Current is "0" once the service has recovered, even while the event goes on for others.
	Current json.Number `json:"current"`
}

func fetchComponentsHelper(req ServicesReq) components.AggregateComponents {
	groups := map[string]*components.ComponentGroup{}

	for _, row := range req {
		groupID, groupName := globalGroupID, globalGroupName
		if row.RegionID != "" {
			groupID = row.RegionID
			groupName = fmt.Sprintf("%s (%s)", row.RegionID, lo.FromPtr(row.RegionName))
		}

		group, ok := groups[groupID]
		if !ok {
			group = &components.ComponentGroup{Name: groupName, ProviderID: groupID}
			groups[groupID] = group
		}
		group.Components = append(group.Components, components.Component{
			Name:       row.ServiceName,
			ProviderID: row.Service,
		})
	}

	groupedComponents := lo.MapToSlice(groups, func(_ string, group *components.ComponentGroup) components.ComponentGroup {
		sort.Slice(group.Components, func(i, j int) bool {
			return group.Components[i].Name < group.Components[j].Name
		})
		return *group
	})
	sort.Slice(groupedComponents, func(i, j int) bool {
		return groupedComponents[i].ProviderID < groupedComponents[j].ProviderID
	})

	return components.AggregateComponents{
		UngroupedComponents: []components.Component{},
		GroupedComponents:   groupedComponents,
	}
}

// fetchIncidentsHelper names the service and region in each title when services lists them. It also returns an error for each event it had to skip.
func fetchIncidentsHelper(req HistoryEventsReq, services ServicesReq) ([]incidents.Incident, []error) {
	var skipped []error
	incidentList := []incidents.Incident{}
	seen := map[string]struct{}{}
	names := serviceNames(services)

	// Map iteration order is random, so walk the keys sorted to keep the output stable.
	keys := lo.Keys(req)
	sort.Strings(keys)

	for _, key := range keys {
		for _, raw := range req[key] {
			event, err := decodeEvent(raw)
			if err != nil {
				skipped = append(skipped, fmt.Errorf("event under %q: %w", key, err))
				continue
			}

			// The dashboard skips events without updates and hidden (-1) updates.
			logs := lo.Filter(event.EventLog, func(l EventLog, _ int) bool {
				return l.Status.String() != "-1"
			})
			if len(logs) == 0 {
				continue
			}
			if _, ok := seen[event.ARN]; ok {
				continue
			}
			seen[event.ARN] = struct{}{}

			createdAt, _ := event.Date.Int64()
			title, markedResolved := trimResolvedPrefix(event.Summary)
			impact, hasImpact := awsImpacts[event.Status.String()]

			incident := incidents.Incident{
				Name:              names[key] + title,
				Severity:          awsSeverities[event.Status.String()],
				Link:              fmt.Sprintf("%s?eventID=%s", statusPageUrl, url.QueryEscape(event.ARN)),
				ProviderImpact:    nullable.SetValue(event.Status.String(), hasImpact),
				Impact:            nullable.SetValue(impact, hasImpact),
				ProviderID:        event.ARN,
				ProviderCreatedAt: time.Unix(createdAt, 0).UTC(),
			}

			incident.Updates = incidentUpdates(event.ARN, logs)
			last := lo.MaxBy(incident.Updates, func(a, b incidents.IncidentUpdate) bool {
				return !a.StatusTime.Before(b.StatusTime)
			})
			if markedResolved && last.ProviderStatus != providerStatusResolved {
				// AWS closes some events by changing the title only.
				last = incidents.IncidentUpdate{
					Description:    "AWS marked this event as resolved.",
					ProviderID:     event.ARN + "#resolved",
					Status:         normalizeEventLogStatus(providerStatusResolved),
					ProviderStatus: providerStatusResolved,
					StatusTime:     last.StatusTime,
				}
				incident.Updates = append(incident.Updates, last)
			}

			incident.Components = incidentComponents(key, event)
			incident.RecoveredAt = recoveredAt(event, last.StatusTime)
			incidentList = append(incidentList, incident)
		}
	}

	return incidentList, skipped
}

// serviceNames maps the key of an event to the start of its title, like "Amazon S3 (Zurich): ".
func serviceNames(rows ServicesReq) map[string]string {
	names := make(map[string]string, len(rows))
	for _, row := range rows {
		if row.ServiceName == "" {
			continue
		}
		name := row.ServiceName
		if region := lo.FromPtr(row.RegionName); region != "" {
			name = fmt.Sprintf("%s (%s)", name, region)
		}
		names[row.Service] = name + ": "
	}
	return names
}

func decodeEvent(raw json.RawMessage) (HistoryEvent, error) {
	var event HistoryEvent
	if err := json.Unmarshal(raw, &event); err != nil {
		return HistoryEvent{}, err
	}
	if event.ARN == "" {
		return HistoryEvent{}, errors.New("no arn")
	}
	if _, err := event.Date.Int64(); err != nil {
		return HistoryEvent{}, fmt.Errorf("date: %w", err)
	}
	// Postgres cannot store NUL characters.
	event.ARN = withoutNUL(event.ARN)
	event.Summary = withoutNUL(event.Summary)
	for i, l := range event.EventLog {
		if _, err := l.Timestamp.Int64(); err != nil {
			return HistoryEvent{}, fmt.Errorf("event_log timestamp: %w", err)
		}
		event.EventLog[i].Message = withoutNUL(l.Message)
	}
	return event, nil
}

func withoutNUL(s string) string {
	return strings.ReplaceAll(s, "\x00", "")
}

// recoveredAt returns when each impacted service that is fine again recovered.
// Without a recorded change that is taken to be the latest update.
func recoveredAt(event HistoryEvent, latestUpdate time.Time) map[string]time.Time {
	changedAt := map[string]time.Time{}
	for _, change := range event.StatusChanges {
		millis, err := change.Timestamp.Int64()
		if err != nil || change.Current.String() != providerStatusResolved {
			continue
		}
		if at := time.UnixMilli(millis).UTC(); at.After(changedAt[change.Service]) {
			changedAt[change.Service] = at
		}
	}

	recovered := map[string]time.Time{}
	for id, service := range event.ImpactedServices {
		if service.Current.String() != providerStatusResolved {
			continue
		}
		recovered[id] = latestUpdate
		if at, ok := changedAt[id]; ok {
			recovered[id] = at
		}
	}
	return recovered
}

func trimResolvedPrefix(summary string) (title string, resolved bool) {
	summary = strings.TrimSpace(summary)
	if len(summary) >= len(resolvedPrefix) && strings.EqualFold(summary[:len(resolvedPrefix)], resolvedPrefix) {
		return strings.TrimSpace(summary[len(resolvedPrefix):]), true
	}
	return summary, false
}

func incidentUpdates(arn string, logs []EventLog) []incidents.IncidentUpdate {
	repeats := map[string]int{}
	return lo.Map(logs, func(l EventLog, _ int) incidents.IncidentUpdate {
		timestamp, _ := l.Timestamp.Int64()
		id := fmt.Sprintf("%s#%d", arn, timestamp)
		repeats[id]++
		if n := repeats[id]; n > 1 {
			// Two updates can share a second.
			id = fmt.Sprintf("%s#%d", id, n)
		}
		return incidents.IncidentUpdate{
			Description:    l.Message,
			ProviderID:     id,
			Status:         normalizeEventLogStatus(l.Status.String()),
			ProviderStatus: l.Status.String(),
			StatusTime:     time.Unix(timestamp, 0).UTC(),
		}
	})
}

// normalizeEventLogStatus converts the AWS severity-style status into a lifecycle status.
// AWS does not publish identified/monitoring states, so everything unresolved is investigating.
func normalizeEventLogStatus(status string) string {
	if status == providerStatusResolved {
		return statusnormalizer.NormalizeIncidentStatus("resolved")
	}
	return statusnormalizer.NormalizeIncidentStatus("investigating")
}

// incidentComponents lists the service the event is filed under, whose key is "<service>-<region>",
// and the impacted services. AWS often leaves the first out of the second.
func incidentComponents(key string, event HistoryEvent) []components.Component {
	impactedKeys := lo.Uniq(append(lo.Keys(event.ImpactedServices), key))
	sort.Strings(impactedKeys)

	return lo.Map(impactedKeys, func(impactedKey string, _ int) components.Component {
		return components.Component{
			Name:       lo.CoalesceOrEmpty(event.ImpactedServices[impactedKey].ServiceName, impactedKey),
			ProviderID: impactedKey,
		}
	})
}
