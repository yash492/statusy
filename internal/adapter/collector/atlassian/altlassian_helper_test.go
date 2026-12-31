package atlassian

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/yash492/statusy/internal/domain/components"
	"github.com/yash492/statusy/internal/domain/incidents"
)

func TestCircleciComponents(t *testing.T) {

	type testAtlassianComponent struct {
		input struct {
			inputJson   string
			serviceSlug string
		}
		expectedOutput components.AggregateComponents
	}

	tests := []testAtlassianComponent{
		{
			input: struct {
				inputJson   string
				serviceSlug string
			}{
				inputJson: `
				{
					"components": [
					{
						"id": "31vvcfzgyyzk",
						"name": "AWS",
						"status": "operational",
						"created_at": "2014-04-01T20:56:28.951Z",
						"updated_at": "2022-11-02T18:09:28.232Z",
						"position": 1,
						"description": "EC2 in us-east-1",
						"showcase": false,
						"start_date": null,
						"group_id": "5051gf6x40v1",
						"page_id": "6w4r0ttlx5ft",
						"group": false,
						"only_show_if_degraded": false
					},
					{
						"id": "8gmrsrb87lxr",
						"name": "Atlassian Bitbucket API",
						"status": "operational",
						"created_at": "2016-08-03T15:33:38.732Z",
						"updated_at": "2025-10-08T19:19:47.435Z",
						"position": 1,
						"description": null,
						"showcase": false,
						"start_date": null,
						"group_id": "s21fdjds0k15",
						"page_id": "6w4r0ttlx5ft",
						"group": false,
						"only_show_if_degraded": false
					},
					{
						"id": "9vxrymzc4lh5",
						"name": "Atlassian Bitbucket Source downloads",
						"status": "operational",
						"created_at": "2016-08-03T15:33:54.107Z",
						"updated_at": "2025-07-19T17:30:22.849Z",
						"position": 2,
						"description": null,
						"showcase": false,
						"start_date": null,
						"group_id": "s21fdjds0k15",
						"page_id": "6w4r0ttlx5ft",
						"group": false,
						"only_show_if_degraded": false
					},
					{
						"id": "sj405f2dg5ny",
						"name": "Google Cloud Platform Google Cloud DNS",
						"status": "operational",
						"created_at": "2016-09-01T00:28:16.059Z",
						"updated_at": "2023-12-05T01:49:58.175Z",
						"position": 2,
						"description": null,
						"showcase": false,
						"start_date": null,
						"group_id": "5051gf6x40v1",
						"page_id": "6w4r0ttlx5ft",
						"group": false,
						"only_show_if_degraded": false
					},
					{
						"id": "k7z3xkf61sff",
						"name": "CircleCI Releases",
						"status": "operational",
						"created_at": "2024-02-19T17:40:30.067Z",
						"updated_at": "2025-05-02T13:48:42.246Z",
						"position": 12,
						"description": "Subsystem responsible for tracking and managing releases.",
						"showcase": true,
						"start_date": "2024-02-19",
						"group_id": null,
						"page_id": "6w4r0ttlx5ft",
						"group": false,
						"only_show_if_degraded": false
					},

					{
						"id": "gx397f9wvq4w",
						"name": "Billing \u0026 Account",
						"status": "operational",
						"created_at": "2020-05-22T18:12:56.408Z",
						"updated_at": "2025-07-12T20:00:21.160Z",
						"position": 14,
						"description": "Payment processing and billing account changes.",
						"showcase": false,
						"start_date": null,
						"group_id": null,
						"page_id": "6w4r0ttlx5ft",
						"group": false,
						"only_show_if_degraded": false
					},
					{
						"id": "5051gf6x40v1",
						"name": "CircleCI Dependencies",
						"status": "operational",
						"created_at": "2020-10-23T23:02:58.992Z",
						"updated_at": "2025-05-02T13:48:42.302Z",
						"position": 15,
						"description": "Third party services that CircleCI infrastructure depends on.",
						"showcase": false,
						"start_date": null,
						"group_id": null,
						"page_id": "6w4r0ttlx5ft",
						"group": true,
						"only_show_if_degraded": false,
						"components": [
							"31vvcfzgyyzk",
							"sj405f2dg5ny"
						]
					},
					{
						"id": "s21fdjds0k15",
						"name": "Upstream Services",
						"status": "operational",
						"created_at": "2020-10-23T23:23:34.529Z",
						"updated_at": "2025-05-02T13:48:42.342Z",
						"position": 16,
						"description": "Third party services that may impact jobs.",
						"showcase": false,
						"start_date": null,
						"group_id": null,
						"page_id": "6w4r0ttlx5ft",
						"group": true,
						"only_show_if_degraded": false,
						"components": [
							"8gmrsrb87lxr",
							"9vxrymzc4lh5"
						]
					}
				]
			}	`,
				serviceSlug: "circleci",
			},
			expectedOutput: components.AggregateComponents{
				GroupedComponents: []components.ComponentGroup{
					{
						Name:       "CircleCI Dependencies",
						ProviderID: "5051gf6x40v1",
						Components: []components.Component{
							{Name: "AWS", ProviderID: "31vvcfzgyyzk"},
							{Name: "Google Cloud Platform Google Cloud DNS", ProviderID: "sj405f2dg5ny"},
						},
					},
					{
						Name:       "Upstream Services",
						ProviderID: "s21fdjds0k15",
						Components: []components.Component{
							{Name: "Atlassian Bitbucket API", ProviderID: "8gmrsrb87lxr"},
							{Name: "Atlassian Bitbucket Source downloads", ProviderID: "9vxrymzc4lh5"},
						},
					},
				},
				UngroupedComponents: []components.Component{
					{Name: "CircleCI Releases", ProviderID: "k7z3xkf61sff"},
					{Name: "Billing & Account", ProviderID: "gx397f9wvq4w"},
				},
			},
		},
	}

	for _, tt := range tests {
		var atlassianComponents ComponentsReq
		err := json.Unmarshal([]byte(tt.input.inputJson), &atlassianComponents)
		if err != nil {
			t.Fatalf("unmarshalling circleci components went wrong %s", err.Error())
		}

		normalizedComponents := FetchComponentsHelper(atlassianComponents)
		resultOutputComponentMap := map[string]components.Component{}
		for _, ungroupedComponent := range normalizedComponents.UngroupedComponents {
			resultOutputComponentMap[ungroupedComponent.ProviderID] = ungroupedComponent
		}

		for _, expectedUngroupedComponent := range tt.expectedOutput.UngroupedComponents {
			resultOutputComponent, ok := resultOutputComponentMap[expectedUngroupedComponent.ProviderID]
			if !ok {
				t.Fatalf("component %s (provider id: %s) does not exists in expected components", expectedUngroupedComponent.Name, expectedUngroupedComponent.ProviderID)
			}

			if resultOutputComponent.Name != expectedUngroupedComponent.Name {
				t.Fatalf("expected component name is %s, got %s", expectedUngroupedComponent.Name, resultOutputComponent.Name)
			}

			if resultOutputComponent.ProviderID != expectedUngroupedComponent.ProviderID {
				t.Fatalf("expected component provider_id is %s, got %s", expectedUngroupedComponent.ProviderID, resultOutputComponent.ProviderID)
			}

		}

		resultOutputComponentMapForComponentGroup := map[string]map[string]components.Component{}
		resultOutputComponentGroupMap := map[string]components.ComponentGroup{}

		for _, groupedComponent := range normalizedComponents.GroupedComponents {
			resultOutputComponentGroupMap[groupedComponent.ProviderID] = groupedComponent
			for _, component := range groupedComponent.Components {
				output, ok := resultOutputComponentMapForComponentGroup[groupedComponent.ProviderID]
				if !ok {
					resultOutputComponentMapForComponentGroup[groupedComponent.ProviderID] = map[string]components.Component{
						component.ProviderID: component,
					}
				} else {
					output[component.ProviderID] = component
				}
			}
		}

		for _, component := range tt.expectedOutput.GroupedComponents {
			resultOutputComponentGroup, ok := resultOutputComponentGroupMap[component.ProviderID]
			if !ok {
				t.Fatalf("component group %s (provider id: %s) does not exists in expected components", resultOutputComponentGroup.Name, resultOutputComponentGroup.ProviderID)
			}

			if resultOutputComponentGroup.Name != component.Name {
				t.Fatalf("expected component name is %s, got %s", component.Name, resultOutputComponentGroup.Name)

			}

			if resultOutputComponentGroup.ProviderID != component.ProviderID {
				t.Fatalf("expected component provider_id is %s, got %s", component.ProviderID, resultOutputComponentGroup.ProviderID)
			}

			for _, expectedChildComponent := range component.Components {
				resultChildComponents := resultOutputComponentMapForComponentGroup[component.ProviderID]
				resultOutputComponent, ok := resultChildComponents[expectedChildComponent.ProviderID]
				if !ok {
					t.Fatalf("component %s (provider id: %s) does not exists in expected components", expectedChildComponent.Name, expectedChildComponent.ProviderID)
				}

				if resultOutputComponent.Name != expectedChildComponent.Name {
					t.Fatalf("expected component name is %s, got %s", expectedChildComponent.Name, resultOutputComponent.Name)
				}

				if resultOutputComponent.ProviderID != expectedChildComponent.ProviderID {
					t.Fatalf("expected component provider_id is %s, got %s", expectedChildComponent.ProviderID, resultOutputComponent.ProviderID)
				}

			}

		}
	}

}

