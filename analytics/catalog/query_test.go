package catalog_test

import (
	"errors"
	"slices"
	"testing"

	"app/analytics/catalog"
)

// Boards keep their queries in the database; a stored query the catalog
// does not offer must never reach SQL.
func TestOnlyQueriesTheCatalogOffersArePlanned(t *testing.T) {
	for _, tc := range []struct {
		query catalog.Query
		want  error
	}{
		{catalog.Query{Metric: "event_count", Event: "newsletter_signup", By: catalog.Prop, Prop: "source"}, nil},
		{catalog.Query{Metric: "event_count; DROP TABLE events"}, catalog.ErrUnknownMetric},
		{catalog.Query{Metric: "event_count", Event: "purchase"}, catalog.ErrNoEvent},
		{catalog.Query{Metric: "event_count", Event: "x' OR 1=1"}, catalog.ErrNoEvent},
		{catalog.Query{Metric: "event_count", Event: "newsletter_signup", By: "hour"}, catalog.ErrNotSplittable},
		{catalog.Query{Metric: "event_value_median", Event: "configurator_done", By: catalog.Prop, Prop: "model"}, catalog.ErrNotSplittable},
		{catalog.Query{Metric: "event_conversion", Event: "size_guide_open", By: catalog.Day}, catalog.ErrNotSplittable},
		{catalog.Query{Metric: "event_count", Event: "newsletter_signup", By: catalog.Prop}, catalog.ErrNoProp},
		{catalog.Query{Metric: "event_value_sum", Event: "configurator_done", Unit: "furlongs"}, catalog.ErrUnknownUnit},
		{catalog.Query{Metric: "event_count", Event: "newsletter_signup", By: catalog.Day, Combine: &catalog.Combination{Op: catalog.PercentOf, Metric: "sessions"}}, nil},
		{catalog.Query{Metric: "event_count", Event: "newsletter_signup", Combine: &catalog.Combination{Op: "power", Metric: "sessions"}}, catalog.ErrUnknownOperator},
		{catalog.Query{Metric: "event_count", Event: "newsletter_signup", By: catalog.Page, Combine: &catalog.Combination{Op: catalog.Ratio, Metric: "event_count", Event: "quote_request"}}, catalog.ErrNotCombinable},
		{catalog.Query{Metric: "event_count", Event: "newsletter_signup", By: catalog.Device, Combine: &catalog.Combination{Op: catalog.Ratio, Metric: "sessions"}}, catalog.ErrNotSplittable},
		{catalog.Query{Metric: "event_count", Event: "newsletter_signup", Combine: &catalog.Combination{Op: catalog.Difference, Metric: "sessions"}}, catalog.ErrUnitsDiffer},
		{catalog.Query{Metric: "event_count", Event: "newsletter_signup", Combine: &catalog.Combination{Op: catalog.Ratio, Metric: "event_count", Event: "purchase"}}, catalog.ErrNoEvent},
		{catalog.Query{Metric: "roas", By: catalog.Campaign}, nil},
		{catalog.Query{Metric: "roas", By: catalog.Store}, catalog.ErrNotSplittable},
		{catalog.Query{Metric: "poas", By: catalog.Channel}, catalog.ErrNotSplittable},
		{catalog.Query{Metric: "gross_margin", By: catalog.Product}, nil},
		{catalog.Query{Metric: "roas", Combine: &catalog.Combination{Op: catalog.Ratio, Metric: "orders"}}, catalog.ErrDerivedTwice},
		{catalog.Query{Metric: "orders", Combine: &catalog.Combination{Op: catalog.Ratio, Metric: "roas"}}, catalog.ErrDerivedTwice},
	} {
		if _, err := catalog.Prepare(tc.query); !errors.Is(err, tc.want) {
			t.Errorf("%+v: got %v, want %v", tc.query, err, tc.want)
		}
	}
}

// A derived row needs both values; a ratio over nothing is missing, never
// zero, and the rows are ranked by what they derive to.
func TestADerivedMetricLinesUpItsTwoMetricsByKey(t *testing.T) {
	plan, err := catalog.Prepare(catalog.Query{Metric: "event_value_sum", Event: "quote_request", Unit: catalog.Money, By: catalog.Channel, Limit: 2,
		Combine: &catalog.Combination{Op: catalog.Ratio, Metric: "event_count", Event: "quote_request"}})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Unit != catalog.Number {
		t.Errorf("unit = %s, want a plain number for a ratio", plan.Unit)
	}

	revenue := []catalog.Row{{Key: "search", Value: 900}, {Key: "direct", Value: 600}, {Key: "email", Value: 100}, {Key: "social", Value: 50}}
	quotes := []catalog.Row{{Key: "direct", Value: 2}, {Key: "search", Value: 9}, {Key: "email", Value: 0}}
	got := plan.Rows(revenue, quotes)
	want := []catalog.Row{{Key: "direct", Value: 300}, {Key: "search", Value: 100}}
	if !slices.Equal(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
}

// A fixed derived metric reads like any combination but carries its own
// name and unit: cost per order is money, not a plain ratio.
func TestAFixedDerivedMetricKeepsItsOwnNameAndUnit(t *testing.T) {
	plan, err := catalog.Prepare(catalog.Query{Metric: "cost_per_order", By: catalog.Channel})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Metric.ID != "cost_per_order" || plan.Unit != catalog.Money {
		t.Errorf("plan = %s in %s, want cost_per_order in money", plan.Metric.ID, plan.Unit)
	}

	spend := []catalog.Row{{Key: "paid_search", Value: 3000}, {Key: "paid_social", Value: 500}}
	orders := []catalog.Row{{Key: "paid_search", Value: 4}, {Key: "direct", Value: 9}}
	got := plan.Rows(spend, orders)
	if want := []catalog.Row{{Key: "paid_search", Value: 750}}; !slices.Equal(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
}
