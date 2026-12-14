package api

import (
	"context"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/web"

	"app/analytics/catalog"
	"app/handlers/admin"
	"app/services"
)

// Metric asks the metric catalog, which custom boards read too, for one
// metric as a total, per day or split by another dimension.
var Metric = Report{
	Name: "metric",
	Tool: "query_metric",
	Description: "One metric of the catalog as a total, per day, or split by store, device, channel, page, a custom " +
		"event's prop, or whether visits had the event. Event metrics need one of the site's own event names. " +
		"Money is in minor units, a share is a ratio from 0 to 1.",
	Params: []Param{
		{Name: "metric", Type: "string", Enum: metricIDs(), Description: "The metric to read."},
		{Name: "event", Type: "string", Description: "The site's own event the metric counts, for every metric but sessions."},
		{Name: "by", Type: "string", Enum: nonEmpty(dimensionNames()), Description: "How to split the metric; one total when left out."},
		{Name: "prop", Type: "string", Description: "The prop key to split by when by is prop."},
		{Name: "unit", Type: "string", Enum: []string{string(catalog.Money), string(catalog.Seconds), string(catalog.Pieces), string(catalog.Number)},
			Description: "What the event's value measures, for the event_value metrics; number when left out."},
		{Name: "limit", Type: "integer", Description: "How many rows a split lists, 1 to 100; 10 when left out."},
	},
	Read: func(ctx context.Context, scope admin.Scope, in Input) (any, error) {
		limit, err := in.Integer("limit", 10, 1, MaxRows)
		if err != nil {
			return nil, err
		}
		query := catalog.Query{
			Metric: in["metric"],
			Event:  in["event"],
			Unit:   catalog.Unit(in["unit"]),
			By:     catalog.Dimension(in["by"]),
			Prop:   in["prop"],
			Limit:  limit,
		}
		if _, err := catalog.Prepare(query); err != nil {
			return nil, Invalid(catalogField(err), catalogMessage(err))
		}

		return services.From(ctx).Analytics.Metric(ctx, scope.Site.ID, scope.Site.Currency, scope.Period, query)
	},
}

// catalogField names the argument a refused query has to change.
func catalogField(err error) string {
	switch {
	case errors.Is(err, catalog.ErrNoEvent):
		return "event"
	case errors.Is(err, catalog.ErrNotSplittable):
		return "by"
	case errors.Is(err, catalog.ErrNoProp):
		return "prop"
	case errors.Is(err, catalog.ErrUnknownUnit):
		return "unit"
	}

	return "metric"
}

// Metrics lists the catalog: every metric with its unit, the dimensions it
// splits by and the longest period it reads.
func Metrics(*web.Request) *web.Response {
	return JSON(map[string]any{"data": catalog.Metrics()})
}

func metricIDs() []string {
	var ids []string
	for _, metric := range catalog.Metrics() {
		ids = append(ids, metric.ID)
	}

	return ids
}

func dimensionNames() []string {
	var names []string
	for _, metric := range catalog.Metrics() {
		for _, dimension := range metric.Dimensions {
			if !slices.Contains(names, string(dimension)) {
				names = append(names, string(dimension))
			}
		}
	}

	return names
}

// catalogMessage turns the catalog's error into a sentence for a client.
func catalogMessage(err error) string {
	message := strings.TrimPrefix(err.Error(), "catalog: ")

	return strings.ToUpper(message[:1]) + message[1:] + "."
}
