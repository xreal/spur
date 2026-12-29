package analytics_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"go.laravel.com/date"

	"app/analytics"
	"app/clickhouse/chtest"
	"app/pkg/events"
	"app/webhooks/orbcart"
	"app/webhooks/orbcart/orbcarttest"
)

var (
	monday  = date.Date{Year: 2026, Month: time.November, Day: 2}
	tuesday = monday.AddDays(1)
	week    = analytics.Period{From: monday, To: tuesday}
)

func open(t *testing.T) (*analytics.ClickHouse, driver.Conn) {
	t.Helper()
	url, conn := chtest.Database(t)
	clickhouse, err := analytics.Open(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = clickhouse.Close() })

	return clickhouse, conn
}

func TestRevenueAfterRefundsCountsEveryDeliveryOnce(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	at := func(day date.Date) time.Time { return day.In(time.UTC).Add(9 * time.Hour) }
	entry := func(id string, site uint32, day date.Date, kind events.LedgerKind, currency string, gross, refund int64) events.OrderLedgerEntry {
		return events.OrderLedgerEntry{SiteID: site, EventID: id, OrderKey: id, OccurredAt: at(day), Kind: kind, Currency: currency, GrossCents: gross, RefundCents: refund}
	}

	orders := []events.OrderLedgerEntry{
		entry("earlier", 7, monday.AddDays(-1), events.OrderPlaced, "EUR", 1000, 0),
		entry("a", 7, monday, events.OrderPlaced, "EUR", 5000, 0),
		entry("b", 7, monday, events.OrderPlaced, "EUR", 3000, 0),
		entry("dollars", 7, monday, events.OrderPlaced, "USD", 9999, 0),
		entry("neighbour", 8, monday, events.OrderPlaced, "EUR", 7777, 0),
	}
	reversals := []events.OrderLedgerEntry{
		entry("a-partial-refund", 7, tuesday, events.OrderRefund, "EUR", 0, -1200),
		entry("b-cancelled", 7, tuesday, events.OrderCancel, "EUR", 0, -3000),
	}
	reversals[1].CancelsOrder = true
	must(t, clickhouse.RecordLedger(ctx, "batch-orders", orders))
	must(t, clickhouse.RecordLedger(ctx, "batch-reversals", reversals))
	// A redelivered batch whose acknowledgement got lost carries its token again.
	must(t, clickhouse.RecordLedger(ctx, "batch-reversals", reversals))

	pulse, err := clickhouse.Pulse(ctx, 7, "EUR", week)
	must(t, err)

	equal(t, "current", pulse.Current, analytics.Totals{Gross: 8000, Refunds: 4200, Revenue: 3800, Orders: 2})
	equal(t, "previous", pulse.Previous, analytics.Totals{Gross: 1000, Revenue: 1000, Orders: 1})
	equal(t, "monday", pulse.Days[0].Current, analytics.Totals{Gross: 8000, Revenue: 8000, Orders: 2})
	// The cancellation takes back b's money on its own day, never b's order.
	equal(t, "tuesday", pulse.Days[1].Current, analytics.Totals{Refunds: 4200, Revenue: -4200})
	equal(t, "day before monday", pulse.Days[1].Previous, analytics.Totals{Gross: 1000, Revenue: 1000, Orders: 1})
	equal(t, "dates", []date.Date{pulse.Days[0].Date, pulse.Days[1].Date}, []date.Date{monday, tuesday})

	equal(t, "canceled orders", canceledOrders(t, conn, 7), int64(1))
}

