package analytics_test

import (
	"testing"
	"time"

	"go.laravel.com/date"

	"app/analytics"
	"app/pkg/events"
)

func TestARunningDayMeetsEarlierDaysAtTheSameHour(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	berlin := zone(t, "Europe/Berlin")
	lastTuesday := tuesday.AddDays(-7)
	at := func(day, hour, minute int) time.Time {
		return tuesday.AddDays(day).In(berlin).Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
	}
	order := func(id string, at time.Time, gross int64) events.OrderLedgerEntry {
		return events.OrderLedgerEntry{SiteID: 7, EventID: id, OrderKey: id, OccurredAt: at, Kind: events.OrderPlaced, Currency: "EUR", GrossCents: gross}
	}
	track(t, conn,
		event{site: 7, at: at(0, 8, 30), visit: at(0, 8, 30), name: "page_view", session: 1, firsts: events.FirstEvent | events.FirstPageView},
		// The same visitor an hour later is one more of the hour, not of the day.
		event{site: 7, at: at(0, 9, 20), name: "purchase", session: 1},
		event{site: 7, at: at(0, 9, 30), name: "page_view", session: 2},
		event{site: 7, at: at(-1, 8, 30), name: "page_view", session: 3},
		event{site: 7, at: at(-1, 15, 0), name: "page_view", session: 4},
		event{site: 7, at: at(-7, 0, 10), name: "page_view", session: 5},
		event{site: 8, at: at(0, 8, 30), name: "page_view", session: 6},
	)
	must(t, clickhouse.RecordLedger(ctx, "batch", []events.OrderLedgerEntry{
		order("today", at(0, 9, 20), 2000),
		order("yesterday-morning", at(-1, 8, 30), 1000),
		order("yesterday-afternoon", at(-1, 15, 0), 9000),
		order("last-week", at(-7, 9, 59), 700),
	}))

	today := analytics.Period{From: tuesday, To: tuesday}.AsOf(at(0, 9, 40))
	overview, err := clickhouse.Overview(ctx, 7, "EUR", today, []analytics.Comparison{analytics.PeriodBefore, analytics.WeekBefore})
	must(t, err)

	equal(t, "hourly", overview.Hourly, true)
	equal(t, "running", overview.Running, &analytics.Running{Until: 10, Complete: 9})
	equal(t, "today", overview.Current.Totals, analytics.Totals{
		Gross: 2000, Revenue: 2000, Orders: 1, Visitors: 2, Converted: 1, Visits: analytics.Visits{Count: 1, Landed: 1, Bounced: 1, PageViews: 1},
	})
	equal(t, "hours", len(overview.Current.Slots), 24)
	reached := func(stretch analytics.Stretch, hour int) []uint64 {
		slot := stretch.Slots[hour]
		return []uint64{slot.Visitors, slot.Reached.Visitors, slot.Reached.Converted}
	}
	equal(t, "at 8", reached(overview.Current, 8), []uint64{1, 1, 0})
	equal(t, "at 9", reached(overview.Current, 9), []uint64{2, 2, 1})

	yesterday, week := overview.Against[0], overview.Against[1]
	equal(t, "yesterday until 10:00", yesterday.Totals, analytics.Totals{Gross: 1000, Revenue: 1000, Orders: 1, Visitors: 1})
	equal(t, "yesterday goes on", yesterday.Slots[15].Revenue, int64(9000))
	equal(t, "yesterday by midnight", reached(yesterday.Stretch, 23), []uint64{0, 2, 0})
	equal(t, "last tuesday", week.Period.From, lastTuesday)
	equal(t, "last tuesday until 10:00", week.Totals, analytics.Totals{Gross: 700, Revenue: 700, Orders: 1, Visitors: 1})
}

