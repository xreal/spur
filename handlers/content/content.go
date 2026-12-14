// Package content renders what visitors did on a site's pages: the pages
// they read and left from, what they searched, and the goals the merchant
// tracks. It is the home of sites that sell nothing, too.
package content

import (
	"context"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/analytics"
	"app/handlers/acquisition"
	"app/handlers/admin"
	"app/services"
)

// Rows is how many rows each list holds. A prefix longer than prefixLength
// matches no masked path worth filtering by.
const (
	Rows         = 50
	prefixLength = 128
)

type contentQuery struct {
	Device string `json:"device"`
	Prefix string `json:"prefix"`
	Goal   string `json:"goal"`
	Zero   string `json:"zero"`
}

// Filter is what the page's lists were narrowed by, as the links name it.
type Filter struct {
	Device analytics.Device `json:"device"`
	Prefix string           `json:"prefix"`
	Goal   string           `json:"goal"`
	Zero   bool             `json:"zero"`
}

// Index renders Pages & Search. Each list loads in its own deferred group,
// so a filter reloads only the lists it narrows. Searches know no device
// or page: shoppers type them anywhere.
func Index(r *web.Request) *web.Response {
	query, err := r.Query[contentQuery]()
	if err != nil {
		return web.Fail(err)
	}

	scope := admin.From(r)
	site, period := scope.Site, scope.Period
	clickhouse := services.From(r).Analytics
	goals := analytics.GoalFilter{
		PageFilter: analytics.PageFilter{Device: analytics.Device(query.Device), Prefix: prefix(query.Prefix)},
		Goal:       query.Goal,
	}.Normalized()
	pages := goals.PageFilter
	landings := analytics.SourceFilter{Device: pages.Device, Landing: pages.Prefix}
	zero := query.Zero == "1"

	return inertia.Render("PagesAndSearch", inertia.Props{
		"filter": Filter{Device: pages.Device, Prefix: pages.Prefix, Goal: goals.Goal, Zero: zero},
		"pages": inertia.Defer(func(ctx context.Context) (analytics.Pages, error) {
			return clickhouse.Pages(ctx, site.ID, period, pages, Rows)
		}, "pages").Rescue(),
		"landings": inertia.Defer(func(ctx context.Context) (analytics.Sources, error) {
			return clickhouse.Sources(ctx, site.ID, site.Currency, period, analytics.ByLanding, landings, acquisition.Rows)
		}, "landings").Rescue(),
		"exits": inertia.Defer(func(ctx context.Context) (analytics.Exits, error) {
			return clickhouse.Exits(ctx, site.ID, period, pages, Rows)
		}, "exits").Rescue(),
		"searches": inertia.Defer(func(ctx context.Context) (analytics.Searches, error) {
			return clickhouse.Searches(ctx, site.ID, period, zero, Rows)
		}, "searches").Rescue(),
		"goals": inertia.Defer(func(ctx context.Context) (analytics.Goals, error) {
			return clickhouse.Goals(ctx, site.ID, period, goals, Rows)
		}, "goals").Rescue(),
	})
}

// A prefix is a path from the site's root; anything else filters nothing.
func prefix(path string) string {
	path = strings.TrimSpace(path)
	if !strings.HasPrefix(path, "/") || len(path) > prefixLength {
		return ""
	}

	return path
}
