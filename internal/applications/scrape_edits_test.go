package applications_test

// Tests of what a later scrape may change and alert. They need STATUSY_TEST_DATABASE_URL and TRUNCATE services.

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yash492/statusy/internal/adapter/collector/atlassian"
	"github.com/yash492/statusy/internal/adapter/pgx/componentgroupsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/componentsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/incidentcomponentsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/incidentsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/incidentupdatesdb"
	"github.com/yash492/statusy/internal/adapter/pgx/notificationsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/scheduledmaintenancesdb"
	"github.com/yash492/statusy/internal/adapter/pgx/scheduledmaintenanceupdatesdb"
	"github.com/yash492/statusy/internal/adapter/pgx/schedulemaintenancecomponentsdb"
	"github.com/yash492/statusy/internal/command"
	"github.com/yash492/statusy/internal/common/queue"
	"github.com/yash492/statusy/internal/domain/components"
	"github.com/yash492/statusy/internal/domain/incidents"
	"github.com/yash492/statusy/internal/domain/scheduledmaintenance"
	"github.com/yash492/statusy/internal/domain/services"
	"github.com/yash492/statusy/internal/domain/statuspage"
)

// atlassianPage answers like the Atlassian collector does for what it holds.
type atlassianPage struct {
	statuspage.StatusPageProvider
	id           uint
	incidents    []atlassian.Incident
	maintenances []atlassian.ScheduledMaintenance
}

func (p *atlassianPage) NewWithServiceID(id uint) statuspage.StatusPageProvider {
	p.id = id
	return p
}
func (p *atlassianPage) ID() uint                   { return p.id }
func (p *atlassianPage) Slug() services.ServiceSlug { return "s" }
func (p *atlassianPage) ScrapComponents() (components.AggregateComponents, error) {
	return components.AggregateComponents{}, nil
}
func (p *atlassianPage) ScrapIncidents() ([]incidents.Incident, error) {
	return atlassian.FetchIncidentsHelper(atlassian.IncidentReq{Incidents: p.incidents}), nil
}
func (p *atlassianPage) ScrapScheduledMaintenance() ([]scheduledmaintenance.ScheduledMaintenance, error) {
	return atlassian.FetchScheduledMaintenanceHelper(atlassian.ScheduledMaintenanceReq{ScheduledMaintenances: p.maintenances}), nil
}

// alertLog records the provider IDs of the updates queued for alerting.
type alertLog struct {
	queue.Queue
	e      *env
	queued []string
}

func (l *alertLog) SendBatch(ctx context.Context, _ queue.QueueName, payloads []json.RawMessage) ([]string, error) {
	for _, raw := range payloads {
		var alert queue.AlertPayload
		require.NoError(l.e.t, json.Unmarshal(raw, &alert))
		table := "incident_updates"
		if alert.EventType == queue.EventTypeMaintenanceUpdate {
			table = "scheduled_maintenance_updates"
		}
		var providerID string
		require.NoError(l.e.t, l.e.db.QueryRow(ctx, "SELECT provider_id FROM "+table+" WHERE id = $1", alert.EventID).Scan(&providerID))
		l.queued = append(l.queued, providerID)
	}
	return nil, nil
}

