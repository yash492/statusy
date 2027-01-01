package applications_test

// HTTP-level tests of the view screens. Like the auth tests they need
// STATUSY_TEST_DATABASE_URL, and they also TRUNCATE services.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yash492/statusy/internal/adapter/pgx/incidentcomponentsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/notificationsdb"
	"github.com/yash492/statusy/internal/domain/incidents"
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
	assert.EqualValues(t, 90, services[0]["uptime_days"])

	status := admin.expect(200, "GET", fmt.Sprintf("/api/views/v1/services/%d/status", alpha), nil).json(t)
	assert.Equal(t, "down", status["status"])
	assert.InDelta(t, services[0]["uptime_90d"], status["uptime_90d"], 0.01)
	assert.EqualValues(t, 90, status["uptime_days"])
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

func TestRecoveredComponentsEndAnIncidentForTheirViews(t *testing.T) {
	e := newEnv(t)
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	admin := e.setup()
	now := time.Now().UTC().Truncate(time.Second)
	started, recovered := now.Add(-20*24*time.Hour), now.Add(-10*24*time.Hour)

	service := e.insert("INSERT INTO services (name, slug, created_at) VALUES ('aws', 'aws', $1)", now.Add(-200*24*time.Hour))
	incident := e.insert("INSERT INTO incidents (title, link, service_id, provider_id, provider_created_at) VALUES ('region', 'https://x', $1, 'region', $2)", service, started)
	e.exec("INSERT INTO incident_updates (incident_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'd', '3', 'investigating', $2, 'u')", incident, started)

	view := func(name string, recoveredAt any) {
		component := e.insert("INSERT INTO components (name, service_id, provider_id) VALUES ($1, $2, $1)", name, service)
		e.exec("INSERT INTO incident_components (incident_id, component_id, recovered_at) VALUES ($1, $2, $3)", incident, component, recoveredAt)
		id := e.insert("INSERT INTO views (name, public_id) VALUES ($1, $1)", name)
		row := e.insert("INSERT INTO view_services (view_id, service_id, include_all_components) VALUES ($1, $2, false)", id, service)
		e.exec("INSERT INTO view_service_components (view_service_id, component_id) VALUES ($1, $2)", row, component)
		e.exec("INSERT INTO view_notifications (view_id, type, name, config) VALUES ($1, 'webhook', $2, '{}')", id, name)
	}
	view("cloudfront", recovered)
	view("ec2", nil)

	// Scraping again keeps when a recovery was first seen, and clears it if the component is hit again.
	saver := incidentcomponentsdb.NewPostgresIncidentComponentsRepository(slog.New(slog.DiscardHandler), e.db, e.db)
	for _, tt := range []struct{ scraped, want *time.Time }{{&now, &recovered}, {nil, nil}, {&recovered, &recovered}} {
		saved, err := saver.SaveAll(t.Context(), []incidents.IncidentComponentParams{{IncidentID: uint(incident), ComponentID: 1, RecoveredAt: tt.scraped}})
		require.NoError(t, err)
		require.Len(t, saved, 1)
		var got *time.Time
		require.NoError(t, e.db.QueryRow(t.Context(), "SELECT recovered_at FROM incident_components WHERE incident_id = $1 AND component_id = 1", incident).Scan(&got))
		assert.True(t, (got == nil) == (tt.want == nil) && (got == nil || got.Equal(*tt.want)), "%v", got)
	}

	// Views hear of the first update since their components recovered, and no later one before the resolution.
	repo := notificationsdb.NewPostgresNotificationsRepository(slog.New(slog.DiscardHandler), e.db, e.db)
	for i, want := range []int{2, 2, 1} {
		update := e.insert("INSERT INTO incident_updates (incident_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'd', '3', 'investigating', $2, $3)",
			incident, recovered.Add(time.Duration(2*i-1)*time.Hour), fmt.Sprintf("after-%d", i))
		configs, err := repo.GetNotificationConfigsForIncidentUpdate(t.Context(), uint(update))
		require.NoError(t, err)
		assert.Len(t, configs, want, "update %d", i)
		details, err := repo.GetIncidentNotificationDetails(t.Context(), uint(update))
		require.NoError(t, err)
		assert.Len(t, details.Components, want, "update %d", i)
	}

	// The resolution reaches them however long ago their components recovered.
	resolved := e.insert("INSERT INTO incident_updates (incident_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'd', '0', 'resolved', $2, 'resolved')",
		incident, recovered.Add(10*time.Hour))
	configs, err := repo.GetNotificationConfigsForIncidentUpdate(t.Context(), uint(resolved))
	require.NoError(t, err)
	assert.Len(t, configs, 2)
	details, err := repo.GetIncidentNotificationDetails(t.Context(), uint(resolved))
	require.NoError(t, err)
	assert.Len(t, details.Components, 2)

	detail := admin.expect(200, "GET", fmt.Sprintf("/api/incidents/%d", incident), nil).json(t)
	for _, c := range list(detail["components"]) {
		assert.Equal(t, c["name"] == "cloudfront", c["recovered"], c["name"])
	}

	for name, want := range map[string]struct {
		status string
		active int
	}{"cloudfront": {"up", 0}, "ec2": {"down", 1}} {
		overview := admin.expect(200, "GET", "/api/views/"+name+"/overview", nil).json(t)
		assert.Len(t, list(overview["active_incidents"]), want.active, name)
		assert.EqualValues(t, want.active, overview["down_count"], name)
		services := list(admin.expect(200, "GET", "/api/views/"+name+"/view-services", nil).json(t)["services"])
		assert.Equal(t, want.status, services[0]["status"], name)
		status := admin.expect(200, "GET", fmt.Sprintf("/api/views/%s/services/%d/status", name, service), nil).json(t)
		assert.Equal(t, want.status, status["status"], name)
		days := list(status["days"])
		assert.Equal(t, "down", days[len(days)-1-20]["status"], name)
		assert.Equal(t, []map[string]any{{"id": float64(incident), "title": "region"}}, list(days[len(days)-1-20]["incidents"]), name)
		assert.Equal(t, "up", days[len(days)-1-15]["status"], name)
		assert.Empty(t, days[len(days)-1-15]["incidents"], name)
	}
}

