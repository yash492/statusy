package command

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yash492/statusy/internal/common/queue"
	"github.com/yash492/statusy/internal/domain/components"
	"github.com/yash492/statusy/internal/domain/incidents"
	"github.com/yash492/statusy/internal/domain/scheduledmaintenance"
	"github.com/yash492/statusy/internal/domain/services"
	"github.com/yash492/statusy/internal/domain/statuspage"
)

// These tests need no database: the repositories are kept in memory.

type fakeProvider struct {
	id           uint
	slug         string
	incidents    []incidents.Incident
	maintenances []scheduledmaintenance.ScheduledMaintenance
	wait         <-chan struct{}
}

func (p fakeProvider) ID() uint                   { return p.id }
func (p fakeProvider) Name() string               { return p.slug }
func (p fakeProvider) Slug() services.ServiceSlug { return services.ServiceSlug(p.slug) }
func (p fakeProvider) GetStatuspageUrl() string   { return "" }
func (p fakeProvider) NewWithServiceID(id uint) statuspage.StatusPageProvider {
	p.id = id
	return p
}
func (p fakeProvider) ScrapComponents() (components.AggregateComponents, error) {
	return components.AggregateComponents{}, nil
}
func (p fakeProvider) ScrapIncidents() ([]incidents.Incident, error) {
	if p.wait != nil {
		<-p.wait
	}
	return p.incidents, nil
}
func (p fakeProvider) ScrapScheduledMaintenance() ([]scheduledmaintenance.ScheduledMaintenance, error) {
	return p.maintenances, nil
}

// fakeStore records what is saved and queued. Saving updates described as "bad" fails.
type fakeStore struct {
	mu       sync.Mutex
	saved    []string
	resolved []uint
	queued   []queue.AlertPayload
}

type (
	fakeIncidents struct {
		incidents.Repository
		*fakeStore
	}
	fakeIncidentUpdates    struct{ *fakeStore }
	fakeIncidentComponents struct{}
	fakeMaintenances       struct {
		scheduledmaintenance.Repository
	}
	fakeMaintenanceUpdates struct{}
	fakeMaintenanceComps   struct{}
	fakeComponents         struct{ components.Repository }
	fakeGroups             struct{ components.GroupRepository }
	fakeQueue              struct {
		mockQueue
		*fakeStore
	}
)

func (fakeIncidents) SaveAll(_ context.Context, params []incidents.IncidentParams) ([]incidents.IncidentResult, error) {
	var results []incidents.IncidentResult
	for i, p := range params {
		results = append(results, incidents.IncidentResult{ID: uint(i + 1), ProviderID: p.ProviderID})
	}
	return results, nil
}

func (f fakeIncidents) UpdateResolutionStatus(_ context.Context, ids []uint) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resolved = append(f.resolved, ids...)
	return nil
}

func (f fakeIncidentUpdates) SaveAll(_ context.Context, params []incidents.IncidentUpdateParams) ([]incidents.IncidentUpdateResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var results []incidents.IncidentUpdateResult
	for i, p := range params {
		if p.Description == "bad" {
			return nil, errors.New("invalid byte sequence")
		}
		f.saved = append(f.saved, p.ProviderID)
		results = append(results, incidents.IncidentUpdateResult{ID: uint(i + 1), StatusTime: p.StatusTime})
	}
	return results, nil
}

func (fakeIncidentComponents) SaveAll(context.Context, []incidents.IncidentComponentParams) ([]incidents.IncidentComponentResult, error) {
	return nil, nil
}

func (fakeMaintenances) SaveAll(_ context.Context, params []scheduledmaintenance.ScheduledMaintenanceParams) ([]scheduledmaintenance.ScheduledMaintenanceResult, error) {
	var results []scheduledmaintenance.ScheduledMaintenanceResult
	for i, p := range params {
		results = append(results, scheduledmaintenance.ScheduledMaintenanceResult{ID: uint(i + 1), ProviderID: p.ProviderID})
	}
	return results, nil
}

func (fakeMaintenanceUpdates) SaveAll(_ context.Context, params []scheduledmaintenance.ScheduledMaintenanceUpdateParams) ([]scheduledmaintenance.ScheduledMaintenanceUpdateResult, error) {
	var results []scheduledmaintenance.ScheduledMaintenanceUpdateResult
	for i, p := range params {
		results = append(results, scheduledmaintenance.ScheduledMaintenanceUpdateResult{ID: uint(i + 1), StatusTime: p.StatusTime})
	}
	return results, nil
}

func (fakeMaintenanceComps) SaveAll(context.Context, []scheduledmaintenance.ScheduledMaintenanceComponentParams) ([]scheduledmaintenance.ScheduledMaintenanceComponentResult, error) {
	return nil, nil
}

