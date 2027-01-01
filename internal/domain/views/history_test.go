package views

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yash492/statusy/internal/domain/incidents"
)

func TestServiceHistory(t *testing.T) {
	now := time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC)
	at := func(day, hour int) time.Time { return time.Date(2026, 6, day, hour, 0, 0, 0, time.UTC) }
	span := func(start, end time.Time) Interval { return Interval{Start: start, End: &end} }
	// Covered: June 21 00:00 to now, 228 hours.
	history := func(intervals ...Interval) ServiceHistory {
		return ServiceHistory{CreatedAt: at(21, 9), Incidents: intervals}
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
	assert.Equal(t, 10, quiet.UptimeDays(now))
	assert.Equal(t, 1, ServiceHistory{CreatedAt: now}.UptimeDays(now))
	assert.Equal(t, StatusUp, quiet.Status())
	assert.Equal(t, StatusNoData, statuses(quiet)["06-20"])
	assert.Equal(t, StatusUp, statuses(quiet)["06-21"])

	// Overlapping incidents count once: 22:00 to 06:00 is 8 of 228 hours.
	overlapping := history(span(at(23, 0), at(23, 6)), span(at(22, 22), at(23, 2)), span(at(23, 1), at(23, 3)))
	assert.Equal(t, 96.49, overlapping.Uptime(now))
	assert.Equal(t, StatusDown, statuses(overlapping)["06-22"])
	assert.Equal(t, StatusDown, statuses(overlapping)["06-23"])
	assert.Equal(t, []Interval{overlapping.Incidents[0], overlapping.Incidents[2]}, overlapping.Days(now)[HistoryDays-8].Incidents)
	assert.Equal(t, StatusUp, statuses(overlapping)["06-24"])

	// An incident marks only the day it started, however long it stays open.
	for _, days := range []ServiceHistory{history(span(at(24, 23), at(27, 5))), history(Interval{Start: at(24, 23)})} {
		assert.Equal(t, StatusDown, statuses(days)["06-24"])
		for _, later := range []string{"06-25", "06-26", "06-27", "06-30"} {
			assert.Equal(t, StatusUp, statuses(days)[later], later)
		}
	}

	open := history(Interval{Start: at(30, 0)})
	assert.Equal(t, StatusDown, open.Status())
	assert.Equal(t, 94.74, open.Uptime(now))

	// An incident older than the service extends what is covered, and one
	// that began before the window lowers the uptime but marks no day.
	old := at(1, 0).AddDate(-1, 0, 0)
	long := history(span(old, HistoryStart(now).Add(24*time.Hour)))
	long.FirstIncidentAt = &old
	assert.Equal(t, StatusUp, statuses(long)["04-02"])
	assert.Equal(t, StatusUp, statuses(long)["04-03"])
	assert.Equal(t, 98.88, long.Uptime(now))
	assert.Equal(t, 90, long.UptimeDays(now))
}

func TestServiceHistoryWithoutData(t *testing.T) {
	now := time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC)
	unread := ServiceHistory{CreatedAt: now.AddDate(0, 0, -10), NoData: true}

	assert.Equal(t, StatusNoData, unread.Status())
	for _, d := range unread.Days(now) {
		assert.Equal(t, StatusNoData, d.Status, d.Date)
	}
	assert.Equal(t, StatusCounts{Total: 2, Up: 1}, CountStatuses([]ServiceHistory{unread, {}}))
}

func TestServiceHistoryWithSeverity(t *testing.T) {
	now := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)
	ago := func(days int) time.Time { return now.AddDate(0, 0, -days) }
	incident := func(severity incidents.Severity, from, to int, groups ...int) Interval {
		i := Interval{Start: ago(from), Severity: severity, Groups: groups}
		if to > 0 {
			end := ago(to)
			i.End = &end
		}
		return i
	}
	// Ten covered days.
	history := func(groups int, intervals ...Interval) ServiceHistory {
		return ServiceHistory{CreatedAt: ago(10), GroupCount: groups, Incidents: intervals}
	}
	for name, tt := range map[string]struct {
		history  ServiceHistory
		status   string
		firstDay string
		uptime   float64
	}{
		"minor":                       {history(4, incident(incidents.SeverityMinor, 5, 0, 1)), StatusPartial, StatusPartial, 100},
		"one of four regions":         {history(4, incident(incidents.SeverityMajor, 10, 0, 1)), StatusPartial, StatusPartial, 75},
		"the only region watched":     {history(1, incident(incidents.SeverityMajor, 5, 0, 1)), StatusDown, StatusDown, 50},
		"same region twice":           {history(4, incident(incidents.SeverityMajor, 10, 0, 1), incident(incidents.SeverityMajor, 10, 0, 1)), StatusPartial, StatusPartial, 75},
		"overlap in different places": {history(4, incident(incidents.SeverityMajor, 10, 0, 1), incident(incidents.SeverityMajor, 5, 0, 2)), StatusPartial, StatusPartial, 62.5},
		"all regions":                 {history(2, incident(incidents.SeverityMajor, 10, 0, 1), incident(incidents.SeverityMajor, 10, 0, 2)), StatusDown, StatusDown, 0},
		"unknown severity":            {history(4, incident("", 5, 0, 1)), StatusDown, StatusDown, 50},
		"no components listed":        {history(4, incident(incidents.SeverityMajor, 5, 0)), StatusDown, StatusDown, 50},
		"over":                        {history(4, incident(incidents.SeverityMajor, 6, 4, 1)), StatusUp, StatusPartial, 95},
	} {
		assert.Equal(t, tt.status, tt.history.Status(), name)
		days := tt.history.Days(now)
		first := slices.IndexFunc(days, func(d Day) bool { return len(d.Incidents) > 0 })
		assert.Equal(t, tt.firstDay, days[first].Status, name)
		assert.Equal(t, tt.uptime, tt.history.Uptime(now), name)
	}
}