func TestNetSalesSplitWhatBuyersPaidAndGaveBack(t *testing.T) {
	clickhouse, _ := open(t)
	ctx := t.Context()
	saturday, sunday := monday.AddDays(-2), monday.AddDays(-1)
	itemized := func(id string, day date.Date, kind events.LedgerKind, money int64, sales events.Sales) events.OrderLedgerEntry {
		entry := events.OrderLedgerEntry{SiteID: 7, EventID: id, OrderKey: id, OccurredAt: day.In(time.UTC).Add(9 * time.Hour), Kind: kind, Currency: "EUR"}
		if kind == events.OrderPlaced {
			entry.GrossCents = money
		} else {
			entry.RefundCents = -money
		}
		if !entry.Itemize(sales) {
			t.Fatalf("%s: sales %+v don't add up to %d", id, sales, money)
		}
		return entry
	}

	must(t, clickhouse.RecordLedger(ctx, "batch-orders", []events.OrderLedgerEntry{
		// 100.00 of goods less 10.00 off, 4.90 shipping and 18.03 VAT.
		itemized("a", monday, events.OrderPlaced, 11293, events.Sales{Gross: 10000, Discounts: 1000, Shipping: 490, Tax: 1803}),
		itemized("b", monday, events.OrderPlaced, 5950, events.Sales{Gross: 5000, Tax: 950}),
		itemized("earlier", saturday, events.OrderPlaced, 1190, events.Sales{Gross: 1000, Tax: 190}),
		// Booked before shops told the split: the money is known, its sales are not.
		{SiteID: 7, EventID: "old", OrderKey: "old", OccurredAt: sunday.In(time.UTC), Kind: events.OrderPlaced, Currency: "EUR", GrossCents: 1000},
	}))
	reversals := []events.OrderLedgerEntry{
		// Three mugs of a's ten go back: 33.00 less their 3.00 share of the discount, plus 5.70 VAT.
		itemized("a-partial-refund", tuesday, events.OrderRefund, 3570, events.Sales{Gross: 3300, Discounts: 300, Tax: 570}),
		itemized("b-cancelled", tuesday, events.OrderCancel, 5950, events.Sales{Gross: 5000, Tax: 950}),
	}
	must(t, clickhouse.RecordLedger(ctx, "batch-reversals", reversals))
	must(t, clickhouse.RecordLedger(ctx, "batch-reversals", reversals))

	pulse, err := clickhouse.Pulse(ctx, 7, "EUR", week)
	must(t, err)

	equal(t, "monday", pulse.Days[0].Current, analytics.Totals{
		Gross: 17243, Revenue: 17243, Orders: 2,
		Sales: &analytics.Sales{Gross: 15000, Discounts: 1000, Net: 14000, Shipping: 490, Tax: 2753},
	})
	// Returns take back the goods on their own day; the orders and their gross sales stay on Monday's.
	equal(t, "tuesday", pulse.Days[1].Current, analytics.Totals{
		Refunds: 9520, Revenue: -9520,
		Sales: &analytics.Sales{Returns: 8000, Net: -8000, Tax: -1520},
	})
	equal(t, "period", pulse.Current, analytics.Totals{
		Gross: 17243, Refunds: 9520, Revenue: 7723, Orders: 2,
		Sales: &analytics.Sales{Gross: 15000, Discounts: 1000, Returns: 8000, Net: 6000, Shipping: 490, Tax: 1233},
	})
	equal(t, "total sales are the revenue", pulse.Current.Sales.Net+pulse.Current.Sales.Shipping+pulse.Current.Sales.Tax, pulse.Current.Revenue)

	// One unitemized entry hides the sales of its day and its period, never another day's.
	equal(t, "saturday", pulse.Days[0].Previous.Sales, &analytics.Sales{Gross: 1000, Net: 1000, Tax: 190})
	equal(t, "sunday", pulse.Days[1].Previous, analytics.Totals{Gross: 1000, Revenue: 1000, Orders: 1})
	equal(t, "previous period", pulse.Previous, analytics.Totals{Gross: 2190, Revenue: 2190, Orders: 2})
}

