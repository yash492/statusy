package incidentio_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yash492/statusy/internal/adapter/collector/incidentio"
	"github.com/yash492/statusy/internal/domain/incidents"
)

func TestFetchComponentsHelper(t *testing.T) {
	// Read the sample status JSON
	path := filepath.Join("../../../../", "tmp", "openai_status.json")
	bytes, err := os.ReadFile(path)
	if err != nil {
		t.Skip("Skipping test: tmp/openai_status.json not found")
		return
	}

	var req incidentio.StatusReq
	err = json.Unmarshal(bytes, &req)
	assert.NoError(t, err)

	componentsResult := incidentio.FetchComponentsHelper(req)
	assert.NotEmpty(t, componentsResult.GroupedComponents)

	// Verify group APIs exists
	var foundAPIs bool
	for _, g := range componentsResult.GroupedComponents {
		if g.Name == "APIs" {
			foundAPIs = true
			assert.NotEmpty(t, g.Components)
			assert.Equal(t, "01K5H8S53SY1KMS4GQMNMQM1K5", g.ProviderID)
		}
	}
	assert.True(t, foundAPIs)
}

func TestFetchIncidentsHelper(t *testing.T) {
	// Read the sample incidents JSON
	path := filepath.Join("../../../../", "tmp", "openai_incidents.json")
	bytes, err := os.ReadFile(path)
	if err != nil {
		t.Skip("Skipping test: tmp/openai_incidents.json not found")
		return
	}

	var req incidentio.IncidentsReq
	err = json.Unmarshal(bytes, &req)
	assert.NoError(t, err)

	incidentsResult := incidentio.FetchIncidentsHelper(req, "https://status.openai.com")
	assert.NotEmpty(t, incidentsResult)

	for _, incident := range incidentsResult {
		assert.NotEmpty(t, incident.Name)
		assert.NotEmpty(t, incident.Link)
		assert.NotEmpty(t, incident.ProviderID)
		assert.False(t, incident.ProviderCreatedAt.IsZero())
		for _, update := range incident.Updates {
			assert.NotEmpty(t, update.Description)
			assert.NotEmpty(t, update.ProviderID)
			assert.NotEmpty(t, update.Status)
			assert.False(t, update.StatusTime.IsZero())
		}
	}
}

func TestFetchIncidentsAndMaintenances(t *testing.T) {
	mockJSON := `{
  "incidents": [
    {
      "updates": [
        {
          "published_at": "2026-01-30T10:42:56.002Z",
          "id": "01KG77ZCW3DBEXXB00VHC5GVZV",
          "message_string": "Some customers are unable to access the Invoices page. We have identified the issue and are working on a fix.",
          "to_status": "identified",
          "component_statuses": [
            {
              "component_id": "01JEV56RY027PA4NYX5H2RNAMC",
              "status": "degraded_performance"
            }
          ],
          "automated_update": false
        }
      ],
      "component_impacts": [
        {
          "start_at": "2026-01-30T10:42:56.002Z",
          "end_at": "2026-01-30T12:38:56.689Z",
          "id": "01KG77ZCW3QHCS75F58Y381918",
          "component_id": "01JEV56RY027PA4NYX5H2RNAMC",
          "status_page_incident_id": "01KG77ZCW3ZCZBXCRP47BT0KFG",
          "status": "degraded_performance"
        }
      ],
      "status_summaries": [
        {
          "start_at": "2026-01-30T10:42:56.002Z",
          "end_at": "2026-01-30T11:21:05.2Z",
          "worst_component_status": "degraded_performance"
        }
      ],
      "published_at": "2026-01-30T10:42:56.002Z",
      "id": "01KG77ZCW3ZCZBXCRP47BT0KFG",
      "status_page_id": "01JEV56RY0P76Q6QPHRZN5SJ9D",
      "name": "Invoices page not loading for some customers",
      "status": "resolved",
      "affected_components": [
        {
          "component_id": "01JEV56RY027PA4NYX5H2RNAMC",
          "status": "degraded_performance",
          "current_status": "operational"
        }
      ],
      "type": "incident"
    },
    {
      "updates": [
        {
          "published_at": "2026-01-21T14:43:41.913Z",
          "id": "01KFGG5S6T1Q0YQFDB2YWSFBAD",
          "message_string": "We're reaching out to inform you of a scheduled maintenance window...",
          "to_status": "maintenance_scheduled",
          "component_statuses": [
            {
              "component_id": "01JEV56RY04T2614381RR4X5AJ",
              "status": "under_maintenance"
            }
          ],
          "automated_update": false
        }
      ],
      "component_impacts": [
        {
          "start_at": "2026-01-25T00:00:00Z",
          "end_at": "2026-01-25T02:00:00Z",
          "id": "01KFS9X4QSQXBEZYZ8M4PCKVJA",
          "component_id": "01JEV56RY0GV18JSH8N9GECJ1G",
          "status_page_incident_id": "01KFGG5S6TRSJJNNBB3TQATY24",
          "status": "under_maintenance"
        }
      ],
      "status_summaries": [
        {
          "start_at": "2026-01-25T00:00:00Z",
          "end_at": "2026-01-25T02:00:00Z",
          "worst_component_status": "under_maintenance"
        }
      ],
      "published_at": "2026-01-21T14:43:41.913Z",
      "id": "01KFGG5S6TRSJJNNBB3TQATY24",
      "status_page_id": "01JEV56RY0P76Q6QPHRZN5SJ9D",
      "name": "Scheduled Pleo Maintenance",
      "status": "maintenance_complete",
      "affected_components": [
        {
          "component_id": "01JEV56RY0GV18JSH8N9GECJ1G",
          "status": "under_maintenance",
          "current_status": "operational"
        }
      ],
      "type": "maintenance"
    }
  ]
}`

	var req incidentio.IncidentsReq
	err := json.Unmarshal([]byte(mockJSON), &req)
	assert.NoError(t, err)

	incidentsResult := incidentio.FetchIncidentsHelper(req, "https://status.pleo.io")
	assert.Len(t, incidentsResult, 1)
	assert.Equal(t, "01KG77ZCW3ZCZBXCRP47BT0KFG", incidentsResult[0].ProviderID)
	assert.Equal(t, "Invoices page not loading for some customers", incidentsResult[0].Name)

	maintenancesResult := incidentio.FetchScheduledMaintenancesHelper(req, "https://status.pleo.io")
	assert.Len(t, maintenancesResult, 1)
	assert.Equal(t, "01KFGG5S6TRSJJNNBB3TQATY24", maintenancesResult[0].ProviderID)
	assert.Equal(t, "Scheduled Pleo Maintenance", maintenancesResult[0].Name)
}

