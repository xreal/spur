package analytics_test

import (
	"testing"
	"time"

	"go.laravel.com/date"

	"app/analytics"
)

func TestThePreviousPeriodIsAsLongAndEndsTheDayBefore(t *testing.T) {
	day := func(month time.Month, d int) date.Date { return date.Date{Year: 2026, Month: month, Day: d} }

	equal(t, "week", analytics.Period{From: day(3, 2), To: day(3, 8)}.Previous(), analytics.Period{From: day(2, 23), To: day(3, 1)})
	equal(t, "single day", analytics.Period{From: day(3, 1), To: day(3, 1)}.Previous(), analytics.Period{From: day(2, 28), To: day(2, 28)})
	equal(t, "last 30 days", analytics.LastDays(day(12, 12), 30), analytics.Period{From: day(11, 13), To: day(12, 12)})
}
