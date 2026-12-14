// Package catalog lists the metrics a board may show: the rollup each one
// reads, its unit and format, and the dimensions it may be split by. It
// turns a widget's query into parametrized SQL scoped to one site and never
// touches a database itself; analytics runs what it plans.
package catalog

import (
	"slices"

	"app/datasets"
)

// Unit is what a metric's values count.
type Unit string

const (
	Events     Unit = "events"
	Sessions   Unit = "sessions"
	Orders     Unit = "orders"
	PerHundred Unit = "per_100_sessions"
	Share      Unit = "share"
	Money      Unit = "money"
	Seconds    Unit = "seconds"
	Pieces     Unit = "pieces"
	Number     Unit = "number"
)

// Format is how the UI prints a value. Money arrives in minor units of the
// shop's currency, a share as a ratio between 0 and 1, everything else in
// its unit.
type Format string

const (
	Integer  Format = "integer"
	Decimal  Format = "decimal"
	Percent  Format = "percent"
	Currency Format = "money"
	Duration Format = "duration"
)

// Format is how values of the unit are printed.
func (u Unit) Format() Format {
	switch u {
	case Events, Sessions, Orders:
		return Integer
	case Share:
		return Percent
	case Money:
		return Currency
	case Seconds:
		return Duration
	}

	return Decimal
}

// measures are the units a merchant may give a custom event's value.
var measures = []Unit{Money, Seconds, Pieces, Number}

// Measures lists the units a merchant may give a custom event's value.
func Measures() []Unit {
	return slices.Clone(measures)
}

// Dimension splits a metric into rows.
type Dimension string

const (
	Total    Dimension = ""
	Day      Dimension = "day"
	Store    Dimension = "store"
	Device   Dimension = "device"
	Channel  Dimension = "channel"
	Page     Dimension = "page"
	Prop     Dimension = "prop"
	Presence Dimension = "presence"
	Campaign Dimension = "campaign"
	Product  Dimension = "product"
)

// Metric is one entry of the catalog. A metric of a custom event's value
// has no Unit of its own: the merchant names it per event.
type Metric struct {
	ID         string      `json:"id"`
	View       string      `json:"view"`
	Unit       Unit        `json:"unit,omitempty"`
	Dimensions []Dimension `json:"dimensions"`
	// MaxDays caps the period of metrics that read rows per session rather
	// than hourly aggregates; 0 leaves it open.
	MaxDays int `json:"max_days,omitzero"`
	// NeedsEvent says the metric reads one of the merchant's own events.
	NeedsEvent bool `json:"needs_event"`
	// Datasets name the merchant's own figures the metric reads, which
	// stay empty until they are imported.
	Datasets []datasets.Kind `json:"datasets,omitempty"`
	// Derived says the metric is a fixed combination of two others, so it
	// combines with no third.
	Derived bool `json:"derived,omitempty"`

	plan planner
	// formula makes the metric a fixed derived one: its first part, an
	// operator and its second part, such as ROAS from net sales over ad
	// spend.
	formula *formula
}

type formula struct {
	first  string
	op     Operator
	second string
}

// Splits reports whether the metric may be split by d.
func (m Metric) Splits(d Dimension) bool {
	return slices.Contains(m.Dimensions, d)
}

// Measured reports whether the metric reads a custom event's value, whose
// unit the merchant sets.
func (m Metric) Measured() bool {
	return m.Unit == ""
}

var (
	salesDimensions   = []Dimension{Total, Day, Store, Channel, Campaign}
	spendDimensions   = []Dimension{Total, Day, Channel, Campaign}
	marginDimensions  = []Dimension{Total, Day, Product}
	dayDimensions     = []Dimension{Total, Day}
	sessionDimensions = []Dimension{Total, Day, Store}
	eventDimensions   = []Dimension{Total, Day, Store, Device, Channel, Page, Prop}
	valueDimensions   = []Dimension{Total, Day, Store, Device, Channel, Page}
)

var (
	adSpend      = []datasets.Kind{datasets.AdSpend}
	productCosts = []datasets.Kind{datasets.ProductCosts}
	targets      = []datasets.Kind{datasets.Targets}
)

