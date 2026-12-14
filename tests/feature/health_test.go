package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/analytics"
	"app/models"
	"app/services"
	"app/tests"
)

func monitorOf(t *testing.T, client *laraveltest.Client, site int64, name string) models.Monitor {
	monitor := models.Monitor{
		SiteID: site, Name: name, URL: "https://shop.example/", Method: "GET",
		IntervalSeconds: 60, TimeoutMS: 10000, Enabled: true, NextCheckAt: date.Now(client.Context()),
	}
	must(t, model.Create(client.Context(), &monitor))

	return monitor
}

func TestHealthShowsOnlyTheMembersSite(t *testing.T) {
	client := tests.New(t)
	client.Get("/admin/2/health").AssertRedirect("/login")

	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)
	monitorOf(t, client, 1, "Theirs")
	mine := monitorOf(t, client, 2, "Mine")
	must(t, model.Create(client.Context(), &models.MonitorIncident{
		SiteID: 2, MonitorID: mine.ID, StartedAt: date.Now(client.Context()).Add(-time.Hour), Cause: "timeout", Detail: "The page didn't answer in time.",
	}))

	member.Get("/admin/1/health").AssertNotFound()
	page := member.Get("/admin/2/health").AssertOK().AssertInertia("Health").
		AssertProp("site", map[string]any{"id": 2, "name": "Mine", "currency": "CHF"}).
		AssertProp("monitors.0.name", "Mine").
		AssertProp("maxMonitors", 5).
		AssertProp("incidents.0.cause", "timeout").
		AssertDeferredIn("uptime", "uptime").
		AssertDeferredIn("vitals", "vitals", "pages").
		AssertDeferredIn("speed", "speed").
		AssertDeferredIn("tracking", "tracking")
	if monitors := page.Prop[[]map[string]any]("monitors"); len(monitors) != 1 {
		t.Errorf("monitors: %+v", monitors)
	}

	page.LoadDeferredProps().
		AssertProp("uptime.history.0.quarter", map[string]any{"checks": 100, "failed": 1}).
		AssertProp("uptime.latency.0.monitorId", 2).
		AssertProp("vitals.current.lcp.p75", 2000).
		AssertProp("pages.minSamples", 100).
		AssertProp("pages.pages.0.path", "/site-2").
		AssertProp("speed.buckets.0.visits", 2).
		AssertProp("tracking.visitors", 20)
	for _, site := range fake.sites {
		if site != 2 {
			t.Fatalf("read site %d for a member of site 2", site)
		}
	}
}

func TestUptimeLooksBackNinetyDaysWhateverThePeriod(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, time.December, 12, 9, 30, 0, 0, time.UTC))
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2/health?from=2026-12-01&to=2026-12-07").AssertOK().
		LoadDeferredGroups("uptime").AssertOK().
		AssertProp("uptime.period", map[string]any{"from": "2026-12-01", "to": "2026-12-07"})

	today := date.Date{Year: 2026, Month: time.December, Day: 12}
	if len(fake.periods) != 1 || fake.periods[0].From != today.AddDays(-89) || fake.periods[0].To != today {
		t.Errorf("history read %+v", fake.periods)
	}
}

func TestTheDeviceFilterComesFromTheLink(t *testing.T) {
	client := tests.New(t)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	for query, want := range map[string]analytics.Device{
		"":                analytics.AnyDevice,
		"?device=mobile":  analytics.Mobile,
		"?device=desktop": analytics.Desktop,
		"?device=toaster": analytics.AnyDevice,
	} {
		fake.devices = nil
		member.Get("/admin/2/health"+query).AssertOK().
			AssertProp("device", string(want)).
			LoadDeferredGroups("vitals", "speed").AssertOK().
			AssertProp("vitals.filter.device", string(want))
		if len(fake.devices) != 3 || fake.devices[0] != want || fake.devices[1] != want || fake.devices[2] != want {
			t.Errorf("%q read devices %v, want %q", query, fake.devices, want)
		}
	}
}

func TestTrackingTellsWhetherOrdersArrive(t *testing.T) {
	client := tests.New(t)
	client.FreezeSecond()
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	member, _ := memberOfSecondSite(t, client)
	now := date.Now(client.Context())
	insert := func(table string, values ...db.Values) {
		t.Helper()
		must(t, db.Table(table).Insert(client.Context(), values...))
	}
	insert("webhook_endpoints", db.Values{"site_id": 2, "provider": "orbcart", "created_at": now, "updated_at": now})
	insert("webhook_seen",
		db.Values{"site_id": 2, "event_id": "a", "seen_at": now.Add(-2 * time.Hour)},
		db.Values{"site_id": 2, "event_id": "b", "seen_at": now.Add(-time.Hour)},
		db.Values{"site_id": 1, "event_id": "c", "seen_at": now})
	insert("webhook_outbox",
		db.Values{"site_id": 2, "event_id": "a", "entries": "[]", "created_at": now, "attempts": 0, "flushed_at": now},
		db.Values{"site_id": 2, "event_id": "b", "entries": "[]", "created_at": now, "attempts": 3, "flushed_at": nil},
		db.Values{"site_id": 1, "event_id": "c", "entries": "[]", "created_at": now, "attempts": 0, "flushed_at": nil})

	page := member.Get("/admin/2/health").AssertOK().LoadDeferredGroups("tracking").AssertOK().
		AssertProp("tracking.webhooks.providers", []string{"orbcart"}).
		AssertProp("tracking.webhooks.pending", 1).
		AssertProp("tracking.webhooks.retrying", 1)
	last := page.Prop[time.Time]("tracking.webhooks.lastDelivery")
	if !last.Equal(now.Add(-time.Hour)) {
		t.Errorf("last delivery %s, want %s", last, now.Add(-time.Hour))
	}
	page.AssertProp("tracking.visitors", 20)
}

func TestTheOverviewKnowsWhetherTheShopIsReachable(t *testing.T) {
	client := tests.New(t)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)
	monitorOf(t, client, 1, "Theirs")
	monitorOf(t, client, 2, "Mine")

	member.Get("/admin/2").AssertOK().
		AssertProp("monitors.0.name", "Mine").
		AssertDeferredIn("vitals", "mobileVitals").
		LoadDeferredGroups("vitals").AssertOK().
		AssertProp("mobileVitals.filter.device", "mobile")
	if len(fake.devices) != 1 || fake.devices[0] != analytics.Mobile {
		t.Errorf("read vitals for %v, want mobile", fake.devices)
	}
}
