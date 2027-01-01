package command

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math/rand/v2"
	"slices"
	"sort"
	"time"

	"github.com/yash492/statusy/internal/common/nullable"
	"github.com/yash492/statusy/internal/common/queue"
	"github.com/yash492/statusy/internal/domain/components"
	"github.com/yash492/statusy/internal/domain/incidents"
	"github.com/yash492/statusy/internal/domain/scheduledmaintenance"
	"github.com/yash492/statusy/internal/domain/services"
	"github.com/yash492/statusy/internal/domain/statuspage"
	"golang.org/x/sync/errgroup"
)

// maxAlertAge keeps history out of the notifications. Any update new to the
// database counts as news, which includes a provider's whole history when its
// first scrape failed.
const maxAlertAge = 24 * time.Hour

// maxOpenIncidentFetches limits the requests one page can cause in a cycle.
const maxOpenIncidentFetches = 20

type ScrapperCmd struct {
	registeredStatuspages              map[string]statuspage.StatusPageProvider
	incidentsRepo                      incidents.Repository
	incidentUpdatesRepo                incidents.UpdatesRepository
	incidentComponentsRepo             incidents.ComponentsRepository
	scheduledMaintenanceRepo           scheduledmaintenance.Repository
	scheduledMaintenanceUpdatesRepo    scheduledmaintenance.UpdatesRepository
	scheduledMaintenanceComponentsRepo scheduledmaintenance.ComponentsRepository
	componentsRepo                     components.Repository
	componentGroupsRepo                components.GroupRepository
	queue                              queue.Queue
	logger                             *slog.Logger
}

func NewScrapperCmd(
	registeredStatuspages map[string]statuspage.StatusPageProvider,
	incidentsRepo incidents.Repository,
	incidentUpdatesRepo incidents.UpdatesRepository,
	incidentComponentsRepo incidents.ComponentsRepository,
	scheduledMaintenanceRepo scheduledmaintenance.Repository,
	scheduledMaintenanceUpdatesRepo scheduledmaintenance.UpdatesRepository,
	scheduledMaintenanceComponentsRepo scheduledmaintenance.ComponentsRepository,
	componentsRepo components.Repository,
	componentGroupsRepo components.GroupRepository,
	queue queue.Queue,
	logger *slog.Logger,
) ScrapperCmd {
	return ScrapperCmd{
		registeredStatuspages:              registeredStatuspages,
		incidentsRepo:                      incidentsRepo,
		incidentUpdatesRepo:                incidentUpdatesRepo,
		incidentComponentsRepo:             incidentComponentsRepo,
		scheduledMaintenanceRepo:           scheduledMaintenanceRepo,
		scheduledMaintenanceUpdatesRepo:    scheduledMaintenanceUpdatesRepo,
		scheduledMaintenanceComponentsRepo: scheduledMaintenanceComponentsRepo,
		componentsRepo:                     componentsRepo,
		componentGroupsRepo:                componentGroupsRepo,
		queue:                              queue,
		logger:                             logger,
	}
}

type ScrapperParams struct {
	Services    []services.ServiceResult
	SkipEnqueue bool
}

