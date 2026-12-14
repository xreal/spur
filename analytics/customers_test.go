package analytics_test

import (
	"fmt"
	"testing"
	"time"

	"go.laravel.com/date"

	"app/analytics"
	"app/pkg/events"
)

// held is a consented visitor putting a cart into their basket.
func held(site uint32, visitor uint64, cart string, day date.Date) event {
	return event{site: site, day: day, name: "add_to_cart", session: visitor, visitor: visitor, consent: true, cart: cart}
}

func placed(site uint32, key string, at time.Time, gross int64) events.OrderLedgerEntry {
	return events.OrderLedgerEntry{SiteID: site, EventID: key, OrderKey: key, OccurredAt: at, Kind: events.OrderPlaced, Currency: "EUR", GrossCents: gross}
}

func inCurrency(currency string, entry events.OrderLedgerEntry) events.OrderLedgerEntry {
	entry.Currency = currency
	return entry
}

func noon(day date.Date) time.Time {
	return day.In(time.UTC).Add(12 * time.Hour)
}

func canceled(key string, at time.Time, amount int64) events.OrderLedgerEntry {
	return events.OrderLedgerEntry{SiteID: 7, EventID: key + "-canceled", OrderKey: key, OccurredAt: at, Kind: events.OrderCancel, Currency: "EUR", RefundCents: -amount, CancelsOrder: true}
}

func TestCustomersTellNewFromReturningBuyers(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	track(t, conn,
		held(7, 101, "K1", monday.AddDays(-10)), held(7, 101, "K2", monday),
		held(7, 102, "K3", monday),
		held(7, 103, "K5", monday.AddDays(-5)), held(7, 103, "K6", tuesday),
		// The same browser on another site is another site's buyer.
		held(8, 101, "K9", monday.AddDays(-20)),
	)
	hashed := func(entry events.OrderLedgerEntry, customer uint64) events.OrderLedgerEntry {
		entry.CustomerHash = customer
		return entry
	}
	told := placed(7, "told", noon(tuesday), 700)
	told.Returning = true
	must(t, clickhouse.RecordLedger(ctx, "orders", []events.OrderLedgerEntry{
		hashed(placed(7, "H1", noon(monday.AddDays(-20)), 100), 555),
		placed(8, "K9", noon(monday.AddDays(-20)), 9999),
		placed(7, "K1", noon(monday.AddDays(-10)), 1000),
		placed(7, "K5", noon(monday.AddDays(-5)), 500),
		placed(7, "early", noon(monday.AddDays(-1)), 300),
		placed(7, "K2", noon(monday), 2000),
		placed(7, "K3", noon(monday), 3000),
		placed(7, "K6", noon(tuesday), 600),
		hashed(placed(7, "H2", noon(tuesday), 400), 555),
		placed(7, "phone", noon(tuesday), 900),
		told,
	}))
	must(t, clickhouse.RecordLedger(ctx, "reversals", []events.OrderLedgerEntry{
		canceled("K5", noon(monday.AddDays(-4)), 500),
		refund("K1", tuesday, 250),
	}))

	customers, err := clickhouse.Customers(ctx, 7, "EUR", week)
	must(t, err)

	first := monday.AddDays(-20)
	equal(t, "first order", customers.FirstOrder, &first)
	equal(t, "measure", customers.NetSales, false)
	equal(t, "current", customers.Current, analytics.BuyerMix{
		// K6's buyer canceled their only earlier order; K1's refund belongs to its new buyer.
		New: analytics.BuyerFigures{Orders: 2, Buyers: 2, Ordered: 3600, Revenue: 3350},
		// A browser that bought before, a hash seen before, and the shop's own word.
		Returning:    analytics.BuyerFigures{Orders: 3, Buyers: 2, Ordered: 3100, Revenue: 3100},
		Unrecognized: analytics.BuyerFigures{Orders: 1, Ordered: 900, Revenue: 900},
	})
	equal(t, "previous", customers.Previous, analytics.BuyerMix{
		Unrecognized: analytics.BuyerFigures{Orders: 1, Ordered: 300, Revenue: 300},
	})
}

