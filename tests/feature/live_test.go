package feature_test

import (
	"context"
	"testing"
	"time"

	"go.laravel.com/webtest"

	"app/analytics"
	"app/services"
	"app/tests"
)

func (f *fakeAnalytics) Activity(_ context.Context, siteID uint32, now time.Time) (analytics.Activity, error) {
	f.sites = append(f.sites, siteID)
	return analytics.Activity{At: now.UTC(), Active: uint64(siteID), Visitors: uint64(siteID) * 3, Carts: 1}, nil
}

func (f *fakeAnalytics) Live(ctx context.Context, siteID uint32, currency string, now time.Time, _ int) (analytics.Live, error) {
	activity, err := f.Activity(ctx, siteID, now)
	return analytics.Live{Activity: activity, Orders: analytics.RecentOrders{Minutes: 60, Currency: currency}}, err
}

func TestLiveShowsOnlyTheMembersSiteAsItIsNow(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, time.December, 12, 9, 30, 0, 0, time.UTC))
	client.Get("/admin/2/live").AssertRedirect("/login")

	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/1/live").AssertNotFound()
	member.Get("/admin/2/live?from=2026-12-01&to=2026-12-07").AssertOK().AssertInertia("Live").
		AssertProp("site", map[string]any{"id": 2, "name": "Mine", "currency": "CHF"}).
		AssertDeferredIn("live", "live").
		LoadDeferredProps().
		AssertProp("live.at", "2026-12-12T09:30:00Z").
		AssertProp("live.active", 2).
		AssertProp("live.carts", 1).
		AssertProp("live.orders.currency", "CHF")
	for _, site := range fake.sites {
		if site != 2 {
			t.Fatalf("read site %d for a member of site 2", site)
		}
	}
}

func TestTheMorningPulseTellsWhatIsHappeningNow(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2").AssertOK().
		AssertDeferredIn("live", "live").
		LoadDeferredGroups("live").AssertOK().
		AssertProp("live.active", 2).
		AssertProp("live.visitors", 6).
		AssertProp("live.carts", 1)
}

func TestLiveStandsWhileClickHouseIsAway(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2/live").AssertOK().LoadDeferredProps().AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Missing("live").Etc()
		})
}
