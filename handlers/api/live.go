package api

import (
	"context"

	"app/handlers/admin"
	"app/services"
)

var Live = Report{
	Name: "live",
	Tool: "get_live",
	Description: "What is happening on the site right now: visitors per minute over the last 30 minutes, the pages, " +
		"products, sources and countries they are on, and the latest orders next to what the same minutes usually bring.",
	Now:    true,
	Params: []Param{{Name: "limit", Type: "integer", Description: "How many pages, products, sources and countries to list, 1 to 100; 10 when left out."}},
	Read: func(ctx context.Context, scope admin.Scope, in Input) (any, error) {
		rows, err := in.Integer("limit", 10, 1, MaxRows)
		if err != nil {
			return nil, err
		}

		return services.From(ctx).Analytics.Live(ctx, scope.Site.ID, scope.Site.Currency, scope.Now, rows)
	},
}
