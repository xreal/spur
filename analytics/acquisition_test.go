package analytics_test

import (
	"testing"
	"time"

	"go.laravel.com/date"

	"app/analytics"
	"app/pkg/events"
)

var (
	googleAds = arrival{acquisition: "paid_search", source: "google", medium: "cpc", campaign: "winter", referrer: "google.com", landing: "/sale"}
	searched  = arrival{acquisition: "organic_search", referrer: "google.com", landing: "/blog/sofas"}
	typedIn   = arrival{acquisition: "direct", landing: "/"}
	clicked   = arrival{acquisition: "paid_search", click: "gclid", landing: "/sale"}
)

const landed = events.FirstEvent | events.FirstPageView

// visit tracks one visit of a session on day: it lands on its arrival's
// page, sees more pages and buys the cart, if it was given one.
func visit(site uint32, session uint64, day date.Date, how arrival, pages int, cart string) []event {
	start := day.In(time.UTC).Add(10*time.Hour + time.Duration(session)*time.Minute)
	at := func(n int) time.Time { return start.Add(time.Duration(n) * time.Second) }
	rows := []event{{site: site, session: session, at: at(0), visit: start, name: "page_view", firsts: landed, arrived: how}}
	if pages > 1 {
		rows = append(rows, event{site: site, session: session, at: at(1), visit: start, name: "page_view", firsts: events.SecondPageView, arrived: how})
	}
	if cart != "" {
		rows = append(rows,
			event{site: site, session: session, at: at(2), visit: start, name: "add_to_cart", firsts: events.FirstAddToCart, cart: cart, arrived: how},
			event{site: site, session: session, at: at(3), visit: start, name: "purchase", firsts: events.FirstPurchase, cart: cart, arrived: how},
		)
	}

	return rows
}

func order(site uint32, key string, day date.Date, gross int64) events.OrderLedgerEntry {
	return events.OrderLedgerEntry{SiteID: site, EventID: key, OrderKey: key, OccurredAt: day.In(time.UTC).Add(12 * time.Hour), Kind: events.OrderPlaced, Currency: "EUR", GrossCents: gross}
}

func refund(key string, day date.Date, amount int64) events.OrderLedgerEntry {
	return events.OrderLedgerEntry{SiteID: 7, EventID: key + "-refund", OrderKey: key, OccurredAt: day.In(time.UTC).Add(12 * time.Hour), Kind: events.OrderRefund, Currency: "EUR", RefundCents: -amount}
}

func TestSourcesCountVisitsAndTheMoneyTheirCartsBrought(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	var rows []event
	for _, v := range [][]event{
		visit(7, 1, monday, googleAds, 2, "K1"),
		visit(7, 2, monday, typedIn, 1, ""),
		visit(7, 3, tuesday, searched, 2, ""),
		visit(7, 4, tuesday, clicked, 1, ""),
		visit(8, 5, monday, googleAds, 1, "K9"),
	} {
		rows = append(rows, v...)
	}
	track(t, conn, rows...)
	must(t, clickhouse.RecordLedger(ctx, "orders", []events.OrderLedgerEntry{
		order(7, "K1", monday, 5000),
		order(7, "phone", tuesday, 900),
		order(8, "K9", monday, 7777),
	}))
	must(t, clickhouse.RecordLedger(ctx, "refunds", []events.OrderLedgerEntry{refund("K1", tuesday, 1000)}))

	read := func(by analytics.Breakdown, filter analytics.SourceFilter) analytics.Sources {
		t.Helper()
		sources, err := clickhouse.Sources(ctx, 7, "EUR", week, by, filter, 10)
		must(t, err)
		return sources
	}
	all := analytics.SourceFilter{}

	channels := read(analytics.ByChannel, all)
	equal(t, "channels", channels.Rows, []analytics.Source{
		{Key: "paid_search", Visits: analytics.Visits{Count: 2, Landed: 2, Bounced: 1, PageViews: 3, Carted: 1, Purchased: 1}, Orders: 1, Revenue: 4000},
		{Key: "direct", Visits: analytics.Visits{Count: 1, Landed: 1, Bounced: 1, PageViews: 1}},
		{Key: "organic_search", Visits: analytics.Visits{Count: 1, Landed: 1, PageViews: 2}},
	})
	// The phone order reached the ledger without a cart any visit carried.
	equal(t, "untracked", channels.Untracked, analytics.Untracked{Orders: 1, Revenue: 900})
	equal(t, "measure", channels.NetSales, false)

	equal(t, "referrers", read(analytics.ByReferrer, all).Rows, []analytics.Source{
		{Key: "google.com", Visits: analytics.Visits{Count: 2, Landed: 2, PageViews: 4, Carted: 1, Purchased: 1}, Orders: 1, Revenue: 4000},
	})
	equal(t, "campaigns", read(analytics.ByCampaign, all).Rows, []analytics.Source{
		{Key: "winter", Source: "google", Medium: "cpc", Visits: analytics.Visits{Count: 1, Landed: 1, PageViews: 2, Carted: 1, Purchased: 1}, Orders: 1, Revenue: 4000},
		{Key: "", Source: "gclid", Visits: analytics.Visits{Count: 1, Landed: 1, Bounced: 1, PageViews: 1}},
	})
	equal(t, "landing pages", read(analytics.ByLanding, all).Rows, []analytics.Source{
		{Key: "/sale", Visits: analytics.Visits{Count: 2, Landed: 2, Bounced: 1, PageViews: 3, Carted: 1, Purchased: 1}, Orders: 1, Revenue: 4000},
		{Key: "/", Visits: analytics.Visits{Count: 1, Landed: 1, Bounced: 1, PageViews: 1}},
		{Key: "/blog/sofas", Visits: analytics.Visits{Count: 1, Landed: 1, PageViews: 2}},
	})

	paid := read(analytics.ByLanding, analytics.SourceFilter{Acquisition: events.PaidSearch, Landing: "/sa"})
	equal(t, "paid landing pages", len(paid.Rows), 1)
	equal(t, "nobody knows where untracked orders came from", paid.Untracked, analytics.Untracked{})
	equal(t, "nothing on phones", read(analytics.ByChannel, analytics.SourceFilter{Device: analytics.Mobile}).Rows, []analytics.Source{})
	equal(t, "a path narrows landing pages only", read(analytics.ByReferrer, analytics.SourceFilter{Landing: "/blog"}).Filter, all)
}