func (s ScrapperCmd) Execute(ctx context.Context, params ScrapperParams) error {
	start := time.Now()
	s.logger.InfoContext(ctx, "scrape cycle started", slog.Int("services_count", len(params.Services)))

	registeredServices := s.buildProviders(params.Services)
	s.logger.InfoContext(ctx, "providers prepared", slog.Int("providers_count", len(registeredServices)))

	limitGroup := new(errgroup.Group)
	limitGroup.SetLimit(10)

	for _, service := range registeredServices {
		limitGroup.Go(func() error {
			collectorStart := time.Now()
			s.logger.InfoContext(ctx, "scraping service", slog.String("slug", service.Slug().String()), slog.Uint64("service_id", uint64(service.ID())))

			var subGroup errgroup.Group
			var sc components.AggregateComponents
			var si []incidents.Incident
			var ssm []scheduledmaintenance.ScheduledMaintenance

			subGroup.Go(func() error {
				componentsStart := time.Now()
				c, err := service.ScrapComponents()
				s.logger.InfoContext(
					ctx,
					"service components scraped",
					slog.String("slug", service.Slug().String()),
					slog.Int64("duration_ms", time.Since(componentsStart).Milliseconds()),
				)
				if err != nil {
					s.logger.ErrorContext(ctx, "error while scrapping components", slog.String("slug", service.Slug().String()), slog.Any("error", err))
				}
				sc = c
				return nil
			})

			subGroup.Go(func() error {
				incidentsStart := time.Now()
				inc, err := service.ScrapIncidents()
				s.logger.InfoContext(
					ctx,
					"service incidents scraped",
					slog.String("slug", service.Slug().String()),
					slog.Int64("duration_ms", time.Since(incidentsStart).Milliseconds()),
				)
				if err != nil {
					s.logger.ErrorContext(ctx, "error while scrapping incidents", slog.String("slug", service.Slug().String()), slog.Any("error", err))
				} else if fetcher, ok := service.(statuspage.IncidentFetcher); ok {
					inc = s.addUnlistedOpenIncidents(ctx, service, fetcher, inc)
				}
				si = inc
				return nil
			})

			subGroup.Go(func() error {
				scheduledMaintenanceStart := time.Now()
				sm, err := service.ScrapScheduledMaintenance()
				s.logger.InfoContext(
					ctx,
					"service scheduled maintenances scraped",
					slog.String("slug", service.Slug().String()),
					slog.Int64("duration_ms", time.Since(scheduledMaintenanceStart).Milliseconds()),
				)
				if err != nil {
					s.logger.ErrorContext(ctx, "error while scrapping scheduled maintenances", slog.String("slug", service.Slug().String()), slog.Any("error", err))
				}
				ssm = sm
				return nil
			})

			err := subGroup.Wait()
			if err != nil {
				return err
			}

			sc.Service.ID = service.ID()
			for idx := range si {
				si[idx].ServiceID = service.ID()
			}
			for idx := range ssm {
				ssm[idx].ServiceID = service.ID()
			}

			// Each service is saved on its own, so one that fails or is slow does not hold up the others.
			if err := s.saveService(ctx, service.ID(), sc, si, ssm, params.SkipEnqueue); err != nil {
				s.logger.ErrorContext(ctx, "error while saving service", slog.String("slug", service.Slug().String()), slog.Any("error", err))
			}

			s.logger.InfoContext(
				ctx,
				"service scrape completed",
				slog.String("slug", service.Slug().String()),
				slog.Int64("duration_ms", time.Since(collectorStart).Milliseconds()),
			)
			return nil
		})
	}

	err := limitGroup.Wait()
	if err != nil {
		return err
	}

	s.logger.InfoContext(
		ctx,
		"scrape cycle completed",
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
	)

	return nil
}

// addUnlistedOpenIncidents fetches the incidents stored as open that the provider
// no longer lists, or their resolution would never be read.
func (s ScrapperCmd) addUnlistedOpenIncidents(
	ctx context.Context,
	service statuspage.StatusPageProvider,
	fetcher statuspage.IncidentFetcher,
	scrappedIncidents []incidents.Incident) []incidents.Incident {
	openIDs, err := s.incidentsRepo.GetOpenProviderIDs(ctx, service.ID())
	if err != nil {
		s.logger.ErrorContext(ctx, "error while reading open incidents", slog.String("slug", service.Slug().String()), slog.Any("error", err))
		return scrappedIncidents
	}

	listed := make(map[string]bool, len(scrappedIncidents))
	for _, incident := range scrappedIncidents {
		listed[incident.ProviderID] = true
	}
	unlisted := slices.DeleteFunc(openIDs, func(id string) bool { return listed[id] })
	// Over the limit, a different few are read each cycle, so that those that can no
	// longer be read do not hold up the rest.
	if len(unlisted) > maxOpenIncidentFetches {
		rand.Shuffle(len(unlisted), func(i, j int) { unlisted[i], unlisted[j] = unlisted[j], unlisted[i] })
		unlisted = unlisted[:maxOpenIncidentFetches]
	}
	for _, id := range unlisted {
		// A deleted incident stays as it is.
		incident, err := fetcher.ScrapIncident(id)
		if err != nil {
			s.logger.WarnContext(ctx, "error while scrapping open incident", slog.String("slug", service.Slug().String()), slog.String("provider_id", id), slog.Any("error", err))
			continue
		}
		scrappedIncidents = append(scrappedIncidents, incident)
	}
	return scrappedIncidents
}

