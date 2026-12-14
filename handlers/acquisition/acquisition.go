// Package acquisition renders where a site's visitors come from: channel
// groups, referrers, campaigns and landing pages, with the money their
// orders brought.
package acquisition

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/analytics"
	"app/handlers/admin"
	"app/pkg/events"
	"app/services"
)

// Rows is how many rows each breakdown lists, most visits first.
const Rows = 50

type sourceQuery struct {
	Acquisition string `json:"acquisition"`
	Device      string `json:"device"`
}

// Index renders Acquisition. The revenue chart and each breakdown load in
// their own deferred group, so a slow ledger join never holds up the
// visits, and a filter reloads them without the page.
func Index(r *web.Request) *web.Response {
	query, err := r.Query[sourceQuery]()
	if err != nil {
		return web.Fail(err)
	}

	scope := admin.From(r)
	site, period := scope.Site, scope.Period
	filter := analytics.SourceFilter{Acquisition: events.Acquisition(query.Acquisition), Device: analytics.Device(query.Device)}.Normalized(analytics.ByChannel)
	clickhouse := services.From(r).Analytics

	breakdown := func(by analytics.Breakdown) *inertia.Prop {
		return inertia.Defer(func(ctx context.Context) (analytics.Sources, error) {
			return clickhouse.Sources(ctx, site.ID, site.Currency, period, by, filter, Rows)
		}, string(by)).Rescue()
	}

	return inertia.Render("Acquisition", inertia.Props{
		"filter": filter,
		"revenue": inertia.Defer(func(ctx context.Context) (analytics.ChannelRevenue, error) {
			return clickhouse.ChannelRevenue(ctx, site.ID, site.Currency, period, filter)
		}, "revenue").Rescue(),
		"channels":  breakdown(analytics.ByChannel),
		"referrers": breakdown(analytics.ByReferrer),
		"campaigns": breakdown(analytics.ByCampaign),
		"landings":  breakdown(analytics.ByLanding),
	})
}
