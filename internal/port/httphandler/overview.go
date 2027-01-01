package httphandler

import (
	"context"
	"time"

	"github.com/yash492/statusy/internal/domain/components"
	"github.com/yash492/statusy/internal/domain/services"
	"github.com/yash492/statusy/internal/domain/views"
	"github.com/yash492/statusy/internal/port/httphandler/generated/api"
)

func optionalID(id *uint) *int {
	if id == nil {
		return nil
	}
	v := int(*id)
	return &v
}

func serviceRef(s views.ServiceRef) api.ServiceRef {
	return api.ServiceRef{Id: int(s.ID), Name: s.Name, Slug: s.Slug}
}

func affectedComponents(affected []components.Affected) []api.AffectedComponent {
	result := make([]api.AffectedComponent, 0, len(affected))
	for _, c := range affected {
		result = append(result, api.AffectedComponent{Id: int(c.ID), Name: c.Name, GroupName: c.GroupName, Recovered: c.Recovered})
	}
	return result
}

func detailServiceRef(s services.Ref) api.ServiceRef {
	return api.ServiceRef{Id: int(s.ID), Name: s.Name, Slug: s.Slug}
}

// (GET /views/{publicId}/overview)
func (h Handler) GetViewOverview(ctx context.Context, request api.GetViewOverviewRequestObject) (api.GetViewOverviewResponseObject, error) {
	result, err := h.GetViewOverviewCmd.Execute(ctx, request.PublicId)
	if err != nil {
		return nil, err
	}

	resp := api.GetViewOverview200JSONResponse{
		TotalCount:           result.Counts.Total,
		UpCount:              result.Counts.Up,
		PartialCount:         result.Counts.Partial,
		DownCount:            result.Counts.Down,
		ActiveIncidents:      make([]api.ActiveIncident, 0, len(result.ActiveIncidents)),
		UpcomingMaintenances: make([]api.UpcomingMaintenance, 0, len(result.UpcomingMaintenances)),
	}
	for _, i := range result.ActiveIncidents {
		resp.ActiveIncidents = append(resp.ActiveIncidents, api.ActiveIncident{
			Id:            int(i.ID),
			Title:         i.Title,
			Status:        i.Status,
			StartedAt:     i.StartedAt,
			Service:       serviceRef(i.Service),
			ServiceStatus: i.ServiceStatus,
		})
	}
	for _, m := range result.UpcomingMaintenances {
		resp.UpcomingMaintenances = append(resp.UpcomingMaintenances, api.UpcomingMaintenance{
			Id:       int(m.ID),
			Title:    m.Title,
			Status:   m.Status,
			StartsAt: m.StartsAt,
			EndsAt:   m.EndsAt,
			Service:  serviceRef(m.Service),
		})
	}
	return resp, nil
}

// (GET /views/{publicId}/services/{serviceId}/status)
func (h Handler) GetViewServiceStatus(ctx context.Context, request api.GetViewServiceStatusRequestObject) (api.GetViewServiceStatusResponseObject, error) {
	result, err := h.GetViewServiceStatusCmd.Execute(ctx, request.PublicId, uint(request.ServiceId))
	if err != nil {
		return nil, err
	}

	resp := api.GetViewServiceStatus200JSONResponse{
		Service:    serviceRef(result.Service),
		Status:     result.Status,
		Uptime90d:  result.Uptime,
		UptimeDays: result.UptimeDays,
		Days:       make([]api.HistoryDay, 0, len(result.Days)),
	}
	for _, d := range result.Days {
		day := api.HistoryDay{
			Date:      d.Date.Format(time.DateOnly),
			Status:    d.Status,
			Incidents: make([]api.HistoryIncident, 0, len(d.Incidents)),
		}
		for _, i := range d.Incidents {
			day.Incidents = append(day.Incidents, api.HistoryIncident{Id: int(i.ID), Title: i.Title})
		}
		resp.Days = append(resp.Days, day)
	}
	return resp, nil
}

// (GET /incidents/{incidentId})
func (h Handler) GetIncident(ctx context.Context, request api.GetIncidentRequestObject) (api.GetIncidentResponseObject, error) {
	result, err := h.GetIncidentCmd.Execute(ctx, uint(request.IncidentId))
	if err != nil {
		return nil, err
	}

	resp := api.GetIncident200JSONResponse{
		Id:                int(result.ID),
		Title:             result.Title,
		Status:            result.Status,
		Impact:            result.Impact,
		IncidentUrl:       result.Link,
		ProviderCreatedAt: result.ProviderCreatedAt,
		ResolvedAt:        result.ResolvedAt,
		Service:           detailServiceRef(result.Service),
		Updates:           make([]api.TimelineUpdate, 0, len(result.Updates)),
		Components:        affectedComponents(result.Components),
	}
	for _, u := range result.Updates {
		resp.Updates = append(resp.Updates, api.TimelineUpdate{
			Status:         u.Status,
			ProviderStatus: u.ProviderStatus,
			Description:    u.Description,
			StatusTime:     u.StatusTime,
		})
	}
	return resp, nil
}

// (GET /scheduled-maintenances/{maintenanceId})
func (h Handler) GetScheduledMaintenance(ctx context.Context, request api.GetScheduledMaintenanceRequestObject) (api.GetScheduledMaintenanceResponseObject, error) {
	result, err := h.GetScheduledMaintenanceCmd.Execute(ctx, uint(request.MaintenanceId))
	if err != nil {
		return nil, err
	}

	resp := api.GetScheduledMaintenance200JSONResponse{
		Id:                      int(result.ID),
		Title:                   result.Title,
		Status:                  result.Status,
		Impact:                  result.Impact,
		ScheduledMaintenanceUrl: result.Link,
		ProviderCreatedAt:       result.ProviderCreatedAt,
		StartsAt:                result.StartsAt,
		EndsAt:                  result.EndsAt,
		Service:                 detailServiceRef(result.Service),
		Updates:                 make([]api.TimelineUpdate, 0, len(result.Updates)),
		Components:              affectedComponents(result.Components),
	}
	for _, u := range result.Updates {
		resp.Updates = append(resp.Updates, api.TimelineUpdate{
			Status:         u.Status,
			ProviderStatus: u.ProviderStatus,
			Description:    u.Description,
			StatusTime:     u.StatusTime,
		})
	}
	return resp, nil
}
