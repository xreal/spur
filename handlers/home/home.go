package home

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/analytics"
	"app/handlers/admin"
	"app/models"
	"app/services"
)

const listLength = 6

// maxComparisons keeps every figure readable: more earlier periods beside
// it would only blur what changed.
const maxComparisons = 2

// Show renders the Morning Pulse as the member arranged it. Unless the link
// names a period it is about today, held against yesterday and the same
// weekday a week ago, both up to the same hour. Each panel
// family loads in its own deferred request, so a slow or failing read never
// holds up the others, and a hidden panel is never read at all. The pulse
// feeds most panels, and with checkout and mobile vitals raises the
// notices, so those load whatever the board shows. The monitors come from
// the app database with the page: whether the shop is reachable is the
// first thing to know.
//
// A site that never sent an event shows the way to connect it instead of
// empty charts, so members learn whether it ever tracked.
//
// A share link sees the team's arrangement and none of the operations:
// monitors, live visits and vitals belong to screens it never opens.
func Show(r *web.Request) *web.Response {
	scope := admin.From(r)
	site, period := scope.Site, scope.Period
	clickhouse := services.From(r).Analytics
	if !scope.Asked {
		period = scope.LastDays(1)
	}
	against := comparisons(r, period)
	earlier := make([]analytics.Period, len(against))
	for i, comparison := range against {
		earlier[i] = period.Against(comparison)
	}

	board, err := actions.ArrangeBoard(r, site.ID, scope.Member, models.OverviewBoard, models.OverviewLayout)
	if err != nil {
		return web.Fail(err)
	}

	if scope.Shared() {
		board.Layout = board.Layout.Without("now")
	}

	props := inertia.Props{
		"board":       board,
		"period":      period,
		"against":     against,
		"comparisons": offered(period),
		"monitors":    []models.Monitor{},
		"pulse": inertia.Defer(func(ctx context.Context) (analytics.Overview, error) {
			return clickhouse.Overview(ctx, site.ID, site.Currency, period, against)
		}, "pulse").Rescue(),
		"checkout": inertia.Defer(func(ctx context.Context) (analytics.Checkout, error) {
			return clickhouse.Checkout(ctx, site.ID, period, analytics.CheckoutFilter{})
		}, "checkout").Rescue(),
	}
	if !scope.Shared() {
		monitors, err := model.Query[models.Monitor]().WhereEq("site_id", site.ID).OrderBy("id").Get(r)
		if err != nil {
			return web.Fail(err)
		}
		props["monitors"] = monitors
		props["live"] = inertia.Defer(func(ctx context.Context) (analytics.Activity, error) {
			return clickhouse.Activity(ctx, site.ID, scope.Now)
		}, "live").Rescue()
		props["tracking"] = inertia.Defer(func(ctx context.Context) (analytics.Tracking, error) {
			return clickhouse.Tracking(ctx, site.ID, scope.LastDays(1))
		}, "tracking").Rescue()
		props["mobileVitals"] = inertia.Defer(func(ctx context.Context) (analytics.VitalsSummary, error) {
			return clickhouse.VitalsSummary(ctx, site.ID, period, analytics.VitalsFilter{Device: analytics.Mobile})
		}, "vitals").Rescue()
	}
	if board.Layout.Shows("now") {
		props["now"] = inertia.Defer(func(ctx context.Context) (analytics.Live, error) {
			return clickhouse.Live(ctx, site.ID, site.Currency, scope.Now, listLength)
		}, "now").Rescue()
	}
	if board.Layout.Shows("products") {
		props["products"] = inertia.Defer(func(ctx context.Context) ([]analytics.TopProduct, error) {
			return clickhouse.TopProducts(ctx, site.ID, period, earlier, listLength)
		}, "products").Rescue()
	}
	if board.Layout.Shows("searches") {
		props["searches"] = inertia.Defer(func(ctx context.Context) ([]analytics.ZeroResultSearch, error) {
			return clickhouse.ZeroResultSearches(ctx, site.ID, period, listLength)
		}, "searches").Rescue()
	}
	if board.Layout.Shows("channels") {
		props["channels"] = inertia.Defer(func(ctx context.Context) (analytics.Channels, error) {
			return clickhouse.Channels(ctx, site.ID, site.Currency, period, earlier)
		}, "channels").Rescue()
	}

	return inertia.Render("Home", props)
}