func (s ScrapperCmd) saveService(
	ctx context.Context,
	serviceID uint,
	scrappedComponents components.AggregateComponents,
	scrappedIncidents []incidents.Incident,
	scrappedScheduledMaintenances []scheduledmaintenance.ScheduledMaintenance,
	skipEnqueue bool) error {
	componentsProviderMap, err := s.saveComponents(ctx, []components.AggregateComponents{scrappedComponents})
	if err != nil {
		return err
	}

	// A component can be missing from this scrape, after an error or once the provider drops it.
	// Match incidents with what is stored too, so they still reach the views that watch it.
	stored, err := s.componentsRepo.GetByServiceID(ctx, serviceID)
	if err != nil {
		return err
	}
	for _, component := range stored {
		if _, ok := componentsProviderMap[component.ProviderID]; !ok {
			componentsProviderMap[component.ProviderID] = component.ID
		}
	}

	return errors.Join(
		s.saveIncidents(ctx, scrappedIncidents, componentsProviderMap, skipEnqueue),
		s.incidentsRepo.UpdateResolutionStatus(ctx, []uint{serviceID}),
		s.saveScheduledMaintenance(ctx, scrappedScheduledMaintenances, componentsProviderMap, skipEnqueue),
	)
}

func (s ScrapperCmd) saveIncidents(
	ctx context.Context,
	scrappedIncidents []incidents.Incident,
	componentsProviderMap map[string]uint,
	skipEnqueue bool) error {
	s.logger.InfoContext(
		ctx,
		"saving incidents",
		slog.Int("incidents_count", len(scrappedIncidents)),
		slog.Int("components_provider_map_count", len(componentsProviderMap)),
	)

	incidentParams := make([]incidents.IncidentParams, 0, len(scrappedIncidents))
	for _, incident := range scrappedIncidents {
		incidentParams = append(incidentParams, incidents.IncidentParams{
			ComponentsUnmatched: noneKnown(incident.Components, componentsProviderMap),
			Title:               incident.Name,
			Link:                incident.Link,
			ProviderImpact:      incident.ProviderImpact,
			Severity:            incident.Severity,
			Impact:              incident.Impact,
			ServiceID:           incident.ServiceID,
			ProviderID:          incident.ProviderID,
			ProviderCreatedAt:   incident.ProviderCreatedAt,
		})
	}

	savedIncidents, err := s.incidentsRepo.SaveAll(ctx, incidentParams)
	if err != nil {
		return err
	}
	s.logger.InfoContext(ctx, "incidents saved", slog.Int("saved_incidents_count", len(savedIncidents)))

	// Build a map from provider_id -> saved incident for quick lookup
	savedIncidentsByProviderID := make(map[string]incidents.IncidentResult, len(savedIncidents))
	for _, saved := range savedIncidents {
		savedIncidentsByProviderID[saved.ProviderID] = saved
	}

	updateParams := make([]incidents.IncidentUpdateParams, 0)
	componentParams := make([]incidents.IncidentComponentParams, 0)
	postedAt := map[string]time.Time{}

	for _, incident := range scrappedIncidents {
		saved := savedIncidentsByProviderID[incident.ProviderID]

		// Sort updates in chronological order (oldest first) so they are enqueued and notified in order.
		sort.SliceStable(incident.Updates, func(i, j int) bool {
			return incident.Updates[i].StatusTime.Before(incident.Updates[j].StatusTime)
		})

		for _, update := range incident.Updates {
			updateParams = append(updateParams, incidents.IncidentUpdateParams{
				IncidentID:     saved.ID,
				Description:    update.Description,
				ProviderID:     update.ProviderID,
				ProviderStatus: update.ProviderStatus,
				Status:         update.Status,
				StatusTime:     update.StatusTime,
			})
			postedAt[update.ProviderID] = update.PostedAt
		}

		for _, component := range incident.Components {
			componentID, ok := componentsProviderMap[component.ProviderID]
			if !ok {
				continue
			}
			param := incidents.IncidentComponentParams{
				IncidentID:  saved.ID,
				ComponentID: componentID,
			}
			if at, ok := incident.RecoveredAt[component.ProviderID]; ok {
				param.RecoveredAt = &at
			}
			componentParams = append(componentParams, param)
		}
	}

	savedUpdates, err := s.incidentUpdatesRepo.SaveAll(ctx, updateParams)
	if err != nil {
		return err
	}
	s.logger.InfoContext(ctx, "incident updates saved", slog.Int("updates_count", len(savedUpdates)))

	_, err = s.incidentComponentsRepo.SaveAll(ctx, componentParams)
	if err == nil {
		s.logger.InfoContext(ctx, "incident components saved", slog.Int("incident_components_count", len(componentParams)))
	}
	if !skipEnqueue && len(savedUpdates) > 0 {
		updateIDs := make([]uint, 0, len(savedUpdates))
		for _, update := range savedUpdates {
			// A backdated update is still news.
			if time.Since(cmp.Or(postedAt[update.ProviderID], update.StatusTime)) <= maxAlertAge {
				updateIDs = append(updateIDs, update.ID)
			}
		}

		if len(updateIDs) > 0 {
			err := s.enqueueUpdates(ctx, updateIDs, queue.EventTypeIncidentUpdate)
			if err != nil {
				s.logger.Error("error enqueing incident update ID", slog.Any("ids", updateIDs))
			}
		}
	}

	return err
}

