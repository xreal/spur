package feature_test

import (
	"context"
	"fmt"
	"testing"

	"go.laravel.com/webtest"

	"app/analytics"
	"app/services"
	"app/tests"
)

func (f *fakeAnalytics) Segments(_ context.Context, siteID uint32, currency string, period analytics.Period, by analytics.Dimension, filter analytics.AudienceFilter, _ int) (analytics.Segments, error) {
	f.sites = append(f.sites, siteID)
	rows := []analytics.Segment{{Key: fmt.Sprint(by, "-", siteID), Visits: analytics.Visits{Count: uint64(siteID)}}}
	return analytics.Segments{Period: period, Filter: filter, By: by, Currency: currency, Narrows: []string{}, Rows: rows}, nil
}

func TestAudienceShowsOnlyTheMembersSite(t *testing.T) {
	client := tests.New(t)
	client.Get("/admin/2/audience").AssertRedirect("/login")

	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/1/audience").AssertNotFound()
	member.Get("/admin/2/audience").AssertOK().AssertInertia("Audience").
		AssertProp("site", map[string]any{"id": 2, "name": "Mine", "currency": "CHF"}).
		AssertProp("filter", map[string]any{"country": "", "region": "", "language": "", "device": "", "os": "", "browser": ""}).
		AssertDeferredIn("places", "places").
		AssertDeferredIn("languages", "languages").
		AssertDeferredIn("devices", "devices").
		AssertDeferredIn("systems", "systems").
		AssertDeferredIn("browsers", "browsers").
		LoadDeferredProps().
		AssertProp("places.currency", "CHF").
		AssertProp("places.rows.0.key", "countries-2").
		AssertProp("languages.rows.0.key", "languages-2").
		AssertProp("devices.rows.0.key", "devices-2").
		AssertProp("systems.rows.0.key", "systems-2").
		AssertProp("browsers.rows.0.visits.count", 2)
	for _, site := range fake.sites {
		if site != 2 {
			t.Fatalf("read site %d for a member of site 2", site)
		}
	}
}

func TestAudienceDrillsDownByTheFiltersOfItsLink(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	member, _ := memberOfSecondSite(t, client)

	for _, c := range []struct {
		query                     string
		filter                    analytics.AudienceFilter
		places, systems, browsers analytics.Dimension
	}{
		{"", analytics.AudienceFilter{}, analytics.ByCountry, analytics.ByOS, analytics.ByBrowser},
		{"?country=DE", analytics.AudienceFilter{Country: "DE"}, analytics.ByRegion, analytics.ByOS, analytics.ByBrowser},
		{"?country=DE&region=Bavaria", analytics.AudienceFilter{Country: "DE", Region: "Bavaria"}, analytics.ByCity, analytics.ByOS, analytics.ByBrowser},
		{
			"?device=mobile&os=iOS&browser=Safari&language=de-CH",
			analytics.AudienceFilter{Device: analytics.Mobile, OS: "iOS", Browser: "Safari", Language: "de-CH"},
			analytics.ByCountry, analytics.ByOSVersion, analytics.ByBrowserVersion,
		},
		{"?region=Bavaria", analytics.AudienceFilter{}, analytics.ByCountry, analytics.ByOS, analytics.ByBrowser},
		{"?country=Germany&device=toaster", analytics.AudienceFilter{}, analytics.ByCountry, analytics.ByOS, analytics.ByBrowser},
	} {
		page := member.Get("/admin/2/audience"+c.query).AssertOK().
			AssertProp("filter.country", c.filter.Country).
			AssertProp("filter.region", c.filter.Region).
			AssertProp("filter.device", string(c.filter.Device)).
			LoadDeferredGroups("places", "systems", "browsers").AssertOK()
		page.AssertProp("places.by", string(c.places)).
			AssertProp("places.filter.language", c.filter.Language).
			AssertProp("systems.by", string(c.systems)).
			AssertProp("systems.filter.os", c.filter.OS).
			AssertProp("browsers.by", string(c.browsers)).
			AssertProp("browsers.filter.browser", c.filter.Browser)
	}
}

func TestAudienceStandsWhileClickHouseIsAway(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2/audience").AssertOK().LoadDeferredProps().AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Missing("places").Missing("languages").Missing("devices").Missing("systems").Missing("browsers").Etc()
		})
}
