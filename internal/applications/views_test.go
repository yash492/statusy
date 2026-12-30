package applications_test

// HTTP-level tests of the view screens. Like the auth tests they need
// STATUSY_TEST_DATABASE_URL, and they also TRUNCATE services.

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	_, err := e.db.Exec(context.Background(), sql, args...)
	require.NoError(e.t, err)
}

func (e *env) insert(sql string, args ...any) int {
	e.t.Helper()
	var id int
	require.NoError(e.t, e.db.QueryRow(context.Background(), sql+" RETURNING id", args...).Scan(&id))
	return id
}

func list(v any) []map[string]any {
	var result []map[string]any
	for _, item := range v.([]any) {
		result = append(result, item.(map[string]any))
	}
	return result
}

func TestViewScreens(t *testing.T) {
	e := newEnv(t)
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	admin := e.setup()
	now := time.Now().UTC().Truncate(time.Second)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	const day = 24 * time.Hour

	service := func(slug string) int {
		return e.insert("INSERT INTO services (name, slug, created_at) VALUES ($1, $1, $2)", slug, ago(200*day))
	}
	alpha, beta, outside := service("alpha"), service("beta"), service("outside")
	group := e.insert("INSERT INTO component_groups (name, service_id, provider_id) VALUES ('Core', $1, 'g')", alpha)
	component := func(name string, groupID any) int {
		return e.insert("INSERT INTO components (name, service_id, component_group_id, provider_id) VALUES ($1, $2, $3, $1)", name, alpha, groupID)
	}
	watched, ignored := component("watched", group), component("ignored", nil)

	view := e.insert("INSERT INTO views (name, public_id) VALUES ('v', 'v1')")
	alphaRow := e.insert("INSERT INTO view_services (view_id, service_id, include_all_components) VALUES ($1, $2, false)", view, alpha)
	e.exec("INSERT INTO view_service_component_groups (view_service_id, component_group_id) VALUES ($1, $2)", alphaRow, group)
	e.exec("INSERT INTO view_services (view_id, service_id, include_all_components, monitor_incidents, monitor_scheduled_maintenances) VALUES ($1, $2, true, false, false)", view, beta)

	type update struct {
		status string
		at     time.Time
	}
	incident := func(serviceID int, title string, componentID int, resolved bool, updates ...update) int {
		id := e.insert("INSERT INTO incidents (title, link, service_id, provider_id, provider_created_at, is_resolved) VALUES ($1, 'https://x/i', $2, $1, $3, $4)",
			title, serviceID, updates[0].at, resolved)
		for i, u := range updates {
			e.exec("INSERT INTO incident_updates (incident_id, description, provider_status, status, status_time, provider_id) VALUES ($1, $2, $3, $3, $4, $5)",
				id, fmt.Sprintf("update %d", i), u.status, u.at, fmt.Sprintf("%s-%d", title, i))
		}
		if componentID != 0 {
			e.exec("INSERT INTO incident_components (incident_id, component_id) VALUES ($1, $2)", id, componentID)
		}
		return id
	}
	resolvedAt := ago(10*day - time.Hour)
	past := incident(alpha, "past", watched, true,
		update{"investigating", ago(10 * day)}, update{"resolved", resolvedAt}, update{"postmortem", ago(8 * day)})
	open := incident(alpha, "open", watched, false, update{"investigating", ago(time.Hour)})
	incident(alpha, "filtered", ignored, false, update{"investigating", ago(time.Minute)})
	incident(beta, "unmonitored", 0, false, update{"investigating", ago(time.Hour)})
	incident(outside, "outside", 0, false, update{"investigating", ago(time.Hour)})

	maintenance := func(serviceID int, title string, start, end time.Time) int {
		id := e.insert("INSERT INTO scheduled_maintenances (title, link, service_id, provider_id, starts_at, ends_at, provider_created_at) VALUES ($1, 'https://x/m', $2, $1, $3, $4, $3)",
			title, serviceID, start, end)
		e.exec("INSERT INTO scheduled_maintenance_updates (scheduled_maintenance_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'd', 'scheduled', 'scheduled', $2, $3)", id, now, title)
		return id
	}
	later := maintenance(alpha, "later", now.Add(2*day), now.Add(3*day))
	running := maintenance(alpha, "running", ago(time.Hour), now.Add(time.Hour))
	maintenance(alpha, "too far", now.Add(15*day), now.Add(16*day))
	maintenance(alpha, "over", ago(2*day), ago(day))
	maintenance(beta, "unmonitored m", now.Add(day), now.Add(2*day))

	overview := admin.expect(200, "GET", "/api/views/v1/overview", nil).json(t)
	assert.EqualValues(t, 2, overview["total_count"])
	assert.EqualValues(t, 1, overview["up_count"])
	assert.EqualValues(t, 1, overview["down_count"])
	active := list(overview["active_incidents"])
	require.Len(t, active, 1)
	assert.EqualValues(t, open, active[0]["id"])
	assert.Equal(t, "investigating", active[0]["status"])
	assert.Equal(t, "alpha", active[0]["service"].(map[string]any)["slug"])
	upcoming := list(overview["upcoming_maintenances"])
	require.Len(t, upcoming, 2)
	assert.EqualValues(t, running, upcoming[0]["id"])
	assert.EqualValues(t, later, upcoming[1]["id"])

	services := list(admin.expect(200, "GET", "/api/views/v1/view-services", nil).json(t)["services"])
	require.Len(t, services, 2)
	assert.EqualValues(t, open, services[0]["last_incident_id"])
	assert.EqualValues(t, running, services[0]["upcoming_maintenance_id"])
	assert.NotEmpty(t, services[0]["last_incident_started_at"])
	assert.Less(t, services[0]["uptime_90d"].(float64), 100.0)
	assert.EqualValues(t, 100, services[1]["uptime_90d"])

	status := admin.expect(200, "GET", fmt.Sprintf("/api/views/v1/services/%d/status", alpha), nil).json(t)
	assert.Equal(t, "down", status["status"])
	assert.InDelta(t, services[0]["uptime_90d"], status["uptime_90d"], 0.01)
	days := list(status["days"])
	require.Len(t, days, 90)
	dayStatus := map[any]any{}
	for _, d := range days {
		dayStatus[d["date"]] = d["status"]
	}
	assert.Equal(t, "down", dayStatus[ago(10*day).Format(time.DateOnly)])
	assert.Equal(t, "up", dayStatus[ago(9*day).Format(time.DateOnly)], "the postmortem must not extend the incident")
	admin.expect(404, "GET", fmt.Sprintf("/api/views/v1/services/%d/status", outside), nil)
	admin.expect(404, "GET", "/api/views/nope/overview", nil)

	history := list(admin.expect(200, "GET", "/api/statuspages/alpha/incidents", nil).json(t)["incidents"])
	require.Len(t, history, 3)
	for _, i := range history {
		if int(i["id"].(float64)) == past {
			got, err := time.Parse(time.RFC3339, i["resolved_at"].(string))
			require.NoError(t, err)
			assert.True(t, got.Equal(resolvedAt), got)
		} else {
			assert.NotContains(t, i, "resolved_at")
		}
	}

	detail := admin.expect(200, "GET", fmt.Sprintf("/api/incidents/%d", past), nil).json(t)
	assert.Equal(t, "postmortem", detail["status"])
	assert.NotEmpty(t, detail["resolved_at"])
	assert.NotContains(t, detail, "impact")
	assert.Equal(t, "update 2", list(detail["updates"])[0]["description"])
	components := list(detail["components"])
	require.Len(t, components, 1)
	assert.Equal(t, "Core", components[0]["group_name"])

	m := admin.expect(200, "GET", fmt.Sprintf("/api/scheduled-maintenances/%d", later), nil).json(t)
	assert.Equal(t, "scheduled", m["status"])
	assert.Equal(t, "https://x/m", m["scheduled_maintenance_url"])
	assert.Equal(t, []any{}, m["components"])
	assert.NotContains(t, m, "resolved_at")

	for _, id := range []string{"999999", "99999999999", "-1"} {
		admin.expect(404, "GET", "/api/incidents/"+id, nil)
		admin.expect(404, "GET", "/api/scheduled-maintenances/"+id, nil)
		admin.expect(404, "GET", "/api/views/v1/services/"+id+"/status", nil)
	}
}

func TestEveryViewAndServiceIsListed(t *testing.T) {
	e := newEnv(t)
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	admin := e.setup()

	var publicID string
	for i := range 12 {
		e.exec("INSERT INTO services (name, slug) VALUES ($1, $1)", fmt.Sprintf("service-%02d", i))
		body := map[string]any{"name": fmt.Sprintf("view %02d", i), "description": ""}
		publicID = admin.expect(200, "POST", "/api/views", body).json(t)["public_id"].(string)
	}
	admin.expect(400, "POST", "/api/views", map[string]any{"name": "  ", "description": ""})

	listed := admin.expect(200, "GET", "/api/views", nil).json(t)
	assert.Len(t, listed["views"], int(listed["total_count"].(float64)))
	assert.GreaterOrEqual(t, len(list(listed["views"])), 12)

	var services []map[string]any
	res := admin.expect(200, "GET", "/api/views/"+publicID+"/unconfigured-services", nil)
	require.NoError(t, json.Unmarshal([]byte(res.body), &services))
	assert.Len(t, services, 12)
}
