package analytics_test

import (
	"testing"
	"time"

	"app/analytics"
	"app/pkg/events"
)

// Ten past midnight: the last half hour began on the day before.
var liveNow = time.Date(2026, time.December, 1, 0, 10, 30, 0, time.UTC)

func TestLiveCountsTheLastHalfHour(t *testing.T) {
	clickhouse, conn := open(t)
	ago := func(d time.Duration) time.Time { return liveNow.Add(-d) }
	german := visitor{country: "DE"}
	austrian := visitor{country: "AT"}
	arrive(t, conn, "",
		stop{site: 7, session: 1, at: ago(2 * time.Minute), name: "page_view", path: "/", acquisition: "direct", who: german},
		stop{site: 7, session: 1, at: ago(time.Minute), name: "product_view", path: "/sora", sku: "SR-108", acquisition: "direct", who: german},
		stop{site: 7, session: 1, at: ago(50 * time.Second), name: "add_to_cart", path: "/sora", sku: "SR-108", cart: "K1", acquisition: "direct", who: german},
		stop{site: 7, session: 2, at: ago(20 * time.Minute), name: "page_view", path: "/sale", acquisition: "paid_search", who: austrian},
		stop{site: 7, session: 2, at: ago(19 * time.Minute), name: "add_to_cart", path: "/sale", cart: "K2", acquisition: "paid_search", who: austrian},
		stop{site: 7, session: 2, at: ago(18 * time.Minute), name: "purchase", path: "/thanks", cart: "K2", acquisition: "paid_search", who: austrian},
		stop{site: 7, session: 3, at: ago(40 * time.Minute), name: "page_view", path: "/gone", acquisition: "email", who: german},
		stop{site: 7, session: 4, at: ago(10 * time.Second), name: "page_view", path: "/", acquisition: "direct", who: german},
		stop{site: 8, session: 9, at: ago(time.Minute), name: "page_view", path: "/neighbour", acquisition: "email", who: austrian},
	)

	live, err := clickhouse.Live(t.Context(), 7, "EUR", liveNow, 5)
	must(t, err)

	equal(t, "now", live.Activity, analytics.Activity{At: liveNow, Active: 2, Visitors: 3, Carts: 1})
	minutes := make([]uint64, analytics.LiveMinutes)
	// From 23:41 on: the purchase visit at 23:50, the cart's visitor from 00:08, the newest at 00:10.
	minutes[9], minutes[10], minutes[11], minutes[27], minutes[28], minutes[29] = 1, 1, 1, 1, 1, 1
	equal(t, "per minute", live.Minutes, minutes)
	equal(t, "pages", live.Pages, []analytics.LiveCount{{Key: "/", Visitors: 2}, {Key: "/sale", Visitors: 1}})
	equal(t, "products", live.Products, []analytics.LiveCount{{Key: "SR-108", Visitors: 1}})
	equal(t, "sources", live.Sources, []analytics.LiveCount{{Key: "direct", Visitors: 2}, {Key: "paid_search", Visitors: 1}})
	equal(t, "countries", live.Countries, []analytics.LiveCount{{Key: "DE", Visitors: 2}, {Key: "AT", Visitors: 1}})
}

func TestTheLastArrivalIsTheSitesNewestEventOfTheLastHalfHour(t *testing.T) {
	clickhouse, conn := open(t)
	ago := func(d time.Duration) time.Time { return liveNow.Add(-d) }
	arrive(t, conn, "",
		stop{site: 7, session: 1, at: ago(40 * time.Minute), name: "page_view", path: "/gone"},
		stop{site: 7, session: 1, at: ago(3 * time.Minute), name: "page_view", path: "/sora"},
		stop{site: 7, session: 2, at: ago(time.Minute), name: "add_to_cart", path: "/cart"},
		stop{site: 8, session: 9, at: ago(10 * time.Second), name: "page_view", path: "/neighbour"},
	)

	arrival, err := clickhouse.LastArrival(t.Context(), 7, liveNow)
	must(t, err)
	equal(t, "latest", *arrival, analytics.Arrival{Name: "add_to_cart", Path: "/cart", At: ago(time.Minute).Truncate(time.Second)})

	quiet, err := clickhouse.LastArrival(t.Context(), 9, liveNow)
	must(t, err)
	equal(t, "none", quiet, nil)
}

func TestRecentOrdersOfASmallShopSpanADayAgainstTheWeekBefore(t *testing.T) {
	clickhouse, _ := open(t)
	ctx := t.Context()
	day := 24 * time.Hour
	ago := func(d time.Duration) time.Time { return liveNow.Add(-d) }
	refund := events.OrderLedgerEntry{SiteID: 7, EventID: "now-refund", OrderKey: "now", OccurredAt: ago(10 * time.Minute), Kind: events.OrderRefund, Currency: "EUR", RefundCents: -5000}
	entries := []events.OrderLedgerEntry{
		placed(7, "now", ago(30*time.Minute), 5000),
		placed(7, "yesterday", ago(day+30*time.Minute), 3000),
		placed(7, "three-days", ago(3*day+10*time.Hour), 1400),
		placed(7, "too-old", ago(8*day), 9999),
		inCurrency("USD", placed(7, "dollars", ago(time.Minute), 9999)),
		placed(8, "neighbour", ago(time.Minute), 9999),
		refund,
	}
	must(t, clickhouse.RecordLedger(ctx, "batch", entries))
	must(t, clickhouse.RecordLedger(ctx, "batch", entries))

	recent, err := clickhouse.RecentOrders(ctx, 7, "EUR", liveNow)
	must(t, err)

	equal(t, "window", recent.Minutes, 24*60)
	equal(t, "measure", recent.NetSales, false)
	equal(t, "buckets", len(recent.Buckets), 12)
	equal(t, "first bucket", recent.Buckets[0].Start, ago(day))
	// Two hours a bucket: half an hour ago is in the last, ten hours before now in the seventh.
	equal(t, "last two hours", recent.Buckets[11], analytics.OrderBucket{
		Start: ago(2 * time.Hour), Orders: 1, Money: 5000, UsualOrders: 1.0 / 7, UsualMoney: 3000.0 / 7,
	})
	equal(t, "ten hours ago", recent.Buckets[6], analytics.OrderBucket{
		Start: ago(12 * time.Hour), UsualOrders: 1.0 / 7, UsualMoney: 1400.0 / 7,
	})
}

func TestRecentOrdersOfABusierShopSpanFewerHours(t *testing.T) {
	clickhouse, _ := open(t)
	// 144 orders a day: three in each half hour.
	var entries []events.OrderLedgerEntry
	for i := range 7 * 144 {
		at := liveNow.Truncate(time.Hour).Add(-time.Duration(i+1) * 10 * time.Minute)
		entries = append(entries, placed(7, at.Format(time.RFC3339), at, 1000))
	}
	must(t, clickhouse.RecordLedger(t.Context(), "week", entries))

	recent, err := clickhouse.RecentOrders(t.Context(), 7, "EUR", liveNow)
	must(t, err)

	equal(t, "window", recent.Minutes, 6*60)
	equal(t, "half an hour a bucket", recent.Buckets[1].Start.Sub(recent.Buckets[0].Start), 30*time.Minute)
}
