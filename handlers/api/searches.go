package api

import (
	"context"

	"app/handlers/admin"
	"app/services"
)

var Searches = Report{
	Name: "searches",
	Tool: "get_searches",
	Description: "What shoppers searched for on the site, most searches first, and how often a search found nothing. " +
		"A query's text shows only on days at least two visits searched it, so no single shopper's words appear.",
	Params: []Param{
		{Name: "zero_results", Type: "boolean", Description: "List only searches that found nothing."},
		limitParam,
	},
	Read: func(ctx context.Context, scope admin.Scope, in Input) (any, error) {
		zeroOnly, err := in.Flag("zero_results")
		if err != nil {
			return nil, err
		}
		rows, err := in.Rows()
		if err != nil {
			return nil, err
		}

		return services.From(ctx).Analytics.Searches(ctx, scope.Site.ID, scope.Period, zeroOnly, rows)
	},
}