func TestACancellationBeforeCaptureLowersNetSalesOnce(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	december := date.Date{Year: 2026, Month: time.December, Day: 12}
	day := analytics.Period{From: december, To: december}
	booked := func(payloads ...string) []events.OrderLedgerEntry {
		t.Helper()
		var entries []events.OrderLedgerEntry
		for _, payload := range payloads {
			event, err := orbcart.Parse([]byte(payload))
			must(t, err)
			entry, books, err := event.Entry(7)
			must(t, err)
			if books {
				entries = append(entries, entry)
			}
		}
		return entries
	}

	must(t, clickhouse.RecordLedger(ctx, "batch-order", booked(orbcarttest.Order)))
	sock := booked(orbcarttest.CanceledSock)
	must(t, clickhouse.RecordLedger(ctx, "batch-sock", sock))
	// The outbox sends a batch again when ClickHouse's acknowledgement got lost.
	must(t, clickhouse.RecordLedger(ctx, "batch-sock", sock))

	pulse, err := clickhouse.Pulse(ctx, 7, "EUR", day)
	must(t, err)
	// One pair of socks was never collected: 15.56 of goods and 2.95 VAT come off.
	equal(t, "after the socks", pulse.Current, analytics.Totals{
		Gross: 22787, Refunds: 1851, Revenue: 20936, Orders: 1,
		Sales: &analytics.Sales{Gross: 20143, Discounts: 1410, Returns: 1556, Net: 17177, Shipping: 416, Tax: 3343},
	})
	equal(t, "canceled orders after the socks", canceledOrders(t, conn, 7), int64(0))

	rest := booked(orbcarttest.CanceledRest, orbcarttest.Released)
	must(t, clickhouse.RecordLedger(ctx, "batch-rest", rest))
	must(t, clickhouse.RecordLedger(ctx, "batch-rest", rest))

	pulse, err = clickhouse.Pulse(ctx, 7, "EUR", day)
	must(t, err)
	// The released Payment takes nothing off that the cancellations did not.
	equal(t, "canceled whole", pulse.Current, analytics.Totals{
		Gross: 22787, Refunds: 22787, Revenue: 0, Orders: 1,
		Sales: &analytics.Sales{Gross: 20143, Discounts: 1410, Returns: 18733, Net: 0, Shipping: 0, Tax: 0},
	})
	equal(t, "canceled orders", canceledOrders(t, conn, 7), int64(1))
}

// canceledOrders reads the rollup no report shows yet.
func canceledOrders(t *testing.T, conn driver.Conn, site uint32) int64 {
	t.Helper()
	var canceled int64
	must(t, conn.QueryRow(t.Context(), `SELECT sum(canceled_orders) FROM revenue_hourly WHERE site_id = ?`, site).Scan(&canceled))
	return canceled
}

func TestVisitorsOfAPeriodAreMergedNotSummed(t *testing.T) {
	clickhouse, conn := open(t)
	track(t, conn,
		event{site: 7, day: monday, name: "page_view", session: 1},
		event{site: 7, day: tuesday, name: "page_view", session: 1},
		event{site: 7, day: tuesday, name: "page_view", session: 2},
		event{site: 7, day: monday.AddDays(-1), name: "page_view", session: 3},
		event{site: 8, day: monday, name: "page_view", session: 4},
	)

	pulse, err := clickhouse.Pulse(t.Context(), 7, "EUR", week)
	must(t, err)

	equal(t, "visitors", pulse.Current.Visitors, uint64(2))
	equal(t, "visitors per day", []uint64{pulse.Days[0].Current.Visitors, pulse.Days[1].Current.Visitors}, []uint64{1, 2})
	equal(t, "previous visitors", pulse.Previous.Visitors, uint64(1))
}

func TestVisitsCountOnTheDayTheyBegan(t *testing.T) {
	clickhouse, conn := open(t)
	late := monday.In(time.UTC).Add(23*time.Hour + 50*time.Minute)
	morning := tuesday.In(time.UTC).Add(10 * time.Hour)
	sunday := monday.AddDays(-1).In(time.UTC)
	minutes := func(at time.Time, n int) time.Time { return at.Add(time.Duration(n) * time.Minute) }
	landed := events.FirstEvent | events.FirstPageView
	track(t, conn,
		// One visit from Monday night into Tuesday counts on Monday.
		event{site: 7, at: late, visit: late, name: "page_view", session: 1, firsts: landed},
		event{site: 7, at: minutes(late, 5), visit: late, name: "product_view", session: 1, firsts: events.FirstProductView},
		event{site: 7, at: minutes(late, 20), visit: late, name: "page_view", session: 1, firsts: events.SecondPageView},
		event{site: 7, at: minutes(late, 25), visit: late, name: "add_to_cart", session: 1, firsts: events.FirstAddToCart},
		event{site: 7, at: minutes(late, 26), visit: late, name: "add_to_cart", session: 1},
		event{site: 7, at: minutes(late, 30), visit: late, name: "engagement", session: 1, engaged: 30_000},
		// The same session comes back and leaves after one page.
		event{site: 7, at: morning, visit: morning, name: "page_view", session: 1, firsts: landed},
		event{site: 7, at: minutes(morning, 1), visit: morning, name: "engagement", session: 1, engaged: 5_000},
		// A visit without page views never lands.
		event{site: 7, at: morning, visit: morning, name: "add_to_cart", session: 2, firsts: events.FirstEvent | events.FirstAddToCart},
		event{site: 7, at: minutes(morning, 4), visit: morning, name: "begin_checkout", session: 2, firsts: events.FirstCheckout},
		event{site: 7, at: minutes(morning, 9), visit: morning, name: "purchase", session: 2, firsts: events.FirstPurchase},
		event{site: 7, at: sunday, visit: sunday, name: "page_view", session: 3, firsts: landed},
		event{site: 7, at: morning, name: "page_view", session: 4},
		event{site: 8, at: morning, visit: morning, name: "page_view", session: 5, firsts: landed},
	)

	pulse, err := clickhouse.Pulse(t.Context(), 7, "EUR", week)
	must(t, err)

	equal(t, "monday", pulse.Days[0].Current.Visits, analytics.Visits{
		Count: 1, Landed: 1, PageViews: 2, EngagedMillis: 30_000, Viewed: 1, Carted: 1,
	})
	equal(t, "tuesday", pulse.Days[1].Current.Visits, analytics.Visits{
		Count: 2, Landed: 1, Bounced: 1, PageViews: 1, EngagedMillis: 5_000, Carted: 1, CheckedOut: 1, Purchased: 1,
	})
	equal(t, "period", pulse.Current.Visits, analytics.Visits{
		Count: 3, Landed: 2, Bounced: 1, PageViews: 3, EngagedMillis: 35_000, Viewed: 1, Carted: 2, CheckedOut: 1, Purchased: 1,
	})
	equal(t, "previous", pulse.Previous.Visits, analytics.Visits{Count: 1, Landed: 1, Bounced: 1, PageViews: 1})
}

