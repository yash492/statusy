package applications_test

// Tests of saving a scrape. They need STATUSY_TEST_DATABASE_URL and TRUNCATE services.

import (
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yash492/statusy/internal/adapter/pgx/componentgroupsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/componentsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/incidentcomponentsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/incidentsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/incidentupdatesdb"
	"github.com/yash492/statusy/internal/adapter/pgx/notificationsdb"
	"github.com/yash492/statusy/internal/adapter/pgx/scheduledmaintenancesdb"
	"github.com/yash492/statusy/internal/adapter/pgx/scheduledmaintenanceupdatesdb"
	"github.com/yash492/statusy/internal/adapter/pgx/schedulemaintenancecomponentsdb"
	"github.com/yash492/statusy/internal/common/nullable"
	"github.com/yash492/statusy/internal/domain/components"
	"github.com/yash492/statusy/internal/domain/incidents"
	"github.com/yash492/statusy/internal/domain/scheduledmaintenance"
)

func TestSavingAScrapeAgainUsesNoIDs(t *testing.T) {
	e := newEnv(t)
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	ctx, lg := t.Context(), slog.New(slog.DiscardHandler)
	service := uint(e.insert("INSERT INTO services (name, slug) VALUES ('s', 's')"))
	now := time.Now().UTC().Truncate(time.Second)

	save := func(suffix string) (ids []uint, newUpdates int) {
		groups, err := componentgroupsdb.NewPostgresComponentGroupsRepository(lg, e.db, e.db).SaveAll(ctx, []components.GroupParams{{Name: "g" + suffix, ProviderID: "g", ServiceID: service}})
		require.NoError(t, err)
		require.Len(t, groups, 1)
		assert.Equal(t, "g"+suffix, groups[0].Name)
		comps, err := componentsdb.NewPostgresComponentRepository(lg, e.db, e.db).SaveAll(ctx, []components.ComponentParams{
			{Name: "grouped" + suffix, ProviderID: "c1", ServiceID: service, ComponentGroupID: nullable.SetValue(groups[0].ID, true)},
			{Name: "alone" + suffix, ProviderID: "c2", ServiceID: service},
		})
		require.NoError(t, err)
		require.Len(t, comps, 2)
		assert.Equal(t, "grouped"+suffix, comps[0].Name)
		_, grouped := comps[1].ComponentGroupID.Get()
		assert.False(t, grouped)

		found, err := incidentsdb.NewPostgresIncidentRepository(lg, e.db, e.db).SaveAll(ctx, []incidents.IncidentParams{{Title: "i" + suffix, ProviderID: "i", ServiceID: service, ProviderCreatedAt: now, ComponentsUnmatched: suffix != ""}})
		require.NoError(t, err)
		require.Len(t, found, 1)
		var unmatched bool
		require.NoError(t, e.db.QueryRow(ctx, "SELECT components_unmatched FROM incidents WHERE id = $1", found[0].ID).Scan(&unmatched))
		assert.Equal(t, suffix != "", unmatched)
		assert.Equal(t, "i"+suffix, found[0].Title)
		updates, err := incidentupdatesdb.NewPostgresIncidentUpdatesRepository(lg, e.db, e.db).SaveAll(ctx, []incidents.IncidentUpdateParams{{IncidentID: found[0].ID, ProviderID: "u", Status: "investigating", StatusTime: now}})
		require.NoError(t, err)
		_, err = incidentcomponentsdb.NewPostgresIncidentComponentsRepository(lg, e.db, e.db).SaveAll(ctx, []incidents.IncidentComponentParams{{IncidentID: found[0].ID, ComponentID: comps[0].ID}})
		require.NoError(t, err)

		planned, err := scheduledmaintenancesdb.NewPostgresScheduledMaintenanceRepository(lg, e.db, e.db).SaveAll(ctx, []scheduledmaintenance.ScheduledMaintenanceParams{{Title: "m" + suffix, ProviderID: "m", ServiceID: service, StartsAt: now, EndsAt: now, ProviderCreatedAt: now}})
		require.NoError(t, err)
		require.Len(t, planned, 1)
		assert.Equal(t, "m"+suffix, planned[0].Title)
		plannedUpdates, err := scheduledmaintenanceupdatesdb.NewPostgresScheduledMaintenanceUpdatesRepository(lg, e.db, e.db).SaveAll(ctx, []scheduledmaintenance.ScheduledMaintenanceUpdateParams{{ScheduledMaintenanceID: planned[0].ID, ProviderID: "u", Status: "scheduled", StatusTime: now}})
		require.NoError(t, err)
		_, err = schedulemaintenancecomponentsdb.NewPostgresScheduleMaintenanceComponentsRepository(lg, e.db, e.db).SaveAll(ctx, []scheduledmaintenance.ScheduledMaintenanceComponentParams{{ScheduledMaintenanceID: planned[0].ID, ComponentID: comps[0].ID}})
		require.NoError(t, err)
		return []uint{groups[0].ID, comps[0].ID, comps[1].ID, found[0].ID, planned[0].ID}, len(updates) + len(plannedUpdates)
	}
	used := func() (total int) {
		for _, table := range []string{"component_groups", "components", "incidents", "incident_updates", "incident_components", "scheduled_maintenances", "scheduled_maintenance_updates", "scheduled_maintenance_components"} {
			var last int
			require.NoError(t, e.db.QueryRow(ctx, "SELECT last_value FROM "+table+"_id_seq").Scan(&last))
			total += last
		}
		return total
	}

	first, updates := save("")
	assert.Equal(t, 2, updates)
	before := used()
	again, updates := save(" renamed")
	assert.Equal(t, first, again)
	assert.Zero(t, updates, "an update seen before must not alert again")
	assert.Equal(t, before, used())
}

