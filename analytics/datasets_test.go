package analytics_test

import (
	"testing"
	"time"

	"go.laravel.com/date"

	"app/analytics"
	"app/analytics/catalog"
	"app/datasets"
	"app/pkg/events"
)

func spend(site uint32, day date.Date, channel, campaign string, cents int64) datasets.Delta {
	return datasets.Delta{SiteID: site, Dataset: datasets.AdSpend, Day: day, Channel: channel, Key: campaign, Value: cents, Entries: 1}
}

func metric(t *testing.T, clickhouse *analytics.ClickHouse, query catalog.Query) []catalog.Row {
	t.Helper()
	series, err := clickhouse.Metric(t.Context(), 7, "EUR", week, query)
	must(t, err)

	return series.Rows
}

func TestROASPutsNetSalesOverAdSpendPerChannelAndCampaign(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	var rows []event
	for _, v := range [][]event{
		visit(7, 1, monday, googleAds, 1, "K1"),
		visit(7, 2, tuesday, typedIn, 1, "K2"),
	} {
		rows = append(rows, v...)
	}
	track(t, conn, rows...)
	must(t, clickhouse.RecordLedger(ctx, "orders", []events.OrderLedgerEntry{
		order(7, "K1", monday, 6000),
		order(7, "K2", tuesday, 2000),
		order(7, "phone", tuesday, 1000),
		order(8, "K9", monday, 7777),
	}))
	must(t, clickhouse.RecordLedger(ctx, "refunds", []events.OrderLedgerEntry{refund("K1", tuesday, 1000)}))
	must(t, clickhouse.RecordDatasetDeltas(ctx, "spend", []datasets.Delta{
		spend(7, monday, "paid_search", "winter", 1000),
		spend(7, tuesday, "paid_search", "", 1000),
		spend(7, tuesday, "paid_social", "reels", 500),
		spend(8, monday, "paid_search", "winter", 9999),
	}))

	equal(t, "net sales by channel", metric(t, clickhouse, catalog.Query{Metric: "net_sales", By: catalog.Channel}), []catalog.Row{
		{Key: "paid_search", Value: 5000}, {Key: "direct", Value: 2000}, {Key: "", Value: 1000},
	})
	equal(t, "orders by day", metric(t, clickhouse, catalog.Query{Metric: "orders", By: catalog.Day}), []catalog.Row{
		{Key: "2026-11-02", Value: 1}, {Key: "2026-11-03", Value: 2},
	})
	equal(t, "spend by campaign leaves out spend without one", metric(t, clickhouse, catalog.Query{Metric: "ad_spend", By: catalog.Campaign}), []catalog.Row{
		{Key: "winter", Value: 1000}, {Key: "reels", Value: 500},
	})

	// Rows start from net sales: a channel without spend has no ROAS, and
	// spend without sales is no row of it either.
	equal(t, "ROAS by channel", metric(t, clickhouse, catalog.Query{Metric: "roas", By: catalog.Channel}), []catalog.Row{
		{Key: "paid_search", Value: 2.5},
	})
	equal(t, "ROAS by campaign", metric(t, clickhouse, catalog.Query{Metric: "roas", By: catalog.Campaign}), []catalog.Row{
		{Key: "winter", Value: 5},
	})
	equal(t, "ROAS in total", metric(t, clickhouse, catalog.Query{Metric: "roas"}), []catalog.Row{{Value: 8000.0 / 2500}})
	equal(t, "cost per order", metric(t, clickhouse, catalog.Query{Metric: "cost_per_order", By: catalog.Day}), []catalog.Row{
		{Key: "2026-11-02", Value: 1000}, {Key: "2026-11-03", Value: 750},
	})
}

