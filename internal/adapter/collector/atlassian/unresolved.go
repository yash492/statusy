package atlassian

import (
	"fmt"

	"github.com/yash492/statusy/internal/adapter/collector/registry"
	"github.com/yash492/statusy/internal/domain/incidents"
	"github.com/yash492/statusy/internal/domain/statuspage"
	"resty.dev/v3"
)

// openProvider makes up for incidents.json, which only lists the newest 50 incidents.
type openProvider struct {
	statuspage.StatusPageProvider
	client *resty.Client
}

var _ statuspage.IncidentFetcher = openProvider{}

// Register registers a provider of an Atlassian Statuspage, so that older incidents are read too.
func Register(slug string, client *resty.Client, provider statuspage.StatusPageProvider) {
	registry.Register(slug, openProvider{provider, client})
}

func (p openProvider) NewWithServiceID(id uint) statuspage.StatusPageProvider {
	p.StatusPageProvider = p.StatusPageProvider.NewWithServiceID(id)
	return p
}

// ScrapIncidents adds the open incidents to the newest ones. When only the open
// ones cannot be read, it returns the newest ones along with the error.
func (p openProvider) ScrapIncidents() ([]incidents.Incident, error) {
	list, err := p.StatusPageProvider.ScrapIncidents()
	if err != nil {
		return list, err
	}

	var req IncidentReq
	if _, err := p.client.R().SetResult(&req).Get(p.GetStatuspageUrl() + "/api/v2/incidents/unresolved.json"); err != nil {
		return list, err
	}

	listed := make(map[string]bool, len(list))
	for _, incident := range list {
		listed[incident.ProviderID] = true
	}
	for _, incident := range FetchIncidentsHelper(req) {
		if !listed[incident.ProviderID] {
			list = append(list, incident)
		}
	}
	return list, nil
}

func (p openProvider) ScrapIncident(providerID string) (incidents.Incident, error) {
	var req struct {
		Incident Incident `json:"incident"`
	}
	_, err := p.client.R().SetResult(&req).SetPathParam("id", providerID).
		Get(p.GetStatuspageUrl() + "/api/v2/incidents/{id}.json")
	if err != nil {
		return incidents.Incident{}, err
	}
	if req.Incident.ID != providerID {
		return incidents.Incident{}, fmt.Errorf("asked for incident %q, got %q", providerID, req.Incident.ID)
	}
	return FetchIncidentsHelper(IncidentReq{Incidents: []Incident{req.Incident}})[0], nil
}