func TestCustomersWithoutOrdersAreEmpty(t *testing.T) {
	clickhouse, _ := open(t)

	customers, err := clickhouse.Customers(t.Context(), 7, "EUR", week)
	must(t, err)

	equal(t, "customers", customers, analytics.Customers{Period: week, Currency: "EUR", NetSales: true})
}

func TestCohortsFollowBuyersMonthByMonth(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	berlin := zone(t, "Europe/Berlin")
	on := func(month time.Month, day int) time.Time { return time.Date(2026, month, day, 12, 0, 0, 0, time.UTC) }
	track(t, conn,
		held(7, 201, "X1", monday), held(7, 201, "X2", monday), held(7, 201, "X3", monday),
		held(7, 301, "Z1", monday), held(7, 301, "Z2", monday),
		held(7, 401, "W1", monday), held(7, 401, "W2", monday),
		held(7, 501, "V1", monday), held(7, 501, "V2", monday),
	)
	hashed := func(key string, at time.Time) events.OrderLedgerEntry {
		entry := placed(7, key, at, 1000)
		entry.CustomerHash = 777
		return entry
	}
	must(t, clickhouse.RecordLedger(ctx, "orders", []events.OrderLedgerEntry{
		placed(7, "X1", on(time.May, 10), 1000),
		// Half past midnight on June 1 in Berlin: the month after X's first order.
		placed(7, "X2", time.Date(2026, time.May, 31, 22, 30, 0, 0, time.UTC), 1000),
		placed(7, "X3", on(time.August, 1), 1000),
		hashed("Y1", on(time.May, 20)),
		hashed("Y2", on(time.November, 5)),
		placed(7, "Z1", on(time.October, 2), 1000),
		placed(7, "Z2", on(time.November, 20), 1000),
		placed(7, "W1", on(time.April, 3), 1000),
		placed(7, "W2", on(time.June, 3), 1000),
		placed(7, "V1", on(time.June, 1), 1000),
		placed(7, "V2", on(time.July, 1), 1000),
	}))
	must(t, clickhouse.RecordLedger(ctx, "cancellations", []events.OrderLedgerEntry{canceled("V1", on(time.June, 2), 1000)}))

	period := analytics.LastDays(date.Date{Year: 2026, Month: time.November, Day: 15}, 30).AsOf(time.Date(2026, time.December, 1, 9, 0, 0, 0, berlin))
	cohorts, err := clickhouse.Cohorts(ctx, 7, period)
	must(t, err)

	month := func(m time.Month) date.Date { return date.Date{Year: 2026, Month: m, Day: 1} }
	equal(t, "cohorts", cohorts.Months, []analytics.Cohort{
		// Y's November order counts in the month still running; W's first order came before May.
		{Month: month(time.May), Buyers: 2, Returned: []uint64{1, 0, 1, 0, 0, 1}},
		{Month: month(time.June), Returned: []uint64{0, 0, 0, 0, 0}},
		// V's first order in June was canceled as a whole.
		{Month: month(time.July), Buyers: 1, Returned: []uint64{0, 0, 0, 0}},
		{Month: month(time.August), Returned: []uint64{0, 0, 0}},
		{Month: month(time.September), Returned: []uint64{0, 0}},
		// Z ordered again after the period ended.
		{Month: month(time.October), Buyers: 1, Returned: []uint64{0}},
	})
}