func TestIncidentSeverity(t *testing.T) {
	tests := map[string]incidents.Severity{
		"none":        incidents.SeverityMinor,
		"minor":       incidents.SeverityMinor,
		"maintenance": incidents.SeverityMinor,
		"major":       incidents.SeverityMajor,
		"critical":    incidents.SeverityUnknown,
		"something":   incidents.SeverityUnknown,
		"":            incidents.SeverityUnknown,
	}

	for impact, expected := range tests {
		result := FetchIncidentsHelper(IncidentReq{Incidents: []Incident{{Impact: impact}}})
		if result[0].Severity != expected {
			t.Errorf("impact %q: severity = %q, want %q", impact, result[0].Severity, expected)
		}
	}
}

func TestComponentsOfAnUnlistedGroupAreUngrouped(t *testing.T) {
	groupID := "missing"
	result := FetchComponentsHelper(ComponentsReq{Components: []Component{
		{ID: "c1", Name: "API", GroupID: &groupID},
	}})

	if len(result.GroupedComponents) != 0 {
		t.Errorf("grouped = %+v, want none", result.GroupedComponents)
	}
	if len(result.UngroupedComponents) != 1 || result.UngroupedComponents[0].ProviderID != "c1" {
		t.Errorf("ungrouped = %+v, want c1", result.UngroupedComponents)
	}
}