var metrics = []Metric{
	{ID: "net_sales", View: "order_ledger", Unit: Money, Dimensions: salesDimensions,
		plan: sales{hourly: netSalesHourly, ledger: netSalesLedger}},
	{ID: "orders", View: "order_ledger", Unit: Orders, Dimensions: salesDimensions,
		plan: sales{hourly: "sum(orders)", ledger: "countIf(l.kind = 'order')"}},
	{ID: "sessions", View: "site_hourly", Unit: Sessions, Dimensions: sessionDimensions,
		plan: rollup{value: "uniqMerge(visitors)"}},

	{ID: "ad_spend", View: "dataset_values", Unit: Money, Dimensions: spendDimensions, Datasets: adSpend,
		plan: dataset{kind: datasets.AdSpend}},
	{ID: "roas", View: "dataset_values", Unit: Number, Dimensions: spendDimensions, Datasets: adSpend,
		formula: &formula{first: "net_sales", op: Ratio, second: "ad_spend"}},
	{ID: "cost_per_order", View: "dataset_values", Unit: Money, Dimensions: spendDimensions, Datasets: adSpend,
		formula: &formula{first: "ad_spend", op: Ratio, second: "orders"}},

	{ID: "product_cost", View: "dataset_values", Unit: Money, Dimensions: marginDimensions, Datasets: productCosts,
		plan: margin{value: "sum(cost)"}},
	{ID: "gross_profit", View: "dataset_values", Unit: Money, Dimensions: marginDimensions, Datasets: productCosts,
		plan: margin{value: "sum(revenue) - sum(cost)"}},
	{ID: "gross_margin", View: "dataset_values", Unit: Share, Dimensions: marginDimensions, Datasets: productCosts,
		plan: margin{value: "if(sum(revenue) = 0, 0, (sum(revenue) - sum(cost)) / sum(revenue))"}},
	{ID: "poas", View: "dataset_values", Unit: Number, Dimensions: dayDimensions, Datasets: []datasets.Kind{datasets.ProductCosts, datasets.AdSpend},
		formula: &formula{first: "gross_profit", op: Ratio, second: "ad_spend"}},

	{ID: "net_sales_target", View: "dataset_values", Unit: Money, Dimensions: dayDimensions, Datasets: targets,
		plan: target{figure: datasets.NetSalesTarget}},
	{ID: "orders_target", View: "dataset_values", Unit: Orders, Dimensions: dayDimensions, Datasets: targets,
		plan: target{figure: datasets.OrdersTarget}},

	{ID: "event_count", View: "custom_event_hourly", Unit: Events, Dimensions: eventDimensions, NeedsEvent: true,
		plan: rollup{value: "sum(events)", prop: "sum(events)"}},
	{ID: "event_sessions", View: "custom_event_hourly", Unit: Sessions, Dimensions: eventDimensions, NeedsEvent: true,
		plan: rollup{value: "uniqMerge(visitors)", prop: "uniqMerge(sessions)"}},
	{ID: "event_rate", View: "custom_event_hourly", Unit: PerHundred, Dimensions: sessionDimensions, NeedsEvent: true,
		plan: rate{}},

	{ID: "event_value_sum", View: "custom_event_hourly", Dimensions: eventDimensions, NeedsEvent: true,
		plan: rollup{value: "sum(value_sum)", prop: "sum(value_sum)"}},
	{ID: "event_value_average", View: "custom_event_hourly", Dimensions: valueDimensions, NeedsEvent: true,
		plan: rollup{value: "sum(value_sum) / sum(valued_events)", valued: true}},
	{ID: "event_value_median", View: "custom_event_hourly", Dimensions: valueDimensions, NeedsEvent: true,
		plan: rollup{value: "quantilesTDigestMerge(0.5, 0.95)(value_quantiles)[1]", valued: true}},
	{ID: "event_value_p95", View: "custom_event_hourly", Dimensions: valueDimensions, NeedsEvent: true,
		plan: rollup{value: "quantilesTDigestMerge(0.5, 0.95)(value_quantiles)[2]", valued: true}},

	{ID: "event_conversion", View: "custom_event_sessions", Unit: Share, Dimensions: []Dimension{Presence}, MaxDays: 90, NeedsEvent: true,
		plan: presence{count: func(s side) float64 { return s.converted }}},
	{ID: "event_revenue_per_session", View: "custom_event_sessions", Unit: Money, Dimensions: []Dimension{Presence}, MaxDays: 90, NeedsEvent: true,
		plan: presence{count: func(s side) float64 { return s.revenue }}},
}

func init() {
	for i := range metrics {
		metrics[i].Derived = metrics[i].formula != nil
	}
}

// Metrics lists every metric in the order a picker offers them.
func Metrics() []Metric {
	return slices.Clone(metrics)
}

func Lookup(id string) (Metric, bool) {
	i := slices.IndexFunc(metrics, func(m Metric) bool { return m.ID == id })
	if i < 0 {
		return Metric{}, false
	}

	return metrics[i], true
}