func TestOrderValuesBandTheUsualOrders(t *testing.T) {
	clickhouse, _ := open(t)
	ctx := t.Context()
	var orders []events.OrderLedgerEntry
	add := func(n int, gross int64) {
		for range n {
			orders = append(orders, placed(7, fmt.Sprint("order-", len(orders)), noon(monday), gross))
		}
	}
	add(30, 2000)
	add(9, 4500)
	add(1, 99900)
	orders = append(orders, inCurrency("USD", placed(7, "dollars", noon(monday), 123456)), placed(8, "neighbour", noon(monday), 777777))
	must(t, clickhouse.RecordLedger(ctx, "orders", orders))
	must(t, clickhouse.RecordLedger(ctx, "refunds", []events.OrderLedgerEntry{refund("order-0", tuesday, 2000)}))

	values, err := clickhouse.OrderValues(ctx, 7, "EUR", week)
	must(t, err)

	equal(t, "orders", values.Orders, uint64(40))
	equal(t, "median", values.Median, int64(2000))
	equal(t, "average", values.Average, int64(5010))
	equal(t, "measure", values.NetSales, false)
	want := make([]analytics.ValueBand, 10)
	for i := range want {
		want[i] = analytics.ValueBand{From: int64(i) * 500, To: int64(i+1) * 500}
	}
	want[4].Orders, want[9].Orders = 30, 9
	equal(t, "bands", values.Bands, append(want, analytics.ValueBand{From: 5000, Orders: 1}))
}

func TestOrderValuesAreNetSalesOnceEveryOrderSplitsItsMoney(t *testing.T) {
	clickhouse, _ := open(t)
	order := placed(7, "itemized", noon(monday), 1190)
	if !order.Itemize(events.Sales{Gross: 1100, Discounts: 100, Tax: 190}) {
		t.Fatal("sales don't add up")
	}
	must(t, clickhouse.RecordLedger(t.Context(), "orders", []events.OrderLedgerEntry{order}))

	values, err := clickhouse.OrderValues(t.Context(), 7, "EUR", week)
	must(t, err)

	equal(t, "measure", values.NetSales, true)
	equal(t, "median", values.Median, int64(1000))
}

func TestJourneysFollowConsentedVisitorsToTheirFirstPurchase(t *testing.T) {
	clickhouse, conn := open(t)
	visits := func(site uint32, visitor uint64, day date.Date, n int, bought bool) []event {
		var rows []event
		for i := range n {
			start := day.In(time.UTC).Add(time.Duration(9+i) * time.Hour)
			row := event{site: site, at: start, visit: start, name: "page_view", firsts: landed, session: visitor, visitor: visitor, consent: visitor != 0}
			rows = append(rows, row)
			if bought && i == 0 {
				rows = append(rows, event{site: site, at: start.Add(time.Minute), visit: start, name: "purchase", firsts: events.FirstPurchase, session: visitor, visitor: visitor, consent: visitor != 0})
			}
		}
		return rows
	}
	var rows []event
	for _, v := range [][]event{
		visits(7, 301, monday.AddDays(-10), 1, false),
		visits(7, 301, monday.AddDays(-3), 2, false),
		visits(7, 301, monday, 2, true),
		visits(7, 302, tuesday, 1, true),
		visits(7, 303, monday.AddDays(-5), 1, true),
		visits(7, 303, monday, 1, true),
		visits(7, 0, monday, 1, true),
		visits(8, 304, monday, 1, true),
	} {
		rows = append(rows, v...)
	}
	track(t, conn, rows...)

	journeys, err := clickhouse.Journeys(t.Context(), 7, week)
	must(t, err)

	equal(t, "buyers", journeys.Buyers, uint64(2))
	equal(t, "coverage", []uint64{journeys.Consented, journeys.PurchaseVisits}, []uint64{3, 4})
	equal(t, "medians", []int{journeys.MedianDays, journeys.MedianVisits}, []int{0, 1})
	equal(t, "days", buyersIn(journeys.Days), []uint64{1, 0, 0, 1, 0, 0})
	equal(t, "visits", buyersIn(journeys.Visits), []uint64{1, 0, 0, 1, 0, 0})
}

func buyersIn(bands []analytics.JourneyBand) []uint64 {
	var buyers []uint64
	for _, band := range bands {
		buyers = append(buyers, band.Buyers)
	}
	return buyers
}
