// Package customers renders who buys from a site: new and returning buyers,
// whether first-time buyers come back, what an order is worth and how long
// the way to a first purchase takes.
package customers

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/analytics"
	"app/handlers/admin"
	"app/services"
)

// Index renders Customers. Each panel loads in its own deferred group: the
// buyer mix and cohorts join a site's whole order history, and a slow one
// never holds up the order values.
func Index(r *web.Request) *web.Response {
	scope := admin.From(r)
	site, period := scope.Site, scope.Period
	clickhouse := services.From(r).Analytics

	return inertia.Render("Customers", inertia.Props{
		"customers": inertia.Defer(func(ctx context.Context) (analytics.Customers, error) {
			return clickhouse.Customers(ctx, site.ID, site.Currency, period)
		}, "customers").Rescue(),
		"cohorts": inertia.Defer(func(ctx context.Context) (analytics.Cohorts, error) {
			return clickhouse.Cohorts(ctx, site.ID, period)
		}, "cohorts").Rescue(),
		"orderValues": inertia.Defer(func(ctx context.Context) (analytics.OrderValues, error) {
			return clickhouse.OrderValues(ctx, site.ID, site.Currency, period)
		}, "orderValues").Rescue(),
		"journeys": inertia.Defer(func(ctx context.Context) (analytics.Journeys, error) {
			return clickhouse.Journeys(ctx, site.ID, period)
		}, "journeys").Rescue(),
	})
}
