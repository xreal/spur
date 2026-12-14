package boards

import (
	"context"
	"errors"
	"sync"

	"app/analytics"
	"app/analytics/catalog"
	"app/handlers/admin"
	"app/models"
	"app/services"
)

// widgetFigures are a query widget's rows for the period and, when the member
// compares, a KPI's or trend's rows of the period before.
type widgetFigures struct {
	Current  analytics.Series  `json:"current"`
	Previous *analytics.Series `json:"previous,omitempty"`
}

// figuresOf reads one widget. A funnel reads each step on its own and
// shows them in order, one row per step.
func figuresOf(ctx context.Context, scope admin.Scope, widget models.Widget) (widgetFigures, error) {
	periods := []analytics.Period{scope.Period}
	if scope.Compare && (widget.Chart == models.KPIChart || widget.Chart == models.TrendChart) {
		periods = append(periods, scope.Period.Previous())
	}

	queries := widget.Queries()
	read := make([][]analytics.Series, len(periods))
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)
	for p, period := range periods {
		read[p] = make([]analytics.Series, len(queries))
		for q, query := range queries {
			wg.Go(func() {
				series, err := services.From(ctx).Analytics.Metric(ctx, scope.Site.ID, scope.Site.Currency, period, query)
				if err != nil {
					mu.Lock()
					errs = append(errs, err)
					mu.Unlock()
				}
				read[p][q] = series
			})
		}
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return widgetFigures{}, err
	}

	figures := widgetFigures{Current: stepsOf(widget, read[0])}
	if len(read) > 1 {
		previous := stepsOf(widget, read[1])
		figures.Previous = &previous
	}

	return figures, nil
}

// stepsOf folds a funnel's reads into one series keyed by step; any other
// widget read one series.
func stepsOf(widget models.Widget, read []analytics.Series) analytics.Series {
	if widget.Chart != models.FunnelChart {
		return read[0]
	}

	funnel := read[0]
	funnel.Rows = make([]catalog.Row, len(read))
	for i, step := range read {
		funnel.Rows[i] = catalog.Row{Key: widget.Steps[i]}
		if len(step.Rows) > 0 {
			funnel.Rows[i].Value = step.Rows[0].Value
		}
	}

	return funnel
}

// measuredIn gives the widget's events the units the merchant set for
// them; events without one keep plain numbers.
func measuredIn(widget models.Widget, units map[string]catalog.Unit) models.Widget {
	if widget.Query == nil {
		return widget
	}
	query := *widget.Query
	query.Unit = units[query.Event]
	if query.Combine != nil {
		combine := *query.Combine
		combine.Unit = units[combine.Event]
		query.Combine = &combine
	}
	widget.Query = &query

	return widget
}