func TestIncidentSeverityWeighsStatusAndUptime(t *testing.T) {
	e := newEnv(t)
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	admin := e.setup()
	now := time.Now().UTC().Truncate(time.Second)

	service := e.insert("INSERT INTO services (name, slug, created_at) VALUES ('aws', 'aws', $1)", now.Add(-200*24*time.Hour))
	var groups, components []int
	for i := range 4 {
		group := e.insert("INSERT INTO component_groups (name, service_id, provider_id) VALUES ($1, $2, $1)", fmt.Sprintf("r%d", i), service)
		groups = append(groups, group)
		components = append(components, e.insert("INSERT INTO components (name, service_id, component_group_id, provider_id) VALUES ($1, $2, $3, $1)", fmt.Sprintf("ec2-r%d", i), service, group))
	}
	incident := func(name, severity string, component int) {
		id := e.insert("INSERT INTO incidents (title, link, service_id, provider_id, provider_created_at, severity) VALUES ($1, 'https://x', $2, $1, $3, $4)", name, service, now.Add(-300*24*time.Hour), severity)
		e.exec("INSERT INTO incident_updates (incident_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'd', '3', 'investigating', $2, $3)", id, now, name)
		e.exec("INSERT INTO incident_components (incident_id, component_id) VALUES ($1, $2)", id, component)
	}
	incident("outage", "major", components[0])
	incident("slow", "minor", components[1])

	view := func(name string, all bool, group, component int) {
		id := e.insert("INSERT INTO views (name, public_id) VALUES ($1, $1)", name)
		row := e.insert("INSERT INTO view_services (view_id, service_id, include_all_components) VALUES ($1, $2, $3)", id, service, all)
		if group != 0 {
			e.exec("INSERT INTO view_service_component_groups (view_service_id, component_group_id) VALUES ($1, $2)", row, group)
		}
		if component != 0 {
			e.exec("INSERT INTO view_service_components (view_service_id, component_id) VALUES ($1, $2)", row, component)
		}
	}
	view("all", true, 0, 0)
	view("hit region", false, groups[0], 0)
	view("hit component", false, 0, components[0])
	view("hit and quiet", false, groups[0], components[2])
	view("slow region", false, groups[1], 0)
	view("quiet", false, groups[3], 0)

	for name, want := range map[string]struct {
		status string
		uptime float64
	}{
		"all": {"partial", 75}, "hit region": {"down", 0}, "hit component": {"down", 0},
		"hit and quiet": {"partial", 50}, "slow region": {"partial", 100}, "quiet": {"up", 100},
	} {
		path := "/api/views/" + strings.ReplaceAll(name, " ", "%20")
		overview := admin.expect(200, "GET", path+"/overview", nil).json(t)
		assert.EqualValues(t, 1, overview[want.status+"_count"], name)
		assert.EqualValues(t, 1, overview["total_count"], name)
		for _, i := range list(overview["active_incidents"]) {
			assert.Equal(t, want.status, i["service_status"], name)
		}
		page := admin.expect(200, "GET", path+"/view-services", nil).json(t)
		assert.EqualValues(t, 1, page[want.status+"_count"], name)
		row := list(page["services"])[0]
		assert.Equal(t, want.status, row["status"], name)
		assert.InDelta(t, want.uptime, row["uptime_90d"], 0.01, name)
		status := admin.expect(200, "GET", fmt.Sprintf("%s/services/%d/status", path, service), nil).json(t)
		assert.Equal(t, want.status, status["status"], name)
		assert.Equal(t, "up", list(status["days"])[89]["status"], name)
		none := admin.expect(200, "GET", path+"/view-services?search=nope", nil).json(t)
		assert.EqualValues(t, 0, none["total_count"], name)
	}
}

