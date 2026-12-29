package analytics

import (
	"time"

	"go.laravel.com/date"
)

// Period is an inclusive range of a site's calendar days. Its days start at
// midnight in the site's time zone, UTC until AsOf places it in another.
type Period struct {
	From date.Date `json:"from"`
	To   date.Date `json:"to"`
	zone *time.Location
	now  time.Time
}

// LastDays is the period of n days that ends with last.
func LastDays(last date.Date, n int) Period {
	return Period{From: last.AddDays(1 - n), To: last}
}

// AsOf places p in now's time zone and leaves out everything after now, so
// a period that reaches into the running day is compared with the same
// time of day before it.
func (p Period) AsOf(now time.Time) Period {
	p.zone, p.now = now.Location(), now
	return p
}

func (p Period) Days() int {
	return p.From.DaysUntil(p.To) + 1
}

// last is the end of p at most n days long, in p's time zone.
func (p Period) last(n int) Period {
	if p.Days() > n {
		p.From = p.To.AddDays(1 - n)
	}

	return p
}

// Previous is the period of the same length that ends the day before p
// starts, cut at the same time of day as p.
func (p Period) Previous() Period {
	return p.before(p.Days())
}

// before is p as it was days earlier, cut at the same time of day. Rollups
// count whole hours, so the cut rounds to the nearest one: today at 9:40
// compares with yesterday until 10:00, today at 9:05 with yesterday until
// 9:00.
func (p Period) before(days int) Period {
	earlier := Period{From: p.From.AddDays(-days), To: p.To.AddDays(-days), zone: p.zone}
	if !p.now.IsZero() {
		earlier.now = p.now.AddDate(0, 0, -days).Round(time.Hour)
	}

	return earlier
}

// Rollups count per UTC hour, and an hour belongs to the day it starts in.
// In zones offset by half an hour a day therefore starts with the first
// whole hour after its midnight.
func (p Period) start() time.Time {
	return startOfHourAtOrAfter(p.From.In(p.location()))
}

func (p Period) end() time.Time {
	end := startOfHourAtOrAfter(p.To.AddDays(1).In(p.location()))
	if !p.now.IsZero() && p.now.Before(end) {
		return p.now.UTC()
	}

	return end
}

// timezone names the zone for ClickHouse's toDate(hour, timezone).
func (p Period) timezone() string {
	return p.location().String()
}

func (p Period) location() *time.Location {
	if p.zone == nil {
		return time.UTC
	}

	return p.zone
}

func startOfHourAtOrAfter(t time.Time) time.Time {
	hour := t.UTC().Truncate(time.Hour)
	if hour.Before(t) {
		return hour.Add(time.Hour)
	}

	return hour
}