func TestAnOrderCountsForTheSourceOfAVisitBeforeThePeriod(t *testing.T) {
	clickhouse, conn := open(t)
	track(t, conn, visit(7, 1, monday.AddDays(-3), googleAds, 1, "K1")...)
	must(t, clickhouse.RecordLedger(t.Context(), "orders", []events.OrderLedgerEntry{order(7, "K1", tuesday, 5000)}))

	sources, err := clickhouse.Sources(t.Context(), 7, "EUR", week, analytics.ByChannel, analytics.SourceFilter{}, 10)
	must(t, err)

	equal(t, "channels", sources.Rows, []analytics.Source{{Key: "paid_search", Orders: 1, Revenue: 5000}})
}

func TestChannelRevenueSplitsEachDaysMoney(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	track(t, conn, append(visit(7, 1, monday, googleAds, 1, "K1"), visit(7, 2, monday, searched, 1, "K2")...)...)
	itemized := func(entry events.OrderLedgerEntry, sales events.Sales) events.OrderLedgerEntry {
		if !entry.Itemize(sales) {
			t.Fatalf("%s: sales %+v don't add up", entry.EventID, sales)
		}
		return entry
	}
	must(t, clickhouse.RecordLedger(ctx, "orders", []events.OrderLedgerEntry{
		itemized(order(7, "K1", monday, 5950), events.Sales{Gross: 5000, Tax: 950}),
		itemized(order(7, "K2", tuesday, 1190), events.Sales{Gross: 1000, Tax: 190}),
		itemized(order(7, "phone", tuesday, 2380), events.Sales{Gross: 2000, Tax: 380}),
	}))

	revenue, err := clickhouse.ChannelRevenue(ctx, 7, "EUR", week, analytics.SourceFilter{})
	must(t, err)

	equal(t, "net sales", revenue.NetSales, true)
	equal(t, "channels", revenue.Channels, []analytics.ChannelSeries{
		{Key: "paid_search", Total: 5000, Days: []int64{5000, 0}},
		{Key: "", Total: 2000, Days: []int64{0, 2000}},
		{Key: "organic_search", Total: 1000, Days: []int64{0, 1000}},
	})

	organic, err := clickhouse.ChannelRevenue(ctx, 7, "EUR", week, analytics.SourceFilter{Acquisition: events.OrganicSearch})
	must(t, err)
	equal(t, "organic only", organic.Channels, []analytics.ChannelSeries{{Key: "organic_search", Total: 1000, Days: []int64{0, 1000}}})
}