func TestIncidentsWithEveryComponentRecoveredStillWeighTheirGroups(t *testing.T) {
	e := newEnv(t)
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	admin := e.setup()
	now := time.Now().UTC().Truncate(time.Second)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	const day = 24 * time.Hour

	service := e.insert("INSERT INTO services (name, slug, created_at) VALUES ('s', 's', $1)", ago(200*day))
	var components []int
	for i := range 4 {
		group := e.insert("INSERT INTO component_groups (name, service_id, provider_id) VALUES ($1, $2, $1)", fmt.Sprintf("g%d", i), service)
		components = append(components, e.insert("INSERT INTO components (name, service_id, component_group_id, provider_id) VALUES ($1, $2, $3, $1)", fmt.Sprintf("c%d", i), service, group))
	}
	incident := func(name string, resolved bool, started, recovered time.Time) int {
		id := e.insert("INSERT INTO incidents (title, link, service_id, provider_id, provider_created_at, severity, is_resolved) VALUES ($1::text, 'x', $2, $1::text, $3, 'major', $4)", name, service, started, resolved)
		e.exec("INSERT INTO incident_components (incident_id, component_id, recovered_at) VALUES ($1, $2, $3)", id, components[0], recovered)
		return id
	}
	past := incident("past", true, ago(20*day), ago(11*day))
	e.exec("INSERT INTO incident_updates (incident_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'd', 's', 'resolved', $2, 'past')", past, ago(10*day))
	incident("open", false, ago(time.Hour), ago(time.Minute))

	view := e.insert("INSERT INTO views (name, public_id) VALUES ('all', 'all')")
	e.exec("INSERT INTO view_services (view_id, service_id, include_all_components) VALUES ($1, $2, true)", view, service)

	status := admin.expect(200, "GET", fmt.Sprintf("/api/views/all/services/%d/status", service), nil).json(t)
	assert.Equal(t, "partial", status["status"], "open")
	assert.Equal(t, "partial", list(status["days"])[89-20]["status"], "resolved")
}

func TestUpdatesAtTheSameTimeListAnEventOnce(t *testing.T) {
	e := newEnv(t)
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	admin := e.setup()
	service := e.insert("INSERT INTO services (name, slug) VALUES ('aws', 'aws')")
	incident := e.insert("INSERT INTO incidents (title, link, service_id, provider_id, provider_created_at, is_resolved) VALUES ('i', 'x', $1, 'i', now(), true)", service)
	maintenance := e.insert("INSERT INTO scheduled_maintenances (title, link, service_id, provider_id, starts_at, ends_at, provider_created_at) VALUES ('m', 'x', $1, 'm', now(), now(), now())", service)
	for i, status := range []string{"investigating", "resolved"} {
		e.exec("INSERT INTO incident_updates (incident_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'd', 's', $2, '2026-01-01', $3)", incident, status, fmt.Sprint(i))
		e.exec("INSERT INTO scheduled_maintenance_updates (scheduled_maintenance_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'd', 's', $2, '2026-01-01', $3)", maintenance, status, fmt.Sprint(i))
	}
	for path, key := range map[string]string{"incidents": "incidents", "schedule-maintenances": "scheduled_maintenances"} {
		body := admin.expect(200, "GET", "/api/statuspages/aws/"+path, nil).json(t)
		assert.EqualValues(t, 1, body["total_count"], path)
		rows := list(body[key])
		require.Len(t, rows, 1, path)
		assert.Equal(t, "resolved", rows[0]["status"], path)
	}
}

