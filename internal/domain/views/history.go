package views

import (
	"math"
	"slices"
	"time"
)

// HistoryDays is the length of the uptime window, today included.
const HistoryDays = 90

const (
	StatusUp     = "up"
	StatusDown   = "down"
	StatusNoData = "no_data"
)

// Interval is the time an incident was open. A nil End means it still is.
type Interval struct {
	Start time.Time
	End   *time.Time
}

// ServiceHistory is one service of a view with the incidents the view sees.
type ServiceHistory struct {
	Service   ServiceRef
	CreatedAt time.Time
	// FirstIncidentAt covers every stored incident, whatever the view filters.
	FirstIncidentAt *time.Time
	// Incidents holds those open at some point since HistoryStart.
	Incidents []Interval
}

type Day struct {
	Date   time.Time
	Status string
}

// HistoryStart is the first instant of the window that ends at now.
func HistoryStart(now time.Time) time.Time {
	return startOfDay(now).AddDate(0, 0, 1-HistoryDays)
}

func startOfDay(t time.Time) time.Time {
	year, month, day := t.UTC().Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// Status is down while any incident is open.
func (h ServiceHistory) Status() string {
	for _, i := range h.Incidents {
		if i.End == nil {
			return StatusDown
		}
	}
	return StatusUp
}

// coveredFrom is the first day there is anything to say about the service.
func (h ServiceHistory) coveredFrom() time.Time {
	from := h.CreatedAt
	if h.FirstIncidentAt != nil && h.FirstIncidentAt.Before(from) {
		from = *h.FirstIncidentAt
	}
	return startOfDay(from)
}

// closed returns the incidents started by now, oldest first, each with an end.
func (h ServiceHistory) closed(now time.Time) [][2]time.Time {
	spans := make([][2]time.Time, 0, len(h.Incidents))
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
		spans = append(spans, [2]time.Time{i.Start, end})
	}
	slices.SortFunc(spans, func(a, b [2]time.Time) int { return a[0].Compare(b[0]) })
	return spans
}

// Days lists the window, oldest first.
func (h ServiceHistory) Days(now time.Time) []Day {
	spans := h.closed(now)
	covered := h.coveredFrom()
	days := make([]Day, 0, HistoryDays)
	for day := HistoryStart(now); len(days) < HistoryDays; day = day.AddDate(0, 0, 1) {
		status := StatusUp
		if day.Before(covered) {
			status = StatusNoData
		}
		next := day.AddDate(0, 0, 1)
		for _, s := range spans {
			// An incident resolved at midnight does not count against the new day.
			if s[0].Before(next) && (s[1].After(day) || !s[0].Before(day)) {
				status = StatusDown
				break
			}
		}
		days = append(days, Day{Date: day, Status: status})
	}
	return days
}

// Uptime is the percentage of the covered part of the window with no open
// incident, to two decimals. Overlapping incidents count once.
func (h ServiceHistory) Uptime(now time.Time) float64 {
	from := HistoryStart(now)
	if covered := h.coveredFrom(); covered.After(from) {
		from = covered
	}
	total := now.Sub(from)
	if total <= 0 {
		return 100
	}

	var down time.Duration
	counted := from // everything before this is already accounted for
	for _, s := range h.closed(now) {
		start := s[0]
		if start.Before(counted) {
			start = counted
		}
		if s[1].After(start) {
			down += s[1].Sub(start)
			counted = s[1]
		}
	}
	return math.Round(10000*(1-float64(down)/float64(total))) / 100
}
