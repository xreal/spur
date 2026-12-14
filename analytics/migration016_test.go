package analytics_test

import (
	"testing"
	"time"

	"app/analytics"
	"app/clickhouse/chtest"
	"app/clickhouse/migrations"
	"app/pkg/events"
)

// TestMigration016PreservesExistingHistory applies 001..015, populates events
// and orders, then applies 016 and verifies every rebuilt rollup and cart_state
// preserved its historical figures.
func TestMigration016PreservesExistingHistory(t *testing.T) {
	dbURL, conn := chtest.Empty(t)
	ctx := t.Context()
	migrator, err := migrations.Connect(ctx, dbURL)
	must(t, err)
	t.Cleanup(func() { _ = migrator.Close() })
	all := migrations.All()
	for _, migration := range all[:15] {
		must(t, migrator.Apply(ctx, migration))
	}

	start := monday.In(time.UTC).Add(10 * time.Hour)
	paid := arrival{acquisition: string(events.PaidSearch), source: "google"}
	track(t, conn,
		event{site: 7, channel: "de", at: start, visit: start, name: "page_view", firsts: landed, session: 101, visitor: 101, consent: true, arrived: paid, device: events.Mobile, path: "/"},
		event{site: 7, channel: "de", at: start.Add(time.Minute), visit: start, name: "product_view", firsts: events.FirstProductView, session: 101, visitor: 101, consent: true, sku: "SKU-1", stock: int8(events.OutOfStock), device: events.Mobile},
		event{site: 7, channel: "de", at: start.Add(2 * time.Minute), visit: start, name: "add_to_cart", firsts: events.FirstAddToCart, session: 101, visitor: 101, consent: true, cart: "K1", arrived: paid, device: events.Mobile},
		event{site: 7, channel: "de", at: start.Add(3 * time.Minute), visit: start, name: "purchase", firsts: events.FirstPurchase, session: 101, visitor: 101, consent: true, cart: "K1", arrived: paid, device: events.Mobile},
	)

	ch, err := analytics.Open(dbURL)
	must(t, err)
	t.Cleanup(func() { _ = ch.Close() })
	must(t, ch.RecordLedger(ctx, "ord-1", []events.OrderLedgerEntry{
		{SiteID: 7, Channel: "de", OccurredAt: start.Add(3 * time.Minute), EventID: "K1", OrderKey: "K1", Kind: events.OrderPlaced, Currency: "EUR", GrossCents: 4990},
	}))

	// Now apply migration 016 and later over the populated tables.
	for _, migration := range all[15:] {
		must(t, migrator.Apply(ctx, migration))
	}

	stock, err := ch.Stock(ctx, 7, week)
	must(t, err)
	equal(t, "stock preserved", stock.Current, analytics.StockViews{Views: 1, Unavailable: 1})

	sources, err := ch.Sources(ctx, 7, "EUR", week, analytics.ByChannel, analytics.SourceFilter{}, 10)
	must(t, err)
	equal(t, "sources revenue preserved", sources.Rows[0].Revenue, int64(4990))

	segments, err := ch.Segments(ctx, 7, "EUR", week, analytics.ByDevice, analytics.AudienceFilter{}, 10)
	must(t, err)
	equal(t, "segments revenue preserved", segments.Rows[0].Revenue, int64(4990))

	customers, err := ch.Customers(ctx, 7, "EUR", week)
	must(t, err)
	equal(t, "cart_state visitor preserved", customers.Current.New.Buyers, uint64(1))

	journeys, err := ch.Journeys(ctx, 7, week)
	must(t, err)
	equal(t, "journeys preserved", []uint64{journeys.Consented, journeys.Buyers}, []uint64{1, 1})

	// Make sure a fresh event after 016 also lands in every rebuilt MV.
	next := tuesday.In(time.UTC).Add(11 * time.Hour)
	track(t, conn,
		event{site: 7, channel: "at", at: next, visit: next, name: "product_view", firsts: events.FirstEvent | events.FirstProductView, session: 102, sku: "SKU-2", stock: int8(events.InStock)},
	)
	stock, err = ch.Stock(ctx, 7, analytics.Period{From: monday, To: tuesday})
	must(t, err)
	equal(t, "stock after post-016 insert", stock.Current, analytics.StockViews{Views: 2, Unavailable: 1})
}
