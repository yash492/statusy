package command

import (
	"context"
	"slices"
	"time"

	"github.com/yash492/statusy/internal/domain/incidents"
	"github.com/yash492/statusy/internal/domain/scheduledmaintenance"
	"github.com/yash492/statusy/internal/domain/services"
)

// feedLimit is how many incidents and maintenances a feed holds together.
const feedLimit = 50

type GetFeedCmd struct {
	servicesRepo              services.Repository
	incidentsRepo             incidents.Repository
	scheduledMaintenancesRepo scheduledmaintenance.Repository
}

func NewGetFeedCmd(
	servicesRepo services.Repository,
	incidentsRepo incidents.Repository,
	scheduledMaintenancesRepo scheduledmaintenance.Repository,
) GetFeedCmd {
	return GetFeedCmd{
		servicesRepo:              servicesRepo,
		incidentsRepo:             incidentsRepo,
		scheduledMaintenancesRepo: scheduledMaintenancesRepo,
	}
}

// FeedEntry is an incident or a maintenance.
type FeedEntry struct {
	ID         uint
	Title      string
	Link       string
	CreatedAt  time.Time
	UpdatedAt  time.Time // of the latest update
	Components []string
	Updates    []FeedUpdate // newest first
	// Maintenance is nil for an incident.
	Maintenance *FeedWindow
}

type FeedWindow struct {
	StartsAt time.Time
	EndsAt   time.Time
}

type FeedUpdate struct {
	Status      string
	Description string
	StatusTime  time.Time
}

type GetFeedResult struct {
	Service services.ServiceResult
	Entries []FeedEntry // last updated first
}

func (c GetFeedCmd) Execute(ctx context.Context, slug string) (GetFeedResult, error) {
	service, err := c.servicesRepo.GetBySlug(ctx, slug)
	if err != nil {
		return GetFeedResult{}, err
	}
	incidentList, err := c.incidentsRepo.GetLatestByService(ctx, service.ID, feedLimit)
	if err != nil {
		return GetFeedResult{}, err
	}
	maintenanceList, err := c.scheduledMaintenancesRepo.GetLatestByService(ctx, service.ID, feedLimit)
	if err != nil {
		return GetFeedResult{}, err
	}

	var entries []FeedEntry
	for _, i := range incidentList {
		entry := FeedEntry{ID: i.ID, Title: i.Title, Link: i.Link, CreatedAt: i.ProviderCreatedAt}
		for _, component := range i.Components {
			entry.Components = append(entry.Components, component.Name)
		}
		for _, u := range i.Updates {
			entry.Updates = append(entry.Updates, FeedUpdate{Status: u.Status, Description: u.Description, StatusTime: u.StatusTime})
		}
		entries = append(entries, entry)
	}
	for _, m := range maintenanceList {
		entry := FeedEntry{ID: m.ID, Title: m.Title, Link: m.Link, CreatedAt: m.ProviderCreatedAt,
			Maintenance: &FeedWindow{StartsAt: m.StartsAt, EndsAt: m.EndsAt}}
		for _, component := range m.Components {
			entry.Components = append(entry.Components, component.Name)
		}
		for _, u := range m.Updates {
			entry.Updates = append(entry.Updates, FeedUpdate{Status: u.Status, Description: u.Description, StatusTime: u.StatusTime})
		}
		entries = append(entries, entry)
	}

	for i := range entries {
		entries[i].UpdatedAt = entries[i].Updates[0].StatusTime
	}
	slices.SortStableFunc(entries, func(a, b FeedEntry) int { return b.UpdatedAt.Compare(a.UpdatedAt) })

	return GetFeedResult{Service: service, Entries: entries[:min(len(entries), feedLimit)]}, nil
}
