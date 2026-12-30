package views

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServiceHistory(t *testing.T) {
	now := time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC)
	at := func(day, hour int) time.Time { return time.Date(2026, 6, day, hour, 0, 0, 0, time.UTC) }
	span := func(start, end time.Time) Interval { return Interval{Start: start, End: &end} }
	// Covered: June 21 00:00 to now, 228 hours.
	history := func(incidents ...Interval) ServiceHistory {
		return ServiceHistory{CreatedAt: at(21, 9), Incidents: incidents}
	}
	statuses := func(h ServiceHistory) map[string]string {
		days := h.Days(now)
		require.Len(t, days, HistoryDays)
		assert.Equal(t, "2026-04-02", days[0].Date.Format(time.DateOnly))
		assert.Equal(t, "2026-06-30", days[89].Date.Format(time.DateOnly))
		result := map[string]string{}
		for _, d := range days {
			result[d.Date.Format("01-02")] = d.Status
		}
		return result
	}

	quiet := history()
	assert.Equal(t, 100.0, quiet.Uptime(now))
	assert.Equal(t, StatusUp, quiet.Status())
	assert.Equal(t, StatusNoData, statuses(quiet)["06-20"])
	assert.Equal(t, StatusUp, statuses(quiet)["06-21"])

	// Overlapping incidents count once: 22:00 to 06:00 is 8 of 228 hours.
	overlapping := history(span(at(23, 0), at(23, 6)), span(at(22, 22), at(23, 2)), span(at(23, 1), at(23, 3)))
	assert.Equal(t, 96.49, overlapping.Uptime(now))
	assert.Equal(t, StatusDown, statuses(overlapping)["06-22"])
	assert.Equal(t, StatusDown, statuses(overlapping)["06-23"])
	assert.Equal(t, StatusUp, statuses(overlapping)["06-24"])

	// Resolved at midnight leaves the new day alone.
	midnight := history(span(at(24, 23), at(25, 0)))
	assert.Equal(t, StatusUp, statuses(midnight)["06-25"])

	open := history(Interval{Start: at(30, 0)})
	assert.Equal(t, StatusDown, open.Status())
	assert.Equal(t, 94.74, open.Uptime(now))

	// An incident older than the service extends what is covered, and one
	// that began before the window only counts from its start.
	old := at(1, 0).AddDate(-1, 0, 0)
	long := history(span(old, HistoryStart(now).Add(24*time.Hour)))
	long.FirstIncidentAt = &old
	assert.Equal(t, StatusDown, statuses(long)["04-02"])
	assert.Equal(t, StatusUp, statuses(long)["04-03"])
	assert.Equal(t, 98.88, long.Uptime(now))
}
