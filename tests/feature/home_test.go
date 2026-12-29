package feature_test

import (
	"slices"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/analytics"
	"app/database/factories"
	"app/models"
	"app/services"
	"app/tests"
)

// memberOfSecondSite signs in an admin of site 2 ("Mine", CHF,
// Europe/Zurich) who does not belong to site 1 ("Other", EUR, UTC).
func memberOfSecondSite(t *testing.T, client *laraveltest.Client) (*laraveltest.Client, models.User) {
	user := client.Create(factories.User)
	insert := func(table string, values ...db.Values) {
		t.Helper()
		must(t, db.Table(table).Insert(client.Context(), values...))
	}
	insert("organizations", db.Values{"id": 1, "name": "Other"}, db.Values{"id": 2, "name": "Member"})
	insert("sites", db.Values{"id": 1, "name": "Other", "domain": "other.test", "organization_id": 1, "public_key": "other", "currency": "EUR", "timezone": "UTC"},
		db.Values{"id": 2, "name": "Mine", "domain": "mine.test", "organization_id": 2, "public_key": "mine", "currency": "CHF", "timezone": "Europe/Zurich"})
	insert("organization_user", db.Values{"organization_id": 2, "user_id": user.ID, "role": "admin"})

	return client.ActingAs(&user), user
}

func TestTheLandingHostLetsGuestsPreviewTheDemoWithoutASite(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_LANDING": "true"}))

	client.Get("/").AssertOK().AssertInertia("Landing").AssertProp("repository", "https://github.com/xreal/spur")
	client.Get("/demo").AssertOK().AssertInertia("Workspace")
}

func TestAMerchantsInstallOpensTheDashboardAndHasNoDemo(t *testing.T) {
	// Stated, not assumed: a developer's .env turns the landing on.
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_LANDING": "false"}))

	client.Get("/").AssertRedirect("/admin")
	client.Get("/demo").AssertNotFound()
}

func TestTheMorningPulseShowsOnlyTheMembersSite(t *testing.T) {
	client := tests.New(t)
	client.Get("/admin").AssertRedirect("/login")
	client.Get("/admin/1").AssertRedirect("/login")

	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, user := memberOfSecondSite(t, client)

	member.Get("/admin/1").AssertNotFound()
	page := member.Get("/admin/2").AssertOK().AssertInertia("Home").
		AssertProp("site", map[string]any{"id": 2, "name": "Mine", "currency": "CHF"}).
		AssertProp("sites", []map[string]any{{"id": 2, "name": "Mine", "currency": "CHF"}}).
		AssertDeferredIn("pulse", "pulse").
		AssertDeferredIn("products", "products").
		AssertDeferredIn("searches", "searches").
		AssertDeferredIn("channels", "channels").
		AssertDeferredIn("now", "now").
		AssertDeferredIn("tracking", "tracking")

	page.LoadDeferredProps().
		AssertProp("tracking.lastHour", nil).
		AssertProp("pulse.currency", "CHF").
		AssertProp("pulse.current.totals.revenue", 200).
		AssertProp("pulse.current.totals.sales.net", 160).
		// A period with unsplit orders has no sales at all, never zero ones.
		AssertProp("pulse.against.0.totals.sales", nil).
		AssertProp("products.0.sku", "SKU-2").
		AssertProp("now.active", 2).
		AssertProp("pulse.current.stock.unavailable", 2).
		AssertProp("searches", []map[string]any{{"query": "query-2", "searches": 2}}).
		AssertProp("channels.currency", "CHF").
		AssertProp("channels.rows.0.key", "channels-2")
	for _, site := range fake.sites {
		if site != 2 {
			t.Fatalf("read site %d for a member of site 2", site)
		}
	}

	_, err := db.Table("organization_user").WhereEq("user_id", user.ID).Delete(client.Context())
	must(t, err)
	page.LoadDeferredGroups("pulse").AssertNotFound()
}

// At 23:30 UTC on December 12 it is already December 13 in Zurich, so the
// site's today is the 13th and its last completed day the 12th.
func TestTheMorningPulseComparesTheChosenPeriodInTheSitesZone(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, time.December, 12, 23, 30, 0, 0, time.UTC))
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	today := map[string]any{"from": "2026-12-13", "to": "2026-12-13"}
	for _, c := range []struct {
		query string
		want  map[string]any
	}{
		{"", today},
		{"?from=2026-12-01&to=2026-12-07", map[string]any{"from": "2026-12-01", "to": "2026-12-07"}},
		{"?from=2026-12-13&to=2026-12-13", map[string]any{"from": "2026-12-13", "to": "2026-12-13"}},
		{"?from=2026-09-15&to=2026-12-13", map[string]any{"from": "2026-09-15", "to": "2026-12-13"}},
		{"?from=2026-12-07&to=2026-12-01", today},
		{"?from=2026-12-01&to=2026-12-14", today},
		{"?from=2026-09-14&to=2026-12-13", today},
		{"?from=2026-12-01&to=not-a-date", today},
	} {
		member.Get("/admin/2"+c.query).AssertOK().
			AssertProp("period", c.want).
			AssertProp("today", "2026-12-13").
			LoadDeferredGroups("pulse").AssertOK().
			AssertProp("pulse.period", c.want)
	}

	got := fake.periods[1]
	want := []date.Date{{Year: 2026, Month: time.December, Day: 1}, {Year: 2026, Month: time.December, Day: 7}}
	if got.From != want[0] || got.To != want[1] {
		t.Fatalf("pulse read %s to %s, want %s to %s", got.From, got.To, want[0], want[1])
	}
}

func TestTheOverviewIsHeldAgainstTheEarlierPeriodsTheLinkAsksFor(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, time.December, 12, 9, 40, 0, 0, time.UTC))
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	const month = "from=2026-11-01&to=2026-11-30"
	for _, c := range []struct {
		query string
		want  []analytics.Comparison
	}{
		{"", []analytics.Comparison{"previous", "week"}},
		{"?compare=off", []analytics.Comparison{}},
		{"?compare=year", []analytics.Comparison{"year"}},
		{"?compare=year,week,previous", []analytics.Comparison{"week", "year"}},
		{"?" + month, []analytics.Comparison{"previous", "year"}},
		// A month has no "same weekday last week"; the nearest free one stands in.
		{"?compare=week&" + month, []analytics.Comparison{"previous"}},
		{"?compare=nonsense", []analytics.Comparison{"previous"}},
	} {
		member.Get("/admin/2"+c.query).AssertOK().AssertProp("against", c.want).LoadDeferredGroups("pulse").AssertOK()
		if got := fake.against[len(fake.against)-1]; !slices.Equal(got, c.want) {
			t.Errorf("%q compares with %v, want %v", c.query, got, c.want)
		}
	}

	member.Get("/admin/2").
		AssertProp("comparisons.0", map[string]any{"key": "previous", "period": map[string]any{"from": "2026-12-11", "to": "2026-12-11"}}).
		AssertProp("comparisons.1", map[string]any{"key": "week", "period": map[string]any{"from": "2026-12-05", "to": "2026-12-05"}})
}

func TestAnUnavailableClickHouseLeavesThePageStanding(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2").AssertOK().LoadDeferredProps().AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Missing("pulse").Missing("products").Missing("searches").Etc()
		})
}
