package feature_test

import (
	"testing"
	"time"

	"app/analytics"
	"app/database/factories"
	"app/services"
	"app/tests"
)

func TestTheConnectPageShowsHowTheMembersShopConnects(t *testing.T) {
	client := tests.New(t)
	client.Get("/admin/2/connect").AssertRedirect("/login")
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	services.From(client.Context()).IngestURL = "https://in.mine.test"
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2/connect").AssertOK().AssertInertia("Connect").
		AssertProp("domain", "mine.test").
		AssertProp("snippet", `<script defer src="https://in.mine.test/s.js" data-site="mine"></script>`).
		AssertProp("storefrontEnv", "SPUR_URL=https://in.mine.test\nSPUR_SITE=mine").
		AssertProp("orbcartEnv", "SPUR_WEBHOOK_URL=http://example.com/webhooks/orbcart/mine").
		AssertProp("shops.orbcart", map[string]any{"url": "http://example.com/webhooks/orbcart/mine", "connected": false}).
		AssertDeferredIn("tracking", "tracking").
		AssertDeferredIn("arrival", "arrival")

	member.Get("/admin/1/connect").AssertNotFound()
	client.ActingAs(new(client.Create(factories.User))).Get("/admin/2/connect").AssertNotFound()
}

func TestTheConnectPagePollsForTheSitesFirstEvent(t *testing.T) {
	client := tests.New(t)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)
	page := member.Get("/admin/2/connect").AssertOK()

	page.ReloadOnly("arrival").AssertOK().AssertProp("arrival", nil).AssertPropMissing("tracking")

	fake.arrival = &analytics.Arrival{Name: "page_view", Path: "/sora", At: time.Date(2026, time.December, 14, 9, 30, 5, 0, time.UTC)}
	page.ReloadOnly("arrival").AssertOK().
		AssertProp("arrival", map[string]any{"name": "page_view", "path": "/sora", "at": "2026-12-14T09:30:05Z"})
	for _, site := range fake.sites {
		if site != 2 {
			t.Fatalf("read site %d for a member of site 2", site)
		}
	}
}