func (s ScrapperCmd) saveScheduledMaintenance(
	ctx context.Context,
	scrappedScheduledMaintenances []scheduledmaintenance.ScheduledMaintenance,
	componentsProviderMap map[string]uint,
	skipEnqueue bool) error {
	s.logger.InfoContext(
		ctx,
		"saving scheduled maintenances",
		slog.Int("scheduled_maintenances_count", len(scrappedScheduledMaintenances)),
		slog.Int("components_provider_map_count", len(componentsProviderMap)),
	)

	smParams := make([]scheduledmaintenance.ScheduledMaintenanceParams, 0, len(scrappedScheduledMaintenances))
	for _, sm := range scrappedScheduledMaintenances {
		smParams = append(smParams, scheduledmaintenance.ScheduledMaintenanceParams{
			ComponentsUnmatched: noneKnown(sm.Components, componentsProviderMap),
			Title:               sm.Name,
			Link:                sm.Link,
			ProviderImpact:      sm.ProviderImpact,
			Impact:              sm.Impact,
			StartsAt:            sm.StartsAt,
			EndsAt:              sm.EndsAt,
			ServiceID:           sm.ServiceID,
			ProviderID:          sm.ProviderID,
			ProviderCreatedAt:   sm.ProviderCreatedAt,
		})
	}

	savedSMs, err := s.scheduledMaintenanceRepo.SaveAll(ctx, smParams)
	if err != nil {
		return err
	}
	s.logger.InfoContext(ctx, "scheduled maintenances saved", slog.Int("saved_count", len(savedSMs)))

	// Build a map from provider_id -> saved SM for quick lookup
	savedSMsByProviderID := make(map[string]scheduledmaintenance.ScheduledMaintenanceResult, len(savedSMs))
	for _, saved := range savedSMs {
		savedSMsByProviderID[saved.ProviderID] = saved
	}

	updateParams := make([]scheduledmaintenance.ScheduledMaintenanceUpdateParams, 0)
	componentParams := make([]scheduledmaintenance.ScheduledMaintenanceComponentParams, 0)
	postedAt := map[string]time.Time{}

	for _, sm := range scrappedScheduledMaintenances {
		saved := savedSMsByProviderID[sm.ProviderID]

		// Sort updates in chronological order (oldest first) so they are enqueued and notified in order.
		sort.SliceStable(sm.Updates, func(i, j int) bool {
			return sm.Updates[i].StatusTime.Before(sm.Updates[j].StatusTime)
		})

		for _, update := range sm.Updates {
			updateParams = append(updateParams, scheduledmaintenance.ScheduledMaintenanceUpdateParams{
				ScheduledMaintenanceID: saved.ID,
				Description:            update.Description,
				ProviderID:             update.ProviderID,
				ProviderStatus:         update.ProviderStatus,
				Status:                 update.Status,
				StatusTime:             update.StatusTime,
			})
			postedAt[update.ProviderID] = update.PostedAt
		}

		for _, component := range sm.Components {
			componentID, ok := componentsProviderMap[component.ProviderID]
			if !ok {
				continue
			}
			componentParams = append(componentParams, scheduledmaintenance.ScheduledMaintenanceComponentParams{
				ScheduledMaintenanceID: saved.ID,
				ComponentID:            componentID,
			})
		}
	}

	savedUpdates, err := s.scheduledMaintenanceUpdatesRepo.SaveAll(ctx, updateParams)
	if err != nil {
		return err
	}
	s.logger.InfoContext(ctx, "scheduled maintenance updates saved", slog.Int("updates_count", len(savedUpdates)))

	if !skipEnqueue && len(savedUpdates) > 0 {
		updateIDs := make([]uint, 0, len(savedUpdates))
		for _, update := range savedUpdates {
			// A backdated update is still news.
			if time.Since(cmp.Or(postedAt[update.ProviderID], update.StatusTime)) <= maxAlertAge {
				updateIDs = append(updateIDs, update.ID)
			}
		}

		if len(updateIDs) > 0 {
			err := s.enqueueUpdates(ctx, updateIDs, queue.EventTypeMaintenanceUpdate)
			if err != nil {
				s.logger.Error("error enqueing scheduled maintenance updates ID", slog.Any("ids", updateIDs))
			}
		}
	}

	_, err = s.scheduledMaintenanceComponentsRepo.SaveAll(ctx, componentParams)
	if err == nil {
		s.logger.InfoContext(ctx, "scheduled maintenance components saved", slog.Int("components_count", len(componentParams)))
	}
	return err
}