func TestConversionCountsVisitorsWhoBoughtInATrackedSession(t *testing.T) {
	clickhouse, conn := open(t)
	track(t, conn,
		event{site: 7, day: monday, name: "page_view", session: 1},
		event{site: 7, day: monday, name: "purchase", session: 1},
		event{site: 7, day: tuesday, name: "purchase", session: 1},
		event{site: 7, day: tuesday, name: "page_view", session: 2},
		event{site: 7, day: tuesday, name: "page_view", session: 3},
		event{site: 7, day: monday.AddDays(-1), name: "purchase", session: 4},
		event{site: 8, day: monday, name: "purchase", session: 5},
	)
	// An order from a session Spur never saw books money, not a converted visitor.
	must(t, clickhouse.RecordLedger(t.Context(), "batch", []events.OrderLedgerEntry{
		{SiteID: 7, EventID: "phone-order", OrderKey: "p", OccurredAt: monday.In(time.UTC), Kind: events.OrderPlaced, Currency: "EUR", GrossCents: 900},
	}))

	pulse, err := clickhouse.Pulse(t.Context(), 7, "EUR", week)
	must(t, err)

	equal(t, "period", []uint64{pulse.Current.Visitors, pulse.Current.Converted}, []uint64{3, 1})
	equal(t, "converted per day", []uint64{pulse.Days[0].Current.Converted, pulse.Days[1].Current.Converted}, []uint64{1, 1})
	equal(t, "previous", []uint64{pulse.Previous.Visitors, pulse.Previous.Converted}, []uint64{1, 1})
	equal(t, "orders", pulse.Current.Orders, int64(1))
}

func TestSearchTextNeedsTwoSessionsADay(t *testing.T) {
	clickhouse, conn := open(t)
	track(t, conn,
		event{site: 7, day: monday, name: "search", session: 1, query: "whispered once"},
		event{site: 7, day: monday, name: "search", session: 1, query: "whispered once"},
		event{site: 7, day: tuesday, name: "search", session: 2, query: "whispered once"},
		event{site: 7, day: monday, name: "search", session: 1, query: "sofa bed"},
		event{site: 7, day: monday, name: "search", session: 2, query: "sofa bed"},
		event{site: 7, day: monday, name: "search", session: 1, query: "lamp", results: 12},
		event{site: 7, day: monday, name: "search", session: 2, query: "lamp", results: 12},
		event{site: 8, day: monday, name: "search", session: 3, query: "neighbour"},
		event{site: 8, day: monday, name: "search", session: 4, query: "neighbour"},
	)

	searches, err := clickhouse.ZeroResultSearches(t.Context(), 7, week, 10)
	must(t, err)

	equal(t, "searches without results", searches, []analytics.ZeroResultSearch{{Query: "sofa bed", Searches: 2}})
}

