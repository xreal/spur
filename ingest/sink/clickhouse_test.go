package sink

import (
	"fmt"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"app/clickhouse/chtest"
	"app/pkg/events"
)

func TestBatchesLandInEventsAndEveryRollup(t *testing.T) {
	writerURL, conn := chtest.Database(t)
	ctx := t.Context()

	writer, err := OpenClickHouse(ctx, writerURL, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()

	at := time.Date(2026, 12, 11, 9, 30, 0, 0, time.UTC)
	google := func(e events.Event) events.Event {
		e.SiteID, e.Channel, e.Timestamp, e.VisitStart, e.Country = 42, "de", at, at, "DE"
		e.UTMSource, e.UTMMedium, e.Acquisition, e.Device = "google", "cpc", events.PaidSearch, events.Mobile
		return e
	}
	batch := events.NewColumns()
	for _, e := range []events.Event{
		google(events.Event{Name: events.PageView, SessionID: 1, Firsts: events.FirstEvent | events.FirstPageView, EngagedMillis: 0, Path: "/", Vitals: events.TTFB, TTFBMillis: 420}),
		google(events.Event{Name: events.PageView, SessionID: 2, Firsts: events.FirstEvent | events.FirstPageView}),
		google(events.Event{Name: events.Engagement, SessionID: 1, EngagedMillis: 15000, Path: "/",
			Vitals: events.LCP | events.CLS, LCPMillis: 2100, CLSMilli: 0}),
		google(events.Event{Name: events.ProductView, SessionID: 1, SKU: "SKU-1", Stock: events.InStock}),
		google(events.Event{Name: events.ProductView, SessionID: 2, SKU: "SKU-1", Stock: events.OutOfStock}),
		google(events.Event{Name: events.ProductView, SessionID: 2, SKU: "SKU-2"}),
		google(events.Event{Name: events.AddToCart, SessionID: 1, SKU: "SKU-1", Quantity: 1, PriceCents: 8990}),
		google(events.Event{Name: events.Purchase, SessionID: 1, Currency: "EUR", ValueCents: 17980,
			Lines: []events.Line{{SKU: "SKU-1", Quantity: 2, PriceCents: 8990}}, Props: events.Props{"order_type": "first"}}),
		google(events.Event{Name: events.Search, SessionID: 2, SearchQuery: "rote schuhe", SearchResults: 0}),
		google(events.Event{Name: events.Search, SessionID: 1, SearchQuery: "rote schuhe", SearchResults: 0}),
	} {
		batch.Append(&e)
	}

	// The same batch twice under one token: a retry after a lost ack.
	for range 2 {
		if err := writer.Write(ctx, "token-1", batch); err != nil {
			t.Fatal(err)
		}
	}

	expect := func(what, query string, want any) {
		t.Helper()
		row := conn.QueryRow(ctx, query)
		got := fmt.Sprint(scan(t, row, want))
		if got != fmt.Sprint(want) {
			t.Errorf("%s: got %v, want %v\n%s", what, got, want, query)
		}
	}

	expect("raw rows, stored once", `SELECT count() FROM events WHERE site_id = 42`, uint64(10))
	expect("typed columns", `SELECT concat(country, '|', toString(device), '|', toString(stock), '|', toString(line_quantities), '|', props['order_type'])
		FROM events WHERE site_id = 42 AND event_name = 'purchase'`, "DE|mobile|unknown|[2]|first")

	expect("site_hourly events", `SELECT sum(events) FROM site_hourly WHERE site_id = 42`, uint64(10))
	expect("site_hourly pageviews", `SELECT sum(pageviews) FROM site_hourly WHERE site_id = 42`, uint64(2))
	expect("site_hourly visitors", `SELECT uniqMerge(visitors) FROM site_hourly WHERE site_id = 42`, uint64(2))
	expect("site_hourly converted visitors", `SELECT uniqMerge(converted_visitors) FROM site_hourly WHERE site_id = 42`, uint64(1))

	expect("product views", `SELECT sum(views) FROM product_hourly WHERE site_id = 42 AND sku = 'SKU-1'`, uint64(2))
	expect("out-of-stock views", `SELECT sum(out_of_stock_views) FROM product_hourly WHERE site_id = 42`, uint64(1))
	expect("units sold", `SELECT sum(units) FROM product_hourly WHERE site_id = 42 AND sku = 'SKU-1'`, int64(2))
	expect("browser revenue", `SELECT sum(revenue_cents) FROM product_hourly WHERE site_id = 42 AND sku = 'SKU-1'`, int64(17980))

	expect("acquisition visits", `SELECT sum(visits) FROM acquisition_hourly WHERE site_id = 42 AND acquisition = 'paid_search' AND utm_source = 'google'`, uint64(2))
	expect("acquisition engagement", `SELECT sum(engaged_ms) FROM acquisition_hourly WHERE site_id = 42`, uint64(15000))

	expect("vitals measured", `SELECT concat(toString(sum(ttfb_good)), '|', toString(sum(lcp_good)), '|', toString(sum(cls_good)), '|', toString(sum(inp_good)))
		FROM vitals_hourly WHERE site_id = 42`, "1|1|1|0")
	expect("page vitals", `SELECT concat(path, '|', toString(quantileTDigestMerge(0.75)(lcp_p75)), '|', toString(sum(ttfb_samples)))
		FROM vitals_page_daily WHERE site_id = 42 GROUP BY path`, "/|2100|1")

	expect("searches", `SELECT sum(searches) FROM search_hourly WHERE site_id = 42 AND search_query = 'rote schuhe'`, uint64(2))
	expect("zero-result searches", `SELECT sum(zero_results) FROM search_hourly WHERE site_id = 42`, uint64(2))
	expect("k-anonymity sessions", `SELECT uniqMerge(sessions) FROM search_hourly WHERE site_id = 42`, uint64(2))
}

func scan(t *testing.T, row driver.Row, like any) any {
	t.Helper()
	switch like.(type) {
	case uint64:
		var v uint64
		if err := row.Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	case int64:
		var v int64
		if err := row.Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	default:
		var v string
		if err := row.Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
}