// scraper returns a function that scrapes the page once and tells which updates it queued.
func scraper(e *env, page *atlassianPage) func() []string {
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	lg := slog.New(slog.DiscardHandler)
	service := uint(e.insert("INSERT INTO services (name, slug) VALUES ('s', 's')"))
	alerts := &alertLog{e: e}
	cmd := command.NewScrapperCmd(
		map[string]statuspage.StatusPageProvider{"s": page},
		incidentsdb.NewPostgresIncidentRepository(lg, e.db, e.db),
		incidentupdatesdb.NewPostgresIncidentUpdatesRepository(lg, e.db, e.db),
		incidentcomponentsdb.NewPostgresIncidentComponentsRepository(lg, e.db, e.db),
		scheduledmaintenancesdb.NewPostgresScheduledMaintenanceRepository(lg, e.db, e.db),
		scheduledmaintenanceupdatesdb.NewPostgresScheduledMaintenanceUpdatesRepository(lg, e.db, e.db),
		schedulemaintenancecomponentsdb.NewPostgresScheduleMaintenanceComponentsRepository(lg, e.db, e.db),
		componentsdb.NewPostgresComponentRepository(lg, e.db, e.db),
		componentgroupsdb.NewPostgresComponentGroupsRepository(lg, e.db, e.db),
		alerts,
		lg,
	)
	return func() []string {
		alerts.queued = nil
		require.NoError(e.t, cmd.Execute(e.t.Context(), command.ScrapperParams{Services: []services.ServiceResult{{ID: service, Slug: "s"}}}))
		return alerts.queued
	}
}

func TestBackdatedUpdatesAlertByWhenTheyWerePosted(t *testing.T) {
	e := newEnv(t)
	now := time.Now().UTC().Truncate(time.Second)
	twoDaysAgo, lastMonth := now.Add(-48*time.Hour), now.Add(-720*time.Hour)
	updates := func(prefix string) []atlassian.IncidentUpdate {
		return []atlassian.IncidentUpdate{
			{ID: prefix + "old", Status: "investigating", CreatedAt: lastMonth, DisplayAt: lastMonth},
			{ID: prefix + "backdated", Status: "resolved", CreatedAt: now, DisplayAt: twoDaysAgo},
		}
	}
	scrape := scraper(e, &atlassianPage{
		incidents:    []atlassian.Incident{{ID: "i", CreatedAt: lastMonth, IncidentUpdates: updates("i-")}},
		maintenances: []atlassian.ScheduledMaintenance{{ID: "m", CreatedAt: lastMonth, IncidentUpdates: updates("m-")}},
	})

	assert.ElementsMatch(t, []string{"i-backdated", "m-backdated"}, scrape())
	assert.Empty(t, scrape())

	for _, table := range []string{"incident_updates", "scheduled_maintenance_updates"} {
		var shown time.Time
		require.NoError(t, e.db.QueryRow(t.Context(), "SELECT status_time FROM "+table+" WHERE provider_id LIKE '%backdated'").Scan(&shown))
		assert.WithinDuration(t, twoDaysAgo, shown, 0, table)
	}
}

func TestEditedUpdatesAreStoredWithoutAlertingAgain(t *testing.T) {
	e := newEnv(t)
	now := time.Now().UTC().Truncate(time.Second)
	hourAgo := now.Add(-time.Hour)
	updates := func(prefix string) []atlassian.IncidentUpdate {
		return []atlassian.IncidentUpdate{
			{ID: prefix + "kept", Body: "kept", Status: "investigating", CreatedAt: now},
			{ID: prefix + "edited", Body: "typo", Status: "monitoring", CreatedAt: hourAgo},
		}
	}
	page := &atlassianPage{
		incidents:    []atlassian.Incident{{ID: "i", IncidentUpdates: updates("i-")}},
		maintenances: []atlassian.ScheduledMaintenance{{ID: "m", IncidentUpdates: updates("m-")}},
	}
	scrape := scraper(e, page)
	assert.Len(t, scrape(), 4)

	tables := []string{"incident_updates", "scheduled_maintenance_updates"}
	// xmin changes when a row is written, and the sequence when an ID is used up.
	written := func(table string) (row string) {
		require.NoError(t, e.db.QueryRow(t.Context(), "SELECT concat_ws(' ', xmin, (SELECT last_value FROM "+table+"_id_seq)) FROM "+table+" WHERE provider_id LIKE '%kept'").Scan(&row))
		return row
	}
	kept := map[string]string{}
	for _, table := range tables {
		kept[table] = written(table)
	}

	for _, list := range [][]atlassian.IncidentUpdate{page.incidents[0].IncidentUpdates, page.maintenances[0].IncidentUpdates} {
		list[0].DisplayAt = now // the same time as before
		list[1].Body, list[1].Status, list[1].DisplayAt = "fixed", "completed", now.Add(-2*time.Hour)
	}
	assert.Empty(t, scrape())

	for _, table := range tables {
		var body, providerStatus, status string
		var shown time.Time
		require.NoError(t, e.db.QueryRow(t.Context(), "SELECT description, provider_status, status, status_time FROM "+table+" WHERE provider_id LIKE '%edited'").Scan(&body, &providerStatus, &status, &shown))
		assert.Equal(t, "fixed", body, table)
		assert.Equal(t, "completed", providerStatus, table)
		assert.NotEqual(t, "monitoring", status, table)
		assert.WithinDuration(t, now.Add(-2*time.Hour), shown, 0, table)
		assert.Equal(t, kept[table], written(table), "an unchanged update must not be written")
	}

	var start time.Time
	require.NoError(t, e.db.QueryRow(t.Context(), "SELECT provider_created_at FROM incidents WHERE provider_id = 'i'").Scan(&start))
	assert.WithinDuration(t, now.Add(-2*time.Hour), start, 0, "the start of a stored incident is corrected")
}

