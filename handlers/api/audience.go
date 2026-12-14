package api

import (
	"context"

	"app/analytics"
	"app/handlers/admin"
	"app/services"
)

var dimensions = []string{
	string(analytics.ByCountry), string(analytics.ByRegion), string(analytics.ByCity), string(analytics.ByLanguage),
	string(analytics.ByDevice), string(analytics.ByOS), string(analytics.ByOSVersion),
	string(analytics.ByBrowser), string(analytics.ByBrowserVersion),
}

var Audience = Report{
	Name: "audience",
	Tool: "get_audience",
	Description: "Who visited: countries, regions, cities, languages, devices, operating systems or browsers, " +
		"each with visits, conversion and revenue, most visits first.",
	Params: []Param{
		{Name: "by", Type: "string", Enum: dimensions, Description: "What to list; countries when left out."},
		{Name: "country", Type: "string", Description: "Count only visits from this ISO country code, such as DE."},
		{Name: "region", Type: "string", Description: "Count only visits from this region of the country."},
		{Name: "language", Type: "string", Description: "Count only visits whose browser asks for this language, such as de."},
		deviceParam,
		{Name: "os", Type: "string", Description: "Count only visits on this operating system, such as iOS."},
		{Name: "browser", Type: "string", Description: "Count only visits with this browser, such as Safari."},
		limitParam,
	},
	Read: func(ctx context.Context, scope admin.Scope, in Input) (any, error) {
		by, err := in.Choice("by", dimensions...)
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

		filter := analytics.AudienceFilter{
			Country: in["country"], Region: in["region"], Language: in["language"],
			Device: device, OS: in["os"], Browser: in["browser"],
		}.Normalized()

		return services.From(ctx).Analytics.Segments(ctx, scope.Site.ID, scope.Site.Currency, scope.Period, analytics.Dimension(by), filter, rows)
	},
}