func (fakeComponents) SaveAll(context.Context, []components.ComponentParams) ([]components.ComponentResult, error) {
	return nil, nil
}

func (fakeComponents) GetByServiceID(context.Context, uint) ([]components.ComponentResult, error) {
	return []components.ComponentResult{{ID: 7, ProviderID: "stored"}}, nil
}

func (fakeGroups) SaveAll(context.Context, []components.GroupParams) ([]components.ComponentGroupResult, error) {
	return nil, nil
}

func (f fakeQueue) SendBatch(_ context.Context, _ queue.QueueName, payloads []json.RawMessage) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, raw := range payloads {
		var payload queue.AlertPayload
		if err := json.Unmarshal(raw, &payload); err != nil {
			return nil, err
		}
		f.queued = append(f.queued, payload)
	}
	return nil, nil
}

func newFakeScrapper(providers ...fakeProvider) (ScrapperCmd, *fakeStore, ScrapperParams) {
	store := &fakeStore{}
	registered := map[string]statuspage.StatusPageProvider{}
	params := ScrapperParams{}
	for i, p := range providers {
		registered[p.slug] = p
		params.Services = append(params.Services, services.ServiceResult{ID: uint(i + 1), Slug: p.slug})
	}
	cmd := NewScrapperCmd(registered, fakeIncidents{fakeStore: store}, fakeIncidentUpdates{store}, fakeIncidentComponents{},
		fakeMaintenances{}, fakeMaintenanceUpdates{}, fakeMaintenanceComps{}, fakeComponents{}, fakeGroups{},
		fakeQueue{fakeStore: store}, slog.New(slog.DiscardHandler))
	return cmd, store, params
}

func incidentWith(id, description string, at time.Time) []incidents.Incident {
	return []incidents.Incident{{
		ProviderID: id,
		Updates:    []incidents.IncidentUpdate{{ProviderID: id, Description: description, StatusTime: at}},
	}}
}

func TestScrapperDoesNotAlertOnOldUpdates(t *testing.T) {
	now := time.Now()
	cmd, store, params := newFakeScrapper(fakeProvider{
		slug: "recovered",
		incidents: []incidents.Incident{{ProviderID: "i", Updates: []incidents.IncidentUpdate{
			{ProviderID: "new", StatusTime: now.Add(-time.Hour)},
			{ProviderID: "old", StatusTime: now.AddDate(-1, 0, 0)},
		}}},
		maintenances: []scheduledmaintenance.ScheduledMaintenance{{ProviderID: "m", Updates: []scheduledmaintenance.ScheduledMaintenanceUpdate{
			{ProviderID: "new", StatusTime: now.Add(-time.Hour)},
			{ProviderID: "old", StatusTime: now.AddDate(-1, 0, 0)},
		}}},
	})

	require.NoError(t, cmd.Execute(context.Background(), params))
	require.ElementsMatch(t, []string{"old", "new"}, store.saved)
	// Updates are saved oldest first, so the new one is the second of each kind.
	require.ElementsMatch(t, []queue.AlertPayload{
		{EventType: queue.EventTypeIncidentUpdate, EventID: 2},
		{EventType: queue.EventTypeMaintenanceUpdate, EventID: 2},
	}, store.queued)
}

func TestScrapperKeepsSavingWhenOneServiceFails(t *testing.T) {
	cmd, store, params := newFakeScrapper(
		fakeProvider{slug: "broken", incidents: incidentWith("a", "bad", time.Now())},
		fakeProvider{slug: "healthy", incidents: incidentWith("b", "good", time.Now())},
	)

	require.NoError(t, cmd.Execute(context.Background(), params))
	require.Equal(t, []string{"b"}, store.saved)
	require.Contains(t, store.resolved, uint(2))
}

func TestScrapperDoesNotWaitForSlowService(t *testing.T) {
	release := make(chan struct{})
	cmd, store, params := newFakeScrapper(
		fakeProvider{slug: "slow", wait: release},
		fakeProvider{slug: "healthy", incidents: incidentWith("b", "good", time.Now())},
	)

	done := make(chan error)
	go func() { done <- cmd.Execute(context.Background(), params) }()
	require.Eventually(t, func() bool {
		store.mu.Lock()
		defer store.mu.Unlock()
		return len(store.saved) == 1
	}, 2*time.Second, 5*time.Millisecond)

	close(release)
	require.NoError(t, <-done)
}

func TestScrapperKeepsKnownComponentsLinked(t *testing.T) {
	known := map[string]uint{"stored": 7}
	component := func(id string) components.Component { return components.Component{ProviderID: id} }
	require.False(t, noneKnown(nil, known), "an incident without components concerns everyone")
	require.False(t, noneKnown([]components.Component{component("new"), component("stored")}, known))
	require.True(t, noneKnown([]components.Component{component("new")}, known))
}
