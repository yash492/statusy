package atlassian_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yash492/statusy/internal/adapter/collector"
	"github.com/yash492/statusy/internal/adapter/collector/atlassian"
	"github.com/yash492/statusy/internal/adapter/collector/registry"
	"github.com/yash492/statusy/internal/domain/incidents"
	"github.com/yash492/statusy/internal/domain/statuspage"
)

// newestOnly stands for a provider that reads incidents.json.
type newestOnly struct {
	statuspage.StatusPageProvider
	url string
	id  uint
}

func (p newestOnly) ID() uint                 { return p.id }
func (p newestOnly) GetStatuspageUrl() string { return p.url }
func (p newestOnly) NewWithServiceID(id uint) statuspage.StatusPageProvider {
	p.id = id
	return p
}
func (p newestOnly) ScrapIncidents() ([]incidents.Incident, error) {
	return []incidents.Incident{{ProviderID: "new"}}, nil
}

func TestOpenIncidentsBeyondTheNewestAreRead(t *testing.T) {
	broken := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case broken:
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/api/v2/incidents/unresolved.json":
			_, _ = w.Write([]byte(`{"incidents":[{"id":"new"},{"id":"old","incident_updates":[{"id":"u","status":"investigating"}]}]}`))
		case r.URL.Path == "/api/v2/incidents/gone.json":
			_, _ = w.Write([]byte(`{"incident":{"id":"gone","incident_updates":[{"id":"u","status":"resolved"}]}}`))
		case r.URL.Path == "/api/v2/incidents/empty.json":
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	atlassian.Register("open-test", collector.NewClient(), newestOnly{url: server.URL})
	provider := registry.GetAll()["open-test"].NewWithServiceID(3)
	require.Equal(t, uint(3), provider.ID())

	list, err := provider.ScrapIncidents()
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, "new", list[0].ProviderID)
	assert.Equal(t, "old", list[1].ProviderID)
	assert.Len(t, list[1].Updates, 1)

	fetcher, ok := provider.(statuspage.IncidentFetcher)
	require.True(t, ok)
	one, err := fetcher.ScrapIncident("gone")
	require.NoError(t, err)
	assert.Equal(t, "resolved", one.Updates[0].Status)
	for _, id := range []string{"empty", "deleted"} {
		_, err = fetcher.ScrapIncident(id)
		assert.Error(t, err, id)
	}

	broken = true
	list, err = provider.ScrapIncidents()
	assert.Error(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "new", list[0].ProviderID)
}