func TestTimesAreTheOnesThePageShows(t *testing.T) {
	midnight := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	noon, afternoon := midnight.Add(12*time.Hour), midnight.Add(14*time.Hour)
	updates := []IncidentUpdate{
		{ID: "plain", CreatedAt: afternoon},
		{ID: "backdated", CreatedAt: noon.Add(time.Hour), DisplayAt: noon},
	}

	list := FetchIncidentsHelper(IncidentReq{Incidents: []Incident{
		{ID: "a", CreatedAt: midnight, IncidentUpdates: updates},
		{ID: "no updates", CreatedAt: midnight},
	}})
	assert.Equal(t, noon, list[0].Updates[0].StatusTime)
	assert.Equal(t, afternoon, list[0].Updates[1].StatusTime)
	assert.Equal(t, noon, list[0].ProviderCreatedAt, "the start is the earliest update shown")
	assert.Equal(t, midnight, list[1].ProviderCreatedAt)

	planned := FetchScheduledMaintenanceHelper(ScheduledMaintenanceReq{ScheduledMaintenances: []ScheduledMaintenance{
		{ID: "m", CreatedAt: midnight, IncidentUpdates: updates},
	}})
	assert.Equal(t, noon, planned[0].Updates[0].StatusTime)
	assert.Equal(t, afternoon, planned[0].Updates[1].StatusTime)
	assert.Equal(t, midnight, planned[0].ProviderCreatedAt)
}

func TestTheUpdatePostedLastIsTheCurrentState(t *testing.T) {
	posted := time.Date(2026, 3, 1, 15, 0, 0, 0, time.UTC)
	shown := func(hour, minute int) time.Time { return time.Date(2026, 3, 1, hour, minute, 0, 0, time.UTC) }
	update := func(status string, millis time.Duration, display time.Time) IncidentUpdate {
		return IncidentUpdate{ID: status, Status: status, CreatedAt: posted.Add(millis * time.Millisecond), DisplayAt: display}
	}

	// Newest first, as the feed lists them. The times are those of Chime's example incident.
	incident := FetchIncidentsHelper(IncidentReq{Incidents: []Incident{{IncidentUpdates: []IncidentUpdate{
		update("resolved", 3, shown(14, 20)),
		update("monitoring", 2, shown(14, 10)),
		update("identified", 1, shown(14, 16)),
		update("investigating", 0, shown(14, 46)),
	}}}})[0]
	var order []string
	var times []time.Time
	for _, u := range incident.Updates {
		order, times = append(order, u.ProviderStatus), append(times, u.StatusTime)
	}
	assert.Equal(t, []string{"investigating", "identified", "monitoring", "resolved"}, order)
	assert.Equal(t, []time.Time{shown(14, 46), shown(14, 16), shown(14, 10), shown(14, 46)}, times)
	assert.Equal(t, shown(14, 10), incident.ProviderCreatedAt)

	// Rounded times can be shared, and then the posting order has to be kept.
	planned := FetchScheduledMaintenanceHelper(ScheduledMaintenanceReq{ScheduledMaintenances: []ScheduledMaintenance{{IncidentUpdates: []IncidentUpdate{
		update("completed", 2, shown(14, 0)),
		update("in_progress", 1, shown(14, 0)),
		update("scheduled", 0, shown(14, 30)),
	}}}})[0]
	assert.Equal(t, "scheduled", planned.Updates[0].ProviderStatus)
	assert.Equal(t, "in_progress", planned.Updates[1].ProviderStatus)
	assert.Equal(t, "completed", planned.Updates[2].ProviderStatus)
	assert.Equal(t, shown(14, 0), planned.Updates[1].StatusTime)
	assert.Equal(t, shown(14, 30), planned.Updates[2].StatusTime)
}