func TestFetchComponentsHelperUngroupedComponents(t *testing.T) {
	// Pages without groups only list their components in the structure, summary.components is empty.
	raw := `{"summary": {
		"components": [{"id": "c-listed", "name": "Listed"}],
		"structure": {"items": [
			{"group": {"id": "g1", "name": "APIs", "components": [{"component_id": "c-grouped", "name": "Grouped"}]}},
			{"component": {"component_id": "c-listed", "name": "Listed"}},
			{"component": {"component_id": "c-structure", "name": "Structure only"}},
			{"component": {"component_id": "c-grouped", "name": "Grouped"}}
		]}
	}}`

	var req incidentio.StatusReq
	assert.NoError(t, json.Unmarshal([]byte(raw), &req))

	result := incidentio.FetchComponentsHelper(req)
	assert.Len(t, result.GroupedComponents, 1)
	assert.Equal(t, "c-grouped", result.GroupedComponents[0].Components[0].ProviderID)

	// a component is neither repeated when it is in summary.components and the structure, nor when it is grouped
	assert.Len(t, result.UngroupedComponents, 2)
	assert.Equal(t, "c-listed", result.UngroupedComponents[0].ProviderID)
	assert.Equal(t, "c-structure", result.UngroupedComponents[1].ProviderID)
	assert.Equal(t, "Structure only", result.UngroupedComponents[1].Name)
}

func TestFetchIncidentsHelperSeverity(t *testing.T) {
	tests := []struct {
		worst    []string
		expected incidents.Severity
	}{
		{nil, incidents.SeverityMinor},
		{[]string{""}, incidents.SeverityMinor},
		{[]string{"none"}, incidents.SeverityMinor},
		{[]string{"operational"}, incidents.SeverityMinor},
		{[]string{"degraded_performance"}, incidents.SeverityMinor},
		{[]string{"degraded_performance", "partial_outage"}, incidents.SeverityMajor},
		{[]string{"full_outage", "degraded_performance"}, incidents.SeverityUnknown},
	}

	for _, test := range tests {
		incident := incidentio.Incident{}
		for _, status := range test.worst {
			incident.StatusSummaries = append(incident.StatusSummaries, incidentio.StatusSummary{WorstComponentStatus: status})
		}

		result := incidentio.FetchIncidentsHelper(incidentio.IncidentsReq{Incidents: []incidentio.Incident{incident}}, "")
		assert.Equal(t, test.expected, result[0].Severity, "statuses %q", test.worst)
	}
}

