package api

import (
	"context"

	"app/analytics"
	"app/handlers/admin"
	"app/services"
)

var breakdowns = []string{string(analytics.ByChannel), string(analytics.ByReferrer), string(analytics.ByCampaign), string(analytics.ByLanding)}

var Sources = Report{
	Name: "sources",
	Tool: "get_sources",
	Description: "Where visits came from, with the orders and revenue they brought: channel groups, referring " +
		"sites, campaigns or landing pages, most visits first.",
	Params: []Param{
		{Name: "by", Type: "string", Enum: breakdowns, Description: "What to list; channels when left out."},
		deviceParam,
		limitParam,
	},
	Read: func(ctx context.Context, scope admin.Scope, in Input) (any, error) {
		by, err := in.Choice("by", breakdowns...)
		if err != nil {
			return nil, err
		}
		device, err := device(in)
		if err != nil {
			return nil, err
		}
		rows, err := in.Rows()
		if err != nil {
			return nil, err
		}

		breakdown := analytics.Breakdown(by)
		filter := analytics.SourceFilter{Device: device}.Normalized(breakdown)

		return services.From(ctx).Analytics.Sources(ctx, scope.Site.ID, scope.Site.Currency, scope.Period, breakdown, filter, rows)
	},
}
