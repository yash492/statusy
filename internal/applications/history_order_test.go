package applications_test

// Tests of the order of a service's history. They need STATUSY_TEST_DATABASE_URL
// and TRUNCATE services.

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestHistoryListsOpenEventsFirst(t *testing.T) {
	e := newEnv(t)
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	admin := e.setup()
	service := e.insert("INSERT INTO services (name, slug) VALUES ('s', 's')")
	now := time.Now().UTC().Truncate(time.Second)
	const day = 24 * time.Hour

	// titles reads the pages of 10 one after the other.
	titles := func(path, key string) (all []string) {
		for page := 1; page <= 2; page++ {
			for _, item := range list(admin.expect(200, "GET", fmt.Sprintf("/api/statuspages/s/%s?page_number=%d", path, page), nil).json(t)[key]) {
				all = append(all, item["title"].(string))
			}
		}
		return all
	}

	incident := func(title string, age time.Duration, resolved bool) {
		id := e.insert("INSERT INTO incidents (title, link, service_id, provider_id, provider_created_at, is_resolved) VALUES ($1, 'https://x', $2, $1, $3, $4)",
			title, service, now.Add(-age), resolved)
		e.exec("INSERT INTO incident_updates (incident_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'd', 'x', 'investigating', $2, $3)", id, now, title)
	}
	incident("open since long ago", 100*day, false)
	// These all started together, so only the id can order them.
	var resolved []string
	for i := range 10 {
		title := fmt.Sprintf("resolved %d", i)
		incident(title, day, true)
		resolved = append([]string{title}, resolved...)
	}
	incident("open lately", 2*day, false)
	assert.Equal(t, append([]string{"open lately", "open since long ago"}, resolved...), titles("incidents", "incidents"))

	// Created in the reverse of the wanted order, so creation time cannot pass for it.
	maintenance := func(title, status string, start, end time.Duration, created int) {
		id := e.insert("INSERT INTO scheduled_maintenances (title, link, service_id, provider_id, starts_at, ends_at, provider_created_at) VALUES ($1, 'https://x', $2, $1, $3, $4, $5)",
			title, service, now.Add(start), now.Add(end), now.Add(time.Duration(created)*time.Minute))
		// An earlier update must not decide the status.
		e.exec("INSERT INTO scheduled_maintenance_updates (scheduled_maintenance_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'd', 'x', 'scheduled', $2, $3)", id, now.Add(-day), title+" first")
		e.exec("INSERT INTO scheduled_maintenance_updates (scheduled_maintenance_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'd', 'x', $2, $3, $4)", id, status, now, title+" last")
	}
	maintenance("ongoing", "in_progress", -time.Hour, time.Hour, 1)
	maintenance("soon", "scheduled", day, 2*day, 2)
	maintenance("later", "scheduled", 5*day, 6*day, 3)
	maintenance("completed early", "completed", 3*day, 4*day, 4)
	maintenance("just over", "scheduled", -2*day, -day, 5)
	maintenance("long over", "completed", -9*day, -8*day, 6)
	maintenance("overrunning", "verifying", -3*time.Hour, -2*time.Hour, 7)
	assert.Equal(t, []string{"overrunning", "ongoing", "soon", "later", "completed early", "just over", "long over"},
		titles("schedule-maintenances", "scheduled_maintenances"))
}
