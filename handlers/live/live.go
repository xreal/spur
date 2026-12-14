// Package live renders what is happening in a site right now. It stands
// apart from the period the other screens report on.
package live

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/analytics"
	"app/handlers/admin"
	"app/services"
)

// Rows is how many pages, products, sources and countries Live lists.
const Rows = 6

// Index renders Live. The figures load deferred, so the page stands while
// ClickHouse is away, and the screen polls them alone afterwards.
func Index(r *web.Request) *web.Response {
	scope := admin.From(r)
	clickhouse := services.From(r).Analytics

	return inertia.Render("Live", inertia.Props{
		"live": inertia.Defer(func(ctx context.Context) (analytics.Live, error) {
			return clickhouse.Live(ctx, scope.Site.ID, scope.Site.Currency, scope.Now, Rows)
		}, "live").Rescue(),
	})
}