func TestAlertsCarryTheTimeTheCompanyGaveTheUpdate(t *testing.T) {
	e := newEnv(t)
	now := time.Now().UTC().Truncate(time.Second)
	given := now.Add(-50 * time.Minute)
	updates := []atlassian.IncidentUpdate{{ID: "u", Status: "investigating", CreatedAt: given}}
	scraper(e, &atlassianPage{
		incidents:    []atlassian.Incident{{ID: "i", CreatedAt: given, IncidentUpdates: updates}},
		maintenances: []atlassian.ScheduledMaintenance{{ID: "m", CreatedAt: given, IncidentUpdates: updates}},
	})()
	repo := notificationsdb.NewPostgresNotificationsRepository(slog.New(slog.DiscardHandler), e.db, e.db)
	updateID := func(table string) uint {
		var id uint
		require.NoError(t, e.db.QueryRow(t.Context(), "SELECT id FROM "+table).Scan(&id))
		return id
	}

	incident, err := repo.GetIncidentNotificationDetails(t.Context(), updateID("incident_updates"))
	require.NoError(t, err)
	assert.WithinDuration(t, given, incident.UpdatedAt, 0)

	maintenance, err := repo.GetMaintenanceNotificationDetails(t.Context(), updateID("scheduled_maintenance_updates"))
	require.NoError(t, err)
	assert.WithinDuration(t, given, maintenance.UpdatedAt, 0)
}

// A provider ID is chosen by the page, so it must not reach what another service stored.
func TestOneServiceCannotRewriteAnother(t *testing.T) {
	e := newEnv(t)
	now := time.Now().UTC().Truncate(time.Second)
	page := &atlassianPage{}
	scrape := scraper(e, page)
	incident := func(name, body, updateID string) []atlassian.Incident {
		return []atlassian.Incident{{ID: "shared", Name: name, CreatedAt: now, IncidentUpdates: []atlassian.IncidentUpdate{
			{ID: updateID, Body: body, Status: "investigating", CreatedAt: now},
		}}}
	}
	page.incidents = incident("first", "from the first", "update")
	scrape()
	var first int
	require.NoError(t, e.db.QueryRow(t.Context(), "SELECT id FROM incidents").Scan(&first))

	e.exec("UPDATE incidents SET service_id = $1", e.insert("INSERT INTO services (name, slug) VALUES ('other', 'other')"))
	page.incidents = incident("second", "from the second", "update")
	assert.Equal(t, []string{"update"}, scrape())

	var title, description string
	require.NoError(t, e.db.QueryRow(t.Context(),
		"SELECT i.title, u.description FROM incidents i JOIN incident_updates u ON u.incident_id = i.id WHERE i.id = $1", first,
	).Scan(&title, &description))
	assert.Equal(t, "first", title)
	assert.Equal(t, "from the first", description)
}