// noneKnown reports whether the provider listed components without one we know.
func noneKnown(listed []components.Component, known map[string]uint) bool {
	return len(listed) > 0 && !slices.ContainsFunc(listed, func(c components.Component) bool {
		_, ok := known[c.ProviderID]
		return ok
	})
}

func (s ScrapperCmd) enqueueUpdates(ctx context.Context, updateIDs []uint, eventType queue.EventType) error {

	payloads := make([]json.RawMessage, len(updateIDs))
	for idx, id := range updateIDs {
		payload := queue.AlertPayload{
			EventType: eventType,
			EventID:   id,
		}
		bytes, err := json.Marshal(payload)
		if err != nil {
			s.logger.ErrorContext(ctx, "failed to marshal alert payload", slog.String("event_type", string(eventType)), slog.Any("err", err))
			continue
		}
		payloads[idx] = json.RawMessage(bytes)
	}

	_, err := s.queue.SendBatch(ctx, "notifications", payloads)
	if err != nil {
		return err
	}

	return nil
}

func (s ScrapperCmd) saveComponents(ctx context.Context, scrappedComponents []components.AggregateComponents) (map[string]uint, error) {
	s.logger.InfoContext(ctx, "saving components", slog.Int("aggregate_components_count", len(scrappedComponents)))

	componentGroupsToBeScraped := make([]components.GroupParams, 0)
	for _, component := range scrappedComponents {
		for _, componentGroup := range component.GroupedComponents {
			componentGroupsToBeScraped = append(componentGroupsToBeScraped, components.GroupParams{
				Name:       componentGroup.Name,
				ProviderID: componentGroup.ProviderID,
				ServiceID:  component.Service.ID,
			})
		}
	}

	componentGroupsResult, err := s.componentGroupsRepo.SaveAll(ctx, componentGroupsToBeScraped)
	if err != nil {
		return nil, err
	}
	s.logger.InfoContext(ctx, "component groups saved", slog.Int("component_groups_count", len(componentGroupsResult)))
	// Service ID -> ComponentGroup Provider ID -> ComponentGroup Result
	serviceComponentGroupMap := map[uint]map[string]components.ComponentGroupResult{}

	for _, componentGroup := range componentGroupsResult {
		componentgroupMap, ok := serviceComponentGroupMap[componentGroup.ServiceID]
		if !ok {
			componentgroupMap = make(map[string]components.ComponentGroupResult)
		}
		componentgroupMap[componentGroup.ProviderID] = componentGroup
		serviceComponentGroupMap[componentGroup.ServiceID] = componentgroupMap
	}

	componentParams := []components.ComponentParams{}

	for _, scrappedComponent := range scrappedComponents {
		for _, groupcomponent := range scrappedComponent.GroupedComponents {
			for _, component := range groupcomponent.Components {
				providerComponentGroup := serviceComponentGroupMap[scrappedComponent.Service.ID][groupcomponent.ProviderID]

				componentParams = append(componentParams, components.ComponentParams{
					Name:             component.Name,
					ProviderID:       component.ProviderID,
					ServiceID:        scrappedComponent.Service.ID,
					ComponentGroupID: nullable.SetValue(providerComponentGroup.ID, true),
				})

			}
		}

		for _, component := range scrappedComponent.UngroupedComponents {
			componentGroup, ok := serviceComponentGroupMap[scrappedComponent.Service.ID][component.ProviderID]
			var componentGroupID nullable.Nullable[uint]
			if ok {
				componentGroupID = nullable.SetValue(componentGroup.ID, true)
			}

			componentParams = append(componentParams, components.ComponentParams{
				Name:             component.Name,
				ProviderID:       component.ProviderID,
				ServiceID:        scrappedComponent.Service.ID,
				ComponentGroupID: componentGroupID,
			})
		}
	}

	savedComponents, err := s.componentsRepo.SaveAll(ctx, componentParams)
	if err != nil {
		return nil, err
	}
	s.logger.InfoContext(ctx, "components saved", slog.Int("components_count", len(savedComponents)))

	// Component Provider ID -> Inserted Component ID
	componentProviderMap := map[string]uint{}
	for _, component := range savedComponents {
		componentProviderMap[component.ProviderID] = component.ID
	}

	return componentProviderMap, nil

}

func (s ScrapperCmd) buildProviders(servicesResult []services.ServiceResult) []statuspage.StatusPageProvider {
	servicesToBeScraped := make([]statuspage.StatusPageProvider, 0, len(servicesResult))

	for _, service := range servicesResult {
		provider, ok := s.registeredStatuspages[service.Slug]
		if !ok {
			s.logger.Warn("unsupported service slug", slog.String("slug", service.Slug))
			continue
		}

		servicesToBeScraped = append(servicesToBeScraped, provider.NewWithServiceID(service.ID))
	}

	s.logger.Info("providers selected for scrape", slog.Int("selected_count", len(servicesToBeScraped)))

	return servicesToBeScraped
}