func TestFetchScheduledMaintenancesHelperWindow(t *testing.T) {
	// One maintenance can be split over several summaries, not always in order.
	raw := `{"incidents": [
		{"id": "split", "type": "maintenance", "published_at": "2026-11-01T00:00:00Z", "status_summaries": [
			{"start_at": "2026-12-01T12:00:42Z", "end_at": "2026-12-01T13:57:59Z"},
			{"start_at": "2026-12-01T12:00:00Z", "end_at": "2026-12-01T12:00:42Z"}
		]},
		{"id": "open", "type": "maintenance", "published_at": "2026-11-01T00:00:00Z", "status_summaries": [
			{"start_at": "2026-12-01T12:00:00Z", "end_at": "2026-12-01T12:00:42Z"},
			{"start_at": "2026-12-01T12:00:42Z"}
		]}
	]}`

	var req incidentio.IncidentsReq
	assert.NoError(t, json.Unmarshal([]byte(raw), &req))

	result := incidentio.FetchScheduledMaintenancesHelper(req, "")
	start := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	assert.Equal(t, start, result[0].StartsAt)
	assert.Equal(t, time.Date(2026, 12, 1, 13, 57, 59, 0, time.UTC), result[0].EndsAt)

	// an end that is not known yet falls back to two hours after the start
	assert.Equal(t, start, result[1].StartsAt)
	assert.Equal(t, start.Add(2*time.Hour), result[1].EndsAt)
}

func TestIncidentComponentsRecover(t *testing.T) {
	const body = `{"incidents": [{
		"id": "i", "type": "incident",
		"affected_components": [{"component_id": "once"}, {"component_id": "twice"}, {"component_id": "again"}, {"component_id": "unlisted"}],
		"component_impacts": [
			{"component_id": "once", "start_at": "2026-01-30T10:00:00Z", "end_at": "2026-01-30T11:00:00Z"},
			{"component_id": "twice", "start_at": "2026-01-30T12:00:00Z", "end_at": "2026-01-30T13:00:00Z"},
			{"component_id": "twice", "start_at": "2026-01-30T10:00:00Z", "end_at": "2026-01-30T11:00:00Z"},
			{"component_id": "again", "start_at": "2026-01-30T10:00:00Z", "end_at": "2026-01-30T11:00:00Z"},
			{"component_id": "again", "start_at": "2026-01-30T12:00:00Z"}
		]
	}]}`
	var req incidentio.IncidentsReq
	require.NoError(t, json.Unmarshal([]byte(body), &req))

	got := incidentio.FetchIncidentsHelper(req, "https://status.example.com")

	require.Len(t, got, 1)
	assert.Equal(t, map[string]time.Time{
		"once":  time.Date(2026, 1, 30, 11, 0, 0, 0, time.UTC),
		"twice": time.Date(2026, 1, 30, 13, 0, 0, 0, time.UTC),
	}, got[0].RecoveredAt)
}

func TestBackdatedIncidentsStartWithTheirImpact(t *testing.T) {
	const body = `{"incidents": [
		{"id": "backdated", "published_at": "2026-01-30T10:00:00Z", "status_summaries": [{"start_at": "2026-01-30T09:00:00Z"}, {"start_at": "2026-01-30T02:00:00Z"}],
			"updates": [{"id": "u", "published_at": "2026-01-30T10:00:00Z"}]},
		{"id": "impact later", "published_at": "2026-01-30T10:00:00Z", "status_summaries": [{"start_at": "2026-01-30T22:00:00Z"}]},
		{"id": "no summaries", "published_at": "2026-01-30T10:00:00Z"}
	]}`
	var req incidentio.IncidentsReq
	require.NoError(t, json.Unmarshal([]byte(body), &req))

	got := incidentio.FetchIncidentsHelper(req, "https://status.example.com")

	require.Len(t, got, 3)
	published := time.Date(2026, 1, 30, 10, 0, 0, 0, time.UTC)
	assert.Equal(t, time.Date(2026, 1, 30, 2, 0, 0, 0, time.UTC), got[0].ProviderCreatedAt)
	assert.Equal(t, published, got[0].Updates[0].StatusTime, "updates keep their own time")
	assert.Equal(t, published, got[1].ProviderCreatedAt)
	assert.Equal(t, published, got[2].ProviderCreatedAt)
}
