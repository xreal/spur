package feature_test

import (
	"slices"
	"testing"

	"app/analytics"
	"app/pkg/events"
	"app/services"
	"app/tests"
)

func TestAcquisitionShowsOnlyTheMembersSite(t *testing.T) {
	client := tests.New(t)
	client.Get("/admin/2/acquisition").AssertRedirect("/login")

	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/1/acquisition").AssertNotFound()
	member.Get("/admin/2/acquisition").AssertOK().AssertInertia("Acquisition").
		AssertProp("site", map[string]any{"id": 2, "name": "Mine", "currency": "CHF"}).
		AssertProp("filter", map[string]any{"acquisition": "", "device": "", "landing": ""}).
		AssertDeferredIn("revenue", "revenue").
		AssertDeferredIn("channels", "channels").
		AssertDeferredIn("referrers", "referrers").
		AssertDeferredIn("campaigns", "campaigns").
		AssertDeferredIn("landings", "landings").
		LoadDeferredProps().
		AssertProp("revenue.currency", "CHF").
		AssertProp("revenue.channels.0.total", 200).
		AssertProp("channels.rows.0.key", "channels-2").
		AssertProp("referrers.rows.0.key", "referrers-2").
		AssertProp("campaigns.rows.0.key", "campaigns-2").
		AssertProp("landings.rows.0.visits.count", 2)
	for _, site := range fake.sites {
		if site != 2 {
			t.Fatalf("read site %d for a member of site 2", site)
		}
	}
	want := []analytics.Breakdown{analytics.ByChannel, analytics.ByReferrer, analytics.ByCampaign, analytics.ByLanding}
	if got := slices.Sorted(slices.Values(fake.reports)); !slices.Equal(got, slices.Sorted(slices.Values(want))) {
		t.Errorf("read breakdowns %v, want %v", got, want)
	}
}

func TestAcquisitionReadsItsFilterFromTheLink(t *testing.T) {
	client := tests.New(t)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	for query, want := range map[string]analytics.SourceFilter{
		"":                                       {},
		"?acquisition=email":                     {Acquisition: events.Email},
		"?acquisition=paid_search&device=mobile": {Acquisition: events.PaidSearch, Device: analytics.Mobile},
		"?acquisition=billboard&device=toaster":  {},
		"?landing=/blog":                         {},
	} {
		fake.sources = nil
		member.Get("/admin/2/acquisition"+query).AssertOK().
			LoadDeferredGroups("revenue", "channels").AssertOK().
			AssertProp("channels.filter.acquisition", string(want.Acquisition))
		if len(fake.sources) != 2 || fake.sources[0] != want || fake.sources[1] != want {
			t.Errorf("%q read %+v, want %+v", query, fake.sources, want)
		}
	}
}