func TestIncidentsOfUnknownComponentsAlertWholeServiceViewsOnly(t *testing.T) {
	e := newEnv(t)
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	e.exec("TRUNCATE views RESTART IDENTITY CASCADE")
	service := e.insert("INSERT INTO services (name, slug) VALUES ('s', 's')")
	component := e.insert("INSERT INTO components (name, service_id, provider_id) VALUES ('c', $1, 'c')", service)
	for _, all := range []bool{true, false} {
		view := e.insert("INSERT INTO views (name, public_id) VALUES ($1::text, $1::text)", map[bool]string{true: "all", false: "one"}[all])
		row := e.insert("INSERT INTO view_services (view_id, service_id, include_all_components) VALUES ($1, $2, $3)", view, service, all)
		if !all {
			e.exec("INSERT INTO view_service_components (view_service_id, component_id) VALUES ($1, $2)", row, component)
		}
		e.exec("INSERT INTO view_notifications (view_id, type, name, config) VALUES ($1, 'webhook', 'n', '{}')", view)
	}
	repo := notificationsdb.NewPostgresNotificationsRepository(slog.New(slog.DiscardHandler), e.db, e.db)

	for title, tt := range map[string]struct {
		unmatched bool
		want      int
	}{"none listed": {false, 2}, "none known": {true, 1}} {
		incident := e.insert("INSERT INTO incidents (title, link, service_id, provider_id, provider_created_at, components_unmatched) VALUES ($1::text, 'x', $2, $1::text, now(), $3)", title, service, tt.unmatched)
		update := e.insert("INSERT INTO incident_updates (incident_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'd', 's', 'investigating', now(), $2)", incident, title)
		configs, err := repo.GetNotificationConfigsForIncidentUpdate(t.Context(), uint(update))
		require.NoError(t, err)
		assert.Len(t, configs, tt.want, title)

		maintenance := e.insert("INSERT INTO scheduled_maintenances (title, link, service_id, provider_id, starts_at, ends_at, provider_created_at, components_unmatched) VALUES ($1::text, 'x', $2, $1::text, now(), now(), now(), $3)", title, service, tt.unmatched)
		update = e.insert("INSERT INTO scheduled_maintenance_updates (scheduled_maintenance_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'd', 's', 'scheduled', now(), $2)", maintenance, title)
		configs, err = repo.GetNotificationConfigsForMaintenanceUpdate(t.Context(), uint(update))
		require.NoError(t, err)
		assert.Len(t, configs, tt.want, title)
	}
}