func TestMaintenancesAreCurrentUntilCompleted(t *testing.T) {
	e := newEnv(t)
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	admin := e.setup()
	now := time.Now().UTC().Truncate(time.Second)
	service := e.insert("INSERT INTO services (name, slug) VALUES ('s', 's')")
	view := e.insert("INSERT INTO views (name, public_id) VALUES ('v', 'v1')")
	e.exec("INSERT INTO view_services (view_id, service_id, include_all_components) VALUES ($1, $2, true)", view, service)

	maintenance := func(status string, start, end time.Duration) int {
		id := e.insert("INSERT INTO scheduled_maintenances (title, link, service_id, provider_id, starts_at, ends_at, provider_created_at) VALUES ($1, 'x', $2, $1, $3, $4, $3)",
			fmt.Sprintf("%s %s", status, start), service, now.Add(start), now.Add(end))
		e.exec("INSERT INTO scheduled_maintenance_updates (scheduled_maintenance_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'd', 's', $2, $3, $4)", id, status, now, fmt.Sprint(id))
		return id
	}
	// The completed one starts first, so it would win if it still counted.
	maintenance("completed", -4*time.Hour, 24*time.Hour)
	running := maintenance("in_progress", -3*time.Hour, -time.Hour)
	verifying := maintenance("verifying", -2*time.Hour, -time.Hour)
	maintenance("scheduled", -2*time.Hour, -time.Hour)
	planned := maintenance("scheduled", time.Hour, 2*time.Hour)

	var ids []int
	for _, m := range list(admin.expect(200, "GET", "/api/views/v1/overview", nil).json(t)["upcoming_maintenances"]) {
		ids = append(ids, int(m["id"].(float64)))
	}
	assert.Equal(t, []int{running, verifying, planned}, ids)
	services := list(admin.expect(200, "GET", "/api/views/v1/view-services", nil).json(t)["services"])
	assert.EqualValues(t, running, services[0]["upcoming_maintenance_id"])
}

func TestServiceWithNothingStoredHasNoData(t *testing.T) {
	e := newEnv(t)
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	admin := e.setup()
	view := e.insert("INSERT INTO views (name, public_id) VALUES ('v', 'v1')")
	service := func(slug string) int {
		id := e.insert("INSERT INTO services (name, slug) VALUES ($1, $1)", slug)
		// The view's filters play no part in whether there is data.
		e.exec("INSERT INTO view_services (view_id, service_id, include_all_components, monitor_incidents, monitor_scheduled_maintenances) VALUES ($1, $2, false, false, false)", view, id)
		return id
	}
	unread := service("unread")
	components, incident, maintenance := service("components"), service("incident"), service("maintenance")
	e.exec("INSERT INTO components (name, service_id, provider_id) VALUES ('c', $1, 'c')", components)
	e.exec("INSERT INTO incidents (title, link, service_id, provider_id, provider_created_at, is_resolved) VALUES ('i', 'x', $1, 'i', now(), true)", incident)
	e.exec("INSERT INTO scheduled_maintenances (title, link, service_id, provider_id, starts_at, ends_at, provider_created_at) VALUES ('m', 'x', $1, 'm', now(), now(), now())", maintenance)

	overview := admin.expect(200, "GET", "/api/views/v1/overview", nil).json(t)
	assert.EqualValues(t, 4, overview["total_count"])
	assert.EqualValues(t, 3, overview["up_count"])
	page := admin.expect(200, "GET", "/api/views/v1/view-services", nil).json(t)
	assert.EqualValues(t, 3, page["up_count"])
	for _, row := range list(page["services"]) {
		want := "up"
		if row["slug"] == "unread" {
			want = "no_data"
		}
		assert.Equal(t, want, row["status"], row["slug"])
	}
	status := admin.expect(200, "GET", fmt.Sprintf("/api/views/v1/services/%d/status", unread), nil).json(t)
	assert.Equal(t, "no_data", status["status"])
	for _, d := range list(status["days"]) {
		assert.Equal(t, "no_data", d["status"], d["date"])
	}
}
