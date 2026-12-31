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