func TestACorrectedOrRemovedRowSumsToItsNewValue(t *testing.T) {
	clickhouse, _ := open(t)
	ctx := t.Context()
	total := func() []catalog.Row { return metric(t, clickhouse, catalog.Query{Metric: "ad_spend", By: catalog.Channel}) }

	must(t, clickhouse.RecordDatasetDeltas(ctx, "first", []datasets.Delta{
		spend(7, monday, "paid_search", "winter", 1000),
		spend(7, monday, "email", "", 200),
	}))
	corrected := spend(7, monday, "paid_search", "winter", 500)
	corrected.Entries = 0
	must(t, clickhouse.RecordDatasetDeltas(ctx, "second", []datasets.Delta{corrected}))
	// A batch whose acknowledgement got lost is sent again under its token.
	must(t, clickhouse.RecordDatasetDeltas(ctx, "second", []datasets.Delta{corrected}))
	equal(t, "corrected", total(), []catalog.Row{{Key: "paid_search", Value: 1500}, {Key: "email", Value: 200}})

	removed := spend(7, monday, "email", "", -200)
	removed.Entries = -1
	must(t, clickhouse.RecordDatasetDeltas(ctx, "third", []datasets.Delta{removed}))
	equal(t, "a removed row is gone, not 0", total(), []catalog.Row{{Key: "paid_search", Value: 1500}})
}

func TestMarginsUseTheUnitCostThatAppliedOnTheDayOfSale(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	bought := func(day date.Date, sku string, quantity int16, price int32) event {
		return event{site: 7, day: day, name: "purchase", session: 1, sku: sku, quantity: quantity, price: price}
	}
	track(t, conn,
		bought(monday, "A", 2, 1000),
		bought(tuesday, "A", 1, 1000),
		bought(tuesday, "B", 5, 300),
		event{site: 8, day: monday, name: "purchase", session: 2, sku: "A", quantity: 9, price: 1000},
	)
	must(t, clickhouse.RecordDatasetDeltas(ctx, "costs", []datasets.Delta{
		{SiteID: 7, Dataset: datasets.ProductCosts, Day: datasets.Since, Key: "A", Value: 400, Entries: 1},
		{SiteID: 7, Dataset: datasets.ProductCosts, Day: tuesday, Key: "A", Value: 600, Entries: 1},
		{SiteID: 8, Dataset: datasets.ProductCosts, Day: datasets.Since, Key: "A", Value: 1, Entries: 1},
	}))

	equal(t, "cost of goods", metric(t, clickhouse, catalog.Query{Metric: "product_cost"}), []catalog.Row{{Value: 2*400 + 600}})
	equal(t, "gross profit by day", metric(t, clickhouse, catalog.Query{Metric: "gross_profit", By: catalog.Day}), []catalog.Row{
		{Key: "2026-11-02", Value: 1200}, {Key: "2026-11-03", Value: 400},
	})
	// B has no cost: it is left out of the margin rather than sold for free.
	equal(t, "margin by product", metric(t, clickhouse, catalog.Query{Metric: "gross_margin", By: catalog.Product}), []catalog.Row{
		{Key: "A", Value: 1600.0 / 3000},
	})

	coverage, err := clickhouse.CostCoverage(ctx, 7, week, 5)
	must(t, err)
	equal(t, "coverage", coverage, analytics.CostCoverage{
		Period: week, Units: 8, CostedUnits: 3, Revenue: 4500, CostedRevenue: 3000,
		Uncosted: []analytics.UncostedSKU{{SKU: "B", Units: 5, Revenue: 1500}},
	})
}

func TestTargetsSpreadOverTheDaysOfTheirMonth(t *testing.T) {
	clickhouse, _ := open(t)
	november := date.Date{Year: 2026, Month: time.November, Day: 1}
	must(t, clickhouse.RecordDatasetDeltas(t.Context(), "targets", []datasets.Delta{
		{SiteID: 7, Dataset: datasets.Targets, Day: november, Key: datasets.NetSalesTarget, Value: 3_000_000, Entries: 1},
		{SiteID: 7, Dataset: datasets.Targets, Day: november, Key: datasets.OrdersTarget, Value: 600, Entries: 1},
		{SiteID: 8, Dataset: datasets.Targets, Day: november, Key: datasets.OrdersTarget, Value: 9000, Entries: 1},
	}))

	equal(t, "net sales target", metric(t, clickhouse, catalog.Query{Metric: "net_sales_target"}), []catalog.Row{{Value: 200_000}})
	equal(t, "orders target by day", metric(t, clickhouse, catalog.Query{Metric: "orders_target", By: catalog.Day}), []catalog.Row{
		{Key: "2026-11-02", Value: 20}, {Key: "2026-11-03", Value: 20},
	})
}
