package httphandler

import (
	"context"
	"time"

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

// (GET /views/{publicId}/overview)
func (h Handler) GetViewOverview(ctx context.Context, request api.GetViewOverviewRequestObject) (api.GetViewOverviewResponseObject, error) {
	result, err := h.GetViewOverviewCmd.Execute(ctx, request.PublicId)
	if err != nil {
		return nil, err
	}

	resp := api.GetViewOverview200JSONResponse{
		TotalCount:           int(result.TotalCount),
		UpCount:              int(result.UpCount),
		DownCount:            int(result.DownCount),
		ActiveIncidents:      make([]api.ActiveIncident, 0, len(result.ActiveIncidents)),
		UpcomingMaintenances: make([]api.UpcomingMaintenance, 0, len(result.UpcomingMaintenances)),
	}
	for _, i := range result.ActiveIncidents {
		resp.ActiveIncidents = append(resp.ActiveIncidents, api.ActiveIncident{
			Id:        int(i.ID),
			Title:     i.Title,
			Status:    i.Status,
			StartedAt: i.StartedAt,
			Service:   serviceRef(i.Service),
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
		Service:   serviceRef(result.Service),
		Status:    result.Status,
		Uptime90d: result.Uptime,
		Days:      make([]api.HistoryDay, 0, len(result.Days)),
	}
	for _, d := range result.Days {
		resp.Days = append(resp.Days, api.HistoryDay{Date: d.Date.Format(time.DateOnly), Status: d.Status})
	}
	return resp, nil
}