func TestTopProductsRankByUnitsThenViewsBesideEarlierPeriods(t *testing.T) {
	clickhouse, conn := open(t)
	track(t, conn,
		event{site: 7, day: monday, name: "product_view", session: 1, sku: "MUG", stock: 2},
		event{site: 7, day: tuesday, name: "product_view", session: 2, sku: "MUG", stock: 1},
		event{site: 7, day: tuesday, name: "add_to_cart", session: 2, sku: "MUG"},
		event{site: 7, day: monday, name: "product_view", session: 1, sku: "CUP"},
		event{site: 7, day: tuesday, name: "purchase", session: 2, sku: "BOWL", quantity: 3},
		event{site: 7, day: monday.AddDays(-1), name: "product_view", session: 1, sku: "CUP"},
		event{site: 7, day: monday.AddDays(-1), name: "product_view", session: 1, sku: "GONE"},
		event{site: 7, day: monday.AddDays(-28), name: "purchase", session: 1, sku: "BOWL", quantity: 2},
		event{site: 8, day: monday, name: "product_view", session: 3, sku: "TEAPOT"},
		event{site: 8, day: monday.AddDays(-1), name: "product_view", session: 3, sku: "MUG"},
	)

	against := []analytics.Period{week.Against(analytics.PeriodBefore), week.Against(analytics.MonthBefore)}
	products, err := clickhouse.TopProducts(t.Context(), 7, week, against, 5)
	must(t, err)

	equal(t, "products", products, []analytics.TopProduct{
		{ProductActivity: analytics.ProductActivity{SKU: "BOWL", Units: 3}, Against: []analytics.ProductTotals{{}, {Units: 2}}},
		{ProductActivity: analytics.ProductActivity{SKU: "MUG", Views: 2, Carts: 1, Unavailable: 1}, Against: []analytics.ProductTotals{{}, {}}},
		{ProductActivity: analytics.ProductActivity{SKU: "CUP", Views: 1}, Against: []analytics.ProductTotals{{Views: 1}, {}}},
	})
}

func TestDaysStartAtMidnightInTheSitesZone(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	berlin := zone(t, "Europe/Berlin")
	// 23:30 UTC on Monday is half past midnight on Tuesday in Berlin.
	late := monday.In(time.UTC).Add(23*time.Hour + 30*time.Minute)
	track(t, conn,
		event{site: 7, at: late, name: "page_view", session: 1},
		event{site: 7, at: late, name: "product_view", session: 1, sku: "MUG"},
		event{site: 7, at: late, name: "search", session: 1, query: "sofa bed"},
		event{site: 7, at: late, name: "search", session: 2, query: "sofa bed"},
	)
	must(t, clickhouse.RecordLedger(ctx, "batch", []events.OrderLedgerEntry{
		{SiteID: 7, EventID: "late", OrderKey: "late", OccurredAt: late, Kind: events.OrderPlaced, Currency: "EUR", GrossCents: 500},
	}))

	tuesdayInBerlin := analytics.Period{From: tuesday, To: tuesday}.AsOf(tuesday.In(berlin).AddDate(0, 0, 7))
	pulse, err := clickhouse.Pulse(ctx, 7, "EUR", tuesdayInBerlin)
	must(t, err)
	products, err := clickhouse.TopProducts(ctx, 7, tuesdayInBerlin, nil, 5)
	must(t, err)
	searches, err := clickhouse.ZeroResultSearches(ctx, 7, tuesdayInBerlin, 5)
	must(t, err)

	equal(t, "tuesday in Berlin", pulse.Days[0].Current, analytics.Totals{Gross: 500, Revenue: 500, Orders: 1, Visitors: 2})
	equal(t, "monday in Berlin", pulse.Previous, analytics.Totals{Sales: &analytics.Sales{}})
	equal(t, "products", products, []analytics.TopProduct{{ProductActivity: analytics.ProductActivity{SKU: "MUG", Views: 1}, Against: []analytics.ProductTotals{}}})
	equal(t, "searches", searches, []analytics.ZeroResultSearch{{Query: "sofa bed", Searches: 2}})

	inUTC, err := clickhouse.Pulse(ctx, 7, "EUR", analytics.Period{From: tuesday, To: tuesday})
	must(t, err)
	equal(t, "tuesday in UTC", inUTC.Current, analytics.Totals{Sales: &analytics.Sales{}})
}

