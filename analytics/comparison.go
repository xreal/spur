package analytics

import (
	"slices"
	"time"

	"go.laravel.com/date"
)

// Comparison names an earlier stretch of the same length that a period is
// held against.
type Comparison string

const (
	PeriodBefore Comparison = "previous"
	WeekBefore   Comparison = "week"
	MonthBefore  Comparison = "month"
	YearBefore   Comparison = "year"
)

// Comparisons lists what a period can fairly be held against, the nearest
// first. But for the period right before it, each lies whole weeks back,
// so weekdays always meet the same weekdays.
func (p Period) Comparisons() []Comparison {
	switch {
	case p.Days() == 1:
		return []Comparison{PeriodBefore, WeekBefore, MonthBefore, YearBefore}
	case p.Days() < 28:
		return []Comparison{PeriodBefore, MonthBefore, YearBefore}
	}

	return []Comparison{PeriodBefore, YearBefore}
}

// Offers reports whether p can be held against c.
func (p Period) Offers(c Comparison) bool {
	return slices.Contains(p.Comparisons(), c)
}

// Against is the period c names for p, cut at the same time of day as p.
func (p Period) Against(c Comparison) Period {
	switch c {
	case WeekBefore:
		return p.before(7)
	case MonthBefore:
		return p.before(28)
	case YearBefore:
		return p.before(364)
	}

	return p.Previous()
}

// Running is how far the clock got on the day a period ends with, in hours
// of the site's clock. Until rounds to the nearest hour, where comparisons
// are cut; Complete counts the hours that are over.
type Running struct {
	Until    int `json:"until"`
	Complete int `json:"complete"`
}

// running is nil once the last day of p is over.
func (p Period) running() *Running {
	if p.now.IsZero() || date.Of(p.now) != p.To {
		return nil
	}

	hours := func(at time.Time) int {
		if date.Of(at) != p.To {
			return hoursPerDay
		}
		return at.Hour()
	}

	return &Running{Until: hours(p.now.Round(time.Hour)), Complete: p.now.Truncate(time.Hour).Hour()}
}

// whole is p to the end of its last day, whatever the time.
func (p Period) whole() Period {
	p.now = time.Time{}

	return p
}
