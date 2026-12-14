package api

import (
	"context"

	"app/handlers/admin"
	"app/services"
)

var Summary = Report{
	Name: "summary",
	Tool: "get_summary",
	Description: "The Morning Pulse of a site: revenue, gross, refunds, orders, visitors, conversion and visits " +
		"for the period and the period before it, with a row per day. Money is in minor units of the site's currency.",
	Read: func(ctx context.Context, scope admin.Scope, _ Input) (any, error) {
		return services.From(ctx).Analytics.Pulse(ctx, scope.Site.ID, scope.Site.Currency, scope.Period)
	},
}