func TestTodayComparesWithYesterdayUpToTheSameTime(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	berlin := zone(t, "Europe/Berlin")
	at := func(day date.Date, hour, minute int) time.Time {
		return day.In(berlin).Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
	}
	order := func(id string, at time.Time, gross int64) events.OrderLedgerEntry {
		return events.OrderLedgerEntry{SiteID: 7, EventID: id, OrderKey: id, OccurredAt: at, Kind: events.OrderPlaced, Currency: "EUR", GrossCents: gross}
	}
	track(t, conn,
		event{site: 7, at: at(monday, 8, 30), name: "page_view", session: 1},
		event{site: 7, at: at(monday, 15, 0), name: "page_view", session: 2},
		event{site: 7, at: at(tuesday, 9, 30), name: "page_view", session: 3},
	)
	must(t, clickhouse.RecordLedger(ctx, "batch", []events.OrderLedgerEntry{
		order("yesterday-morning", at(monday, 8, 30), 1000),
		order("yesterday-afternoon", at(monday, 15, 0), 9000),
		order("today", at(tuesday, 9, 30), 2000),
	}))

	today := analytics.Period{From: tuesday, To: tuesday}.AsOf(at(tuesday, 10, 10))
	pulse, err := clickhouse.Pulse(ctx, 7, "EUR", today)
	must(t, err)

	equal(t, "today", pulse.Current, analytics.Totals{Gross: 2000, Revenue: 2000, Orders: 1, Visitors: 1})
	equal(t, "yesterday until 10:00", pulse.Previous, analytics.Totals{Gross: 1000, Revenue: 1000, Orders: 1, Visitors: 1})
	equal(t, "yesterday's day", pulse.Days[0].Previous, pulse.Previous)
}

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	location, err := time.LoadLocation(name)
	must(t, err)

	return location
}

type event struct {
	site     uint32
	day      date.Date
	at       time.Time
	name     string
	session  uint64
	visitor  uint64
	visit    time.Time
	firsts   events.Firsts
	engaged  uint32
	query    string
	results  uint16
	sku      string
	stock    int8
	quantity int16
	price    int32
	channel  string
	device   events.Device
	path     string
	vitals   events.Vitals
	ttfb     uint16
	lcp      uint16
	inp      uint16
	cls      uint16
	consent  bool
	cart     string
	arrived  arrival
	scroll   uint8
	props    map[string]string
	value    int64
	currency string
}

// arrival is how an event's session came to the shop and where its visit landed.
type arrival struct {
	acquisition, source, medium, campaign, click, referrer, landing string
}

func track(t *testing.T, conn driver.Conn, rows ...event) {
	t.Helper()
	batch, err := conn.PrepareBatch(t.Context(), `INSERT INTO events (
		site_id, timestamp, event_name, session_id, visitor_id, visit_start, visit_firsts, engaged_ms, search_query, search_results, sku, stock, quantity, price_cents,
		channel, device, path, vitals_mask, ttfb_ms, lcp_ms, inp_ms, cls_milli, consent_level, cart_key,
		acquisition, utm_source, utm_medium, utm_campaign, click_id, referrer_domain, landing_path, scroll_depth, props, value_cents, currency)`)
	must(t, err)
	for i, e := range rows {
		at := e.at
		if at.IsZero() {
			at = e.day.In(time.UTC).Add(time.Duration(i) * time.Minute)
		}
		visit := e.visit
		if visit.IsZero() {
			visit = time.Unix(0, 0)
		}
		must(t, batch.Append(e.site, at, e.name, e.session, e.visitor, visit, uint16(e.firsts), e.engaged, e.query, e.results, e.sku, e.stock, e.quantity, e.price,
			e.channel, int8(e.device), e.path, uint8(e.vitals), e.ttfb, e.lcp, e.inp, e.cls, consent(e.consent), e.cart,
			e.arrived.acquisition, e.arrived.source, e.arrived.medium, e.arrived.campaign, e.arrived.click, e.arrived.referrer, e.arrived.landing,
			e.scroll, props(e.props), e.value, e.currency))
	}
	must(t, batch.Send())
}

func props(values map[string]string) map[string]string {
	if values == nil {
		return map[string]string{}
	}

	return values
}

func consent(full bool) int8 {
	if full {
		return 1
	}

	return 0
}

func equal[T any](t *testing.T, what string, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %+v, want %+v", what, got, want)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
