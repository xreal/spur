package models

import (
	"errors"

	"app/analytics/catalog"
)

// Chart is how a query widget draws its rows.
type Chart string

const (
	KPIChart    Chart = "kpi"
	TrendChart  Chart = "trend"
	BarsChart   Chart = "bars"
	TableChart  Chart = "table"
	FunnelChart Chart = "funnel"
)

// Charts lists every chart a query widget may use.
var Charts = []Chart{KPIChart, TrendChart, BarsChart, TableChart, FunnelChart}

// LeastSizes is the narrowest size each chart stays readable at: a single
// figure fits anywhere, a list needs room for its names, and a chart for
// its axis.
var LeastSizes = map[Chart]Size{
	KPIChart:    Quarter,
	TrendChart:  Small,
	BarsChart:   Small,
	TableChart:  Small,
	FunnelChart: Small,
}

// MaxSteps keeps a funnel short enough to read at a glance.
const MaxSteps = 6

var (
	ErrNoQuery   = errors.New("boards: a query widget needs a query")
	ErrChartMiss = errors.New("boards: the chart cannot draw this split")
	ErrSteps     = errors.New("boards: a funnel has 2 to 6 steps of one plain metric")
)

// Queries are what a query widget reads: its query, or one per funnel step.
func (w Widget) Queries() []catalog.Query {
	if w.Query == nil {
		return nil
	}
	if w.Chart != FunnelChart {
		return []catalog.Query{*w.Query}
	}

	steps := make([]catalog.Query, len(w.Steps))
	for i, event := range w.Steps {
		steps[i] = *w.Query
		steps[i].Event = event
	}

	return steps
}

// Check tells why a query widget cannot be read, nil when it can. Layouts
// are checked when saved and again when shown, since a metric may have
// left the catalog in between.
func (w Widget) Check() error {
	if w.Query == nil {
		return ErrNoQuery
	}
	if !w.draws(w.Query.By) {
		return ErrChartMiss
	}
	if w.Chart == FunnelChart && !w.countsSteps() {
		return ErrSteps
	}
	for _, query := range w.Queries() {
		if _, err := catalog.Prepare(query); err != nil {
			return err
		}
	}

	return nil
}

// countsSteps reports whether the funnel counts its steps alike: events or
// sessions, never values whose units may differ from step to step.
func (w Widget) countsSteps() bool {
	metric, ok := catalog.Lookup(w.Query.Metric)

	return len(w.Steps) >= 2 && len(w.Steps) <= MaxSteps && w.Query.Combine == nil && ok && !metric.Measured()
}

// draws reports whether the widget's chart can show rows split by d: a KPI
// one total, a trend days, bars and tables the rows of a split.
func (w Widget) draws(d catalog.Dimension) bool {
	switch w.Chart {
	case KPIChart, FunnelChart:
		return d == catalog.Total
	case TrendChart:
		return d == catalog.Day
	case BarsChart:
		return d != catalog.Total && d != catalog.Day
	case TableChart:
		return d != catalog.Total
	}

	return false
}
