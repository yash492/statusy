package applications_test

// Needs STATUSY_TEST_DATABASE_URL and TRUNCATEs services.

import (
	"errors"
	"fmt"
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

// shortList lists only some incidents, and can fetch the others by ID.
type shortList struct {
	id      uint
	list    []incidents.Incident
	listErr error
	byID    map[string]incidents.Incident
	asked   *[]string
}

func (p shortList) ID() uint                   { return p.id }
func (p shortList) Name() string               { return "s" }
func (p shortList) Slug() services.ServiceSlug { return "s" }
func (p shortList) GetStatuspageUrl() string   { return "" }
func (p shortList) NewWithServiceID(id uint) statuspage.StatusPageProvider {
	p.id = id
	return p
}
func (p shortList) ScrapIncidents() ([]incidents.Incident, error) { return p.list, p.listErr }
func (p shortList) ScrapComponents() (components.AggregateComponents, error) {
	return components.AggregateComponents{}, nil
}
func (p shortList) ScrapScheduledMaintenance() ([]scheduledmaintenance.ScheduledMaintenance, error) {
	return nil, nil
}
func (p shortList) ScrapIncident(id string) (incidents.Incident, error) {
	*p.asked = append(*p.asked, id)
	incident, ok := p.byID[id]
	if !ok {
		return incidents.Incident{}, errors.New("status 404")
	}
	return incident, nil
}

func TestOpenIncidentsThatLeftTheListAreResolved(t *testing.T) {
	e := newEnv(t)
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	e.exec("SELECT pgmq.purge_queue('notifications')")
	lg := slog.New(slog.DiscardHandler)
	service := uint(e.insert("INSERT INTO services (name, slug) VALUES ('s', 's')"))
	now := time.Now().UTC().Truncate(time.Second)

	incident := func(id string, statuses ...string) incidents.Incident {
		result := incidents.Incident{ProviderID: id, Name: id, ProviderCreatedAt: now}
		for i, status := range statuses {
			result.Updates = append(result.Updates, incidents.IncidentUpdate{
				ProviderID: id + status, Status: status, ProviderStatus: status,
				StatusTime: now.Add(time.Duration(i-len(statuses)) * time.Minute),
			})
		}
		return result
	}
	var asked []string
	scrape := func(provider shortList, skipEnqueue bool) {
		asked = nil
		provider.asked = &asked
		cmd := command.NewScrapperCmd(
			map[string]statuspage.StatusPageProvider{"s": provider},
			incidentsdb.NewPostgresIncidentRepository(lg, e.db, e.db),
			incidentupdatesdb.NewPostgresIncidentUpdatesRepository(lg, e.db, e.db),
			incidentcomponentsdb.NewPostgresIncidentComponentsRepository(lg, e.db, e.db),
			scheduledmaintenancesdb.NewPostgresScheduledMaintenanceRepository(lg, e.db, e.db),
			scheduledmaintenanceupdatesdb.NewPostgresScheduledMaintenanceUpdatesRepository(lg, e.db, e.db),
			schedulemaintenancecomponentsdb.NewPostgresScheduleMaintenanceComponentsRepository(lg, e.db, e.db),
			componentsdb.NewPostgresComponentRepository(lg, e.db, e.db),
			componentgroupsdb.NewPostgresComponentGroupsRepository(lg, e.db, e.db),
			queue.NewPGMQQueue(e.db),
			lg,
		)
		require.NoError(t, cmd.Execute(t.Context(), command.ScrapperParams{
			Services:    []services.ServiceResult{{ID: service, Slug: "s"}},
			SkipEnqueue: skipEnqueue,
		}))
	}
	count := func(query string) (n int) {
		require.NoError(t, e.db.QueryRow(t.Context(), query).Scan(&n))
		return n
	}
	const open = "SELECT count(*) FROM incidents WHERE NOT is_resolved"
	const alerts = "SELECT count(*) FROM pgmq.q_notifications"

	scrape(shortList{list: []incidents.Incident{incident("old", "investigating"), incident("deleted", "investigating")}}, true)
	require.Equal(t, 2, count(open))
	assert.Empty(t, asked, "listed incidents are not fetched again")

	byID := map[string]incidents.Incident{"old": incident("old", "investigating", "resolved")}

	scrape(shortList{listErr: errors.New("timeout"), byID: byID}, false)
	assert.Empty(t, asked, "nothing is fetched after a failed scrape")

	scrape(shortList{byID: byID}, false)
	assert.Equal(t, []string{"old", "deleted"}, asked)
	assert.Equal(t, 1, count(open), "the deleted one stays as it is")
	assert.Equal(t, 1, count(alerts))

	scrape(shortList{byID: byID}, false)
	assert.Equal(t, []string{"deleted"}, asked)
	assert.Equal(t, 1, count(alerts))

	// A page that drops many at once is asked for only some of them each cycle.
	many := make([]incidents.Incident, 25)
	for i := range many {
		many[i] = incident(fmt.Sprintf("many-%d", i), "investigating")
	}
	scrape(shortList{list: many}, true)
	scrape(shortList{}, true)
	assert.Len(t, asked, 20)
}
