// Package audience renders who a site's visitors are: where they are, which
// language their browser asks for and what they browse with, each with how
// well it converts and the money its orders brought.
package audience

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/analytics"
	"app/handlers/admin"
	"app/services"
)

// Rows is how many rows each list holds, most visits first.
const Rows = 50

type audienceQuery struct {
	Country  string `json:"country"`
	Region   string `json:"region"`
	Language string `json:"language"`
	Device   string `json:"device"`
	OS       string `json:"os"`
	Browser  string `json:"browser"`
}

// Index renders Audience. Each list loads in its own deferred group, so a
// filter reloads the lists without the page. Geography and systems drill
// down with their filter: a country lists its regions, a region its
// cities, an operating system or browser its versions.
func Index(r *web.Request) *web.Response {
	query, err := r.Query[audienceQuery]()
	if err != nil {
		return web.Fail(err)
	}

	scope := admin.From(r)
	site, period := scope.Site, scope.Period
	filter := analytics.AudienceFilter{
		Country: query.Country, Region: query.Region, Language: query.Language,
		Device: analytics.Device(query.Device), OS: query.OS, Browser: query.Browser,
	}.Normalized()
	clickhouse := services.From(r).Analytics

	segments := func(by analytics.Dimension, group string) *inertia.Prop {
		return inertia.Defer(func(ctx context.Context) (analytics.Segments, error) {
			return clickhouse.Segments(ctx, site.ID, site.Currency, period, by, filter, Rows)
		}, group).Rescue()
	}

	return inertia.Render("Audience", inertia.Props{
		"filter":    filter,
		"places":    segments(places(filter), "places"),
		"languages": segments(analytics.ByLanguage, "languages"),
		"devices":   segments(analytics.ByDevice, "devices"),
		"systems":   segments(drill(filter.OS, analytics.ByOS, analytics.ByOSVersion), "systems"),
		"browsers":  segments(drill(filter.Browser, analytics.ByBrowser, analytics.ByBrowserVersion), "browsers"),
	})
}

func places(filter analytics.AudienceFilter) analytics.Dimension {
	switch {
	case filter.Region != "":
		return analytics.ByCity
	case filter.Country != "":
		return analytics.ByRegion
	}

	return analytics.ByCountry
}

// drill lists the versions of a chosen system or browser, else them all.
func drill(chosen string, all, versions analytics.Dimension) analytics.Dimension {
	if chosen != "" {
		return versions
	}

	return all
}
