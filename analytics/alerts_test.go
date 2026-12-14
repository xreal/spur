package analytics_test

import (
	"testing"
	"time"

	"app/analytics"
	"app/pkg/events"
)

func TestAnOrderGapComparesTheSameHoursOfFourWeeks(t *testing.T) {
	clickhouse, _ := open(t)
	// Monday 14:20: the window is 11:00 to now, the hour running now included.
	now := monday.In(time.UTC).Add(14*time.Hour + 20*time.Minute)
	weeksAgo := func(weeks int, hour, minute int) time.Time {
		return monday.AddDays(-7 * weeks).In(time.UTC).Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
	}
	order := func(id string, site uint32, at time.Time) events.OrderLedgerEntry {
		return events.OrderLedgerEntry{SiteID: site, EventID: id, OrderKey: id, OccurredAt: at, Kind: events.OrderPlaced, Currency: "EUR", GrossCents: 1000}
	}

	must(t, clickhouse.RecordLedger(t.Context(), "batch", []events.OrderLedgerEntry{
		order("usual-1", 7, weeksAgo(1, 11, 0)),
		order("usual-2", 7, weeksAgo(2, 12, 30)),
		order("usual-3", 7, weeksAgo(2, 12, 40)),
		order("usual-4", 7, weeksAgo(4, 13, 59)),
		// The hours around the window are other hours of the week.
		order("before-window", 7, weeksAgo(1, 10, 59)),
		order("the-hour-now-a-week-ago", 7, weeksAgo(1, 14, 0)),
		order("today", 7, weeksAgo(0, 12, 10)),
		order("just-now", 7, weeksAgo(0, 14, 5)),
		order("neighbour", 8, weeksAgo(0, 13, 0)),
	}))

	gap, err := clickhouse.OrderGap(t.Context(), 7, now, 3)
	must(t, err)

	equal(t, "orders", gap.Orders, int64(2))
	equal(t, "expected", gap.Expected, 1.0)
	if !gap.LastOrder.Equal(weeksAgo(0, 14, 0)) {
		t.Errorf("last order: got %v, want the hour running now", gap.LastOrder)
	}

	quiet, err := clickhouse.OrderGap(t.Context(), 9, now, 3)
	must(t, err)
	equal(t, "a shop without orders", quiet, analytics.OrderGap{})
}

func TestAConversionShiftLeavesOutTheLastHour(t *testing.T) {
	clickhouse, conn := open(t)
	// Monday 14:20: the day ends at 13:00, so a visit from 13:10 may still buy.
	now := monday.In(time.UTC).Add(14*time.Hour + 20*time.Minute)
	at := func(days int, hour, minute int) time.Time {
		return monday.AddDays(days).In(time.UTC).Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
	}
	landed := events.FirstEvent | events.FirstPageView
	visit := func(site uint32, session uint64, start time.Time) event {
		return event{site: site, at: start, visit: start, name: "page_view", session: session, firsts: landed}
	}
	purchase := func(site uint32, session uint64, start time.Time) event {
		return event{site: site, at: start.Add(5 * time.Minute), visit: start, name: "purchase", session: session, firsts: events.FirstPurchase}
	}

	track(t, conn,
		visit(7, 1, at(-1, 13, 0)),
		visit(7, 2, at(0, 12, 30)), purchase(7, 2, at(0, 12, 30)),
		visit(7, 3, at(0, 13, 10)), purchase(7, 3, at(0, 13, 10)),
		visit(7, 4, at(-14, 9, 0)), purchase(7, 4, at(-14, 9, 0)),
		visit(7, 5, at(-14, 9, 30)), purchase(7, 5, at(-14, 9, 30)),
		visit(7, 6, at(-20, 18, 0)),
		visit(7, 7, at(-30, 18, 0)), purchase(7, 7, at(-30, 18, 0)),
		visit(8, 8, at(0, 12, 0)),
	)

	shift, err := clickhouse.ConversionShift(t.Context(), 7, now)
	must(t, err)

	equal(t, "shift", shift, analytics.ConversionShift{Visits: 2, Purchases: 1, BaselineVisits: 3, BaselinePurchases: 2})
	equal(t, "rate", shift.Rate(), 0.5)
	equal(t, "baseline rate", shift.BaselineRate(), 2.0/3)
}