func TestARunningDayIsComparedFromItsFirstMinuteToItsLast(t *testing.T) {
	clickhouse, conn := open(t)
	berlin := zone(t, "Europe/Berlin")
	at := func(day, hour, minute int) time.Time {
		return time.Date(2026, time.November, 3+day, hour, minute, 0, 0, berlin)
	}
	track(t, conn,
		event{site: 7, at: at(-1, 0, 5), name: "page_view", session: 1},
		event{site: 7, at: at(-1, 23, 55), name: "page_view", session: 2},
		// Clocks went back on October 25: 02:30 came twice.
		event{site: 7, at: at(-9, 1, 30).Add(time.Hour), name: "page_view", session: 3},
		event{site: 7, at: at(-9, 1, 30).Add(2 * time.Hour), name: "page_view", session: 4},
		event{site: 7, at: at(-9, 3, 30), name: "page_view", session: 5},
	)

	before := func(now time.Time, comparison analytics.Comparison) analytics.Totals {
		t.Helper()
		day := date.Of(now)
		overview, err := clickhouse.Overview(t.Context(), 7, "EUR", analytics.Period{From: day, To: day}.AsOf(now), []analytics.Comparison{comparison})
		must(t, err)
		equal(t, "hours", len(overview.Against[0].Slots), 24)
		return overview.Against[0].Totals
	}

	equal(t, "just after midnight", before(at(0, 0, 10), analytics.PeriodBefore).Visitors, uint64(0))
	equal(t, "just before midnight", before(at(0, 23, 50), analytics.PeriodBefore).Visitors, uint64(2))
	equal(t, "against the longer day", before(at(-2, 3, 10), analytics.WeekBefore).Visitors, uint64(2))
}

func TestDaysOfALongerPeriodReachEachVisitorOnce(t *testing.T) {
	clickhouse, conn := open(t)
	track(t, conn,
		event{site: 7, day: monday, name: "page_view", session: 1},
		event{site: 7, day: tuesday, name: "page_view", session: 1},
		event{site: 7, day: tuesday, name: "page_view", session: 2},
		event{site: 7, day: monday.AddDays(-28), name: "page_view", session: 3},
	)

	overview, err := clickhouse.Overview(t.Context(), 7, "EUR", week, []analytics.Comparison{analytics.MonthBefore})
	must(t, err)

	equal(t, "slots", len(overview.Current.Slots), 2)
	equal(t, "running", overview.Running, nil)
	equal(t, "tuesday", []uint64{overview.Current.Slots[1].Visitors, overview.Current.Slots[1].Reached.Visitors}, []uint64{2, 2})
	equal(t, "visitors", overview.Current.Totals.Visitors, uint64(2))
	equal(t, "four weeks earlier", overview.Against[0].Totals.Visitors, uint64(1))
	equal(t, "nothing sold is itemized", overview.Against[0].Totals.Sales, &analytics.Sales{})
}

func TestChannelsRankByMoneyAndNeverMixTwoKindsOfIt(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	landing := func(at time.Time, session uint64, channel, cart string) event {
		return event{site: 7, at: at, visit: at, name: "add_to_cart", session: session, cart: cart, firsts: events.FirstEvent, arrived: arrival{acquisition: channel}}
	}
	morning := monday.In(time.UTC).Add(9 * time.Hour)
	before := monday.AddDays(-1).In(time.UTC).Add(9 * time.Hour)
	track(t, conn,
		landing(morning, 1, "direct", "c1"),
		landing(morning, 2, "direct", "c2"),
		landing(morning, 3, "email", "c3"),
		landing(before, 4, "email", "c4"),
	)
	sold := events.OrderLedgerEntry{SiteID: 7, EventID: "a", OrderKey: "c3", OccurredAt: morning, Kind: events.OrderPlaced, Currency: "EUR", GrossCents: 1190}
	if !sold.Itemize(events.Sales{Gross: 1000, Tax: 190}) {
		t.Fatal("the sales don't add up")
	}
	must(t, clickhouse.RecordLedger(ctx, "batch", []events.OrderLedgerEntry{
		sold,
		{SiteID: 7, EventID: "b", OrderKey: "c4", OccurredAt: before, Kind: events.OrderPlaced, Currency: "EUR", GrossCents: 500},
	}))

	day := analytics.Period{From: monday, To: monday}
	channels, err := clickhouse.Channels(ctx, 7, "EUR", day, []analytics.Period{day.Against(analytics.PeriodBefore), day.Against(analytics.WeekBefore)})
	must(t, err)

	equal(t, "net sales", channels.NetSales, true)
	equal(t, "channels", []string{channels.Rows[0].Key, channels.Rows[1].Key}, []string{"email", "direct"})
	equal(t, "email", channels.Rows[0].Revenue, int64(1000))
	none := int64(0)
	// Yesterday's order never split its money, so its sum is no net sales to compare with.
	equal(t, "email before", channels.Rows[0].Against, []analytics.ChannelBefore{{Visits: 1, Orders: 1}, {Revenue: &none}})
}
