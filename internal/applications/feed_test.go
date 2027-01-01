package applications_test

// Tests of the RSS and Atom feeds. They need STATUSY_TEST_DATABASE_URL and
// TRUNCATE services.

import (
	"encoding/xml"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFeeds(t *testing.T) {
	e := newEnv(t)
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	service := e.insert("INSERT INTO services (name, slug, url) VALUES ('Acme', 'acme', 'https://status.acme.test')")
	e.insert("INSERT INTO services (name, slug, url) VALUES ('Quiet', 'quiet', 'https://status.quiet.test')")
	start := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

	incident := e.insert("INSERT INTO incidents (title, link, service_id, provider_id, provider_created_at) VALUES ('API <errors> & timeouts', 'https://status.acme.test/i/1', $1, 'i1', $2)", service, start)
	update := func(status, text, providerID string, at time.Time) {
		e.exec("INSERT INTO incident_updates (incident_id, description, provider_status, status, status_time, provider_id) VALUES ($1, $2, 'x', $3, $4, $5)", incident, text, status, at, providerID)
	}
	update("investigating", "<script>alert(1)</script>", "u1", start)
	update("resolved", "Fixed in v1\\.2\nThanks", "u2", start.Add(3*time.Hour))
	component := e.insert("INSERT INTO components (name, service_id, provider_id) VALUES ('Gateway', $1, 'c1')", service)
	e.exec("INSERT INTO incident_components (incident_id, component_id) VALUES ($1, $2)", incident, component)

	maintenance := e.insert("INSERT INTO scheduled_maintenances (title, link, service_id, provider_id, starts_at, ends_at, provider_created_at) VALUES ('Database upgrade', 'https://status.acme.test/m/1', $1, 'm1', $2, $3, $4)",
		service, start.Add(24*time.Hour), start.Add(25*time.Hour), start.Add(time.Hour))
	e.exec("INSERT INTO scheduled_maintenance_updates (scheduled_maintenance_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'Planned', 'x', 'scheduled', $2, 'mu1')", maintenance, start.Add(time.Hour))

	// Feed readers have no session.
	reader := e.client()

	res := reader.expect(200, "GET", "/api/statuspages/acme/feed.rss", nil)
	assert.Equal(t, "application/rss+xml; charset=utf-8", res.header.Get("Content-Type"))
	var rss struct {
		Version string `xml:"version,attr"`
		Title   string `xml:"channel>title"`
		Link    string `xml:"channel>link"`
		Items   []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			GUID        string `xml:"guid"`
			PubDate     string `xml:"pubDate"`
			Description string `xml:"description"`
		} `xml:"channel>item"`
	}
	require.NoError(t, xml.Unmarshal([]byte(res.body), &rss), res.body)
	assert.Equal(t, "2.0", rss.Version)
	assert.Equal(t, "Acme status", rss.Title)
	assert.Equal(t, "https://status.acme.test", rss.Link)
	require.Len(t, rss.Items, 2)
	// The incident started first but was updated last.
	first := rss.Items[0]
	assert.Equal(t, "Incident: API <errors> & timeouts", first.Title)
	assert.Equal(t, "https://status.acme.test/i/1", first.Link)
	assert.Equal(t, "Sun, 01 Mar 2026 10:00:00 +0000", first.PubDate)
	assert.Equal(t, "<p><strong>Affected components</strong></p><ul><li>Gateway</li></ul>"+
		"<p><strong>Resolved</strong> (1 Mar 2026 13:00 UTC)<br>Fixed in v1.2<br>Thanks</p>"+
		"<p><strong>Investigating</strong> (1 Mar 2026 10:00 UTC)<br>&lt;script&gt;alert(1)&lt;/script&gt;</p>", first.Description)
	assert.Equal(t, "Maintenance: Database upgrade", rss.Items[1].Title)
	assert.Contains(t, rss.Items[1].Description, "Window: 2 Mar 2026 10:00 UTC to 2 Mar 2026 11:00 UTC")

	type atomFeed struct {
		XMLName xml.Name `xml:"http://www.w3.org/2005/Atom feed"`
		ID      string   `xml:"id"`
		Updated string   `xml:"updated"`
		Author  string   `xml:"author>name"`
		Entries []struct {
			ID      string `xml:"id"`
			Updated string `xml:"updated"`
		} `xml:"entry"`
	}
	res = reader.expect(200, "GET", "/api/statuspages/acme/feed.atom", nil)
	assert.Equal(t, "application/atom+xml; charset=utf-8", res.header.Get("Content-Type"))
	var atom atomFeed
	require.NoError(t, xml.Unmarshal([]byte(res.body), &atom), res.body)
	assert.Equal(t, "tag:statusy,2026:feed/acme", atom.ID)
	assert.Equal(t, "Acme", atom.Author)
	assert.Equal(t, "2026-03-01T13:00:00Z", atom.Updated)
	require.Len(t, atom.Entries, 2)
	assert.Equal(t, rss.Items[0].GUID, atom.Entries[0].ID)
	assert.Equal(t, "2026-03-01T13:00:00Z", atom.Entries[0].Updated)

	// A service with no events still has a valid feed.
	var empty atomFeed
	require.NoError(t, xml.Unmarshal([]byte(reader.expect(200, "GET", "/api/statuspages/quiet/feed.atom", nil).body), &empty))
	assert.Empty(t, empty.Entries)
	assert.NotEmpty(t, empty.Updated)
	reader.expect(200, "GET", "/api/statuspages/quiet/feed.rss", nil)

	reader.expect(404, "GET", "/api/statuspages/nope/feed.rss", nil)
	reader.expect(404, "GET", "/api/statuspages/nope/feed.atom", nil)
}
