package views

import (
	"math"
	"slices"
	"time"

	"github.com/yash492/statusy/internal/domain/incidents"
)

// HistoryDays is the length of the uptime window, today included.
const HistoryDays = 90

const (
	StatusUp     = "up"
	StatusDown   = "down"
	StatusNoData = "no_data"
	// StatusPartial is an incident that is minor or leaves out some of what the view watches.
	StatusPartial = "partial"
)

// Interval is the time an incident was open. A nil End means it still is.
type Interval struct {
	ID       uint
	Title    string
	Start    time.Time
	End      *time.Time
	Severity incidents.Severity
	// Groups are the component groups affected among those the view watches.
	Groups []int
}

// ServiceHistory is one service of a view with the incidents the view sees.
type ServiceHistory struct {
	Service   ServiceRef
	CreatedAt time.Time
	// FirstIncidentAt covers every stored incident, whatever the view filters.
	FirstIncidentAt *time.Time
	// GroupCount is how many component groups the view watches, wholly or in part.
	GroupCount int
	// NoData is set while nothing at all is stored for the service, whatever the view filters:
	// no component, incident or maintenance.
	NoData bool
	// Incidents holds those open at some point since HistoryStart.
	Incidents []Interval
}

// Day has the status of the incidents that started on it, earliest first.
type Day struct {
	Date      time.Time
	Status    string
	Incidents []Interval
}

// HistoryStart is the first instant of the window that ends at now.
func HistoryStart(now time.Time) time.Time {
	return startOfDay(now).AddDate(0, 0, 1-HistoryDays)
}

func startOfDay(t time.Time) time.Time {
	year, month, day := t.UTC().Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// impact is how much of what the view watches of the service is down, from 0 to 1.
func (h ServiceHistory) impact(during []Interval) float64 {
	regions := map[int]struct{}{}
	for _, i := range during {
		if i.Severity == incidents.SeverityMinor {
			continue
		}
		if i.Severity != incidents.SeverityMajor || len(i.Groups) == 0 {
			return 1
		}
		for _, g := range i.Groups {
			regions[g] = struct{}{}
		}
	}
	if len(regions) == 0 {
		return 0
	}
	return min(1, float64(len(regions))/float64(max(1, h.GroupCount)))
}

func (h ServiceHistory) statusOf(during []Interval) string {
	switch {
	case len(during) == 0:
		return StatusUp
	case h.impact(during) == 1:
		return StatusDown
	default:
		return StatusPartial
	}
}

// Status is down while everything the view watches is, and partial while any incident is open.
func (h ServiceHistory) Status() string {
	if h.NoData {
		return StatusNoData
	}
	var open []Interval
	for _, i := range h.Incidents {
		if i.End == nil {
			open = append(open, i)
		}
	}
	return h.statusOf(open)
}

// coveredFrom is the first day there is anything to say about the service.
func (h ServiceHistory) coveredFrom() time.Time {
	from := h.CreatedAt
	if h.FirstIncidentAt != nil && h.FirstIncidentAt.Before(from) {
		from = *h.FirstIncidentAt
	}
	return startOfDay(from)
}

// closed returns the incidents started by now, each with an end.
func (h ServiceHistory) closed(now time.Time) []Interval {
	spans := make([]Interval, 0, len(h.Incidents))
	for _, i := range h.Incidents {
		if i.Start.After(now) {
			continue
		}
		end := now
		if i.End != nil {
			end = *i.End
		}
		if end.Before(i.Start) {
			end = i.Start
		}
		i.End = &end
		spans = append(spans, i)
	}
	return spans
}

// Days lists the window, oldest first. An incident counts only on the day it started.
func (h ServiceHistory) Days(now time.Time) []Day {
	started := map[time.Time][]Interval{}
	for _, i := range h.Incidents {
		if !i.Start.After(now) {
			day := startOfDay(i.Start)
			started[day] = append(started[day], i)
		}
	}
	covered := h.coveredFrom()
	days := make([]Day, 0, HistoryDays)
	for day := HistoryStart(now); len(days) < HistoryDays; day = day.AddDate(0, 0, 1) {
		today := started[day]
		slices.SortFunc(today, func(a, b Interval) int { return a.Start.Compare(b.Start) })
		status := h.statusOf(today)
		if h.NoData || len(today) == 0 && day.Before(covered) {
			status = StatusNoData
		}
		days = append(days, Day{Date: day, Status: status, Incidents: today})
	}
	return days
}

// UptimeDays is how many days of the window Uptime covers, today included.
func (h ServiceHistory) UptimeDays(now time.Time) int {
	days := int(startOfDay(now).Sub(h.coveredFrom())/(24*time.Hour)) + 1
	return min(max(days, 1), HistoryDays)
}

// Uptime is the percentage of the covered part of the window with no outage, to two decimals.
// Overlapping incidents count once, and one that affects some groups counts for that share.
func (h ServiceHistory) Uptime(now time.Time) float64 {
	from := HistoryStart(now)
	if covered := h.coveredFrom(); covered.After(from) {
		from = covered
	}
	total := now.Sub(from)
	if total <= 0 {
		return 100
	}

	// Between two of these moments the open incidents stay the same.
	spans := h.closed(now)
	moments := []time.Time{from, now}
	for _, s := range spans {
		for _, t := range []time.Time{s.Start, *s.End} {
			if t.After(from) && t.Before(now) {
				moments = append(moments, t)
			}
		}
	}
	slices.SortFunc(moments, time.Time.Compare)

	var down float64
	var open []Interval
	for i, start := range moments[:len(moments)-1] {
		end := moments[i+1]
		if !end.After(start) {
			continue
		}
		open = open[:0]
		for _, s := range spans {
			if !s.Start.After(start) && !s.End.Before(end) {
				open = append(open, s)
			}
		}
		down += h.impact(open) * float64(end.Sub(start))
	}
	return math.Round(10000*(1-down/float64(total))) / 100
}

// StatusCounts is how many services of a view have each status.
type StatusCounts struct {
	Total, Up, Partial, Down int
}

func CountStatuses(histories []ServiceHistory) StatusCounts {
	counts := StatusCounts{Total: len(histories)}
	for _, h := range histories {
		switch h.Status() {
		case StatusDown:
			counts.Down++
		case StatusPartial:
			counts.Partial++
		case StatusUp:
			counts.Up++
		}
	}
	return counts
}
