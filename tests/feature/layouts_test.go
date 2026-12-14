package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/services"
	"app/tests"
)

type widgets = []map[string]any

func arrange(member *laraveltest.Client, path string, layout widgets) {
	member.From("/admin/2").PutJSON("/admin/2/"+path, map[string]any{"widgets": layout}).AssertRedirectBackWithoutErrors()
}

// teammate signs in another member of site 2's organization.
func teammate(t *testing.T, client *laraveltest.Client) *laraveltest.Client {
	user := client.Create(factories.User)
	must(t, db.Table("organization_user").Insert(client.Context(), db.Values{"organization_id": 2, "user_id": user.ID}))

	return client.ActingAs(&user)
}

func TestTheOverviewStartsAsSpurArrangesIt(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2").AssertOK().
		AssertProp("board.source", "default").
		AssertProp("board.layout.widgets.0", map[string]any{"id": "performance", "type": "panel", "size": "l", "hidden": false}).
		AssertProp("board.default.widgets.6", map[string]any{"id": "searches", "type": "panel", "size": "m", "hidden": false})
}

func TestAMemberArrangesTheOverviewAndHiddenPanelsAreNeverRead(t *testing.T) {
	client := tests.New(t)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	arrange(member, "layout", widgets{
		{"id": "searches", "size": "l"},
		{"id": "products", "size": "s", "hidden": true},
		{"id": "channels", "size": "m", "hidden": true},
		{"id": "searches", "size": "s"},
	})

	page := member.Get("/admin/2").AssertOK().
		AssertProp("board.source", "member").
		AssertProp("board.layout.widgets.0", map[string]any{"id": "searches", "type": "panel", "size": "l", "hidden": false}).
		AssertProp("board.layout.widgets.1", map[string]any{"id": "products", "type": "panel", "size": "s", "hidden": true}).
		AssertProp("board.layout.widgets.3", map[string]any{"id": "performance", "type": "panel", "size": "l", "hidden": false}).
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("board.layout.widgets", 7).Etc() })

	page.LoadDeferredProps().
		AssertProp("searches", []map[string]any{{"query": "query-2", "searches": 2}}).
		AssertProp("stock.current.unavailable", 2).
		AssertPropMissing("products").
		AssertPropMissing("channels")
	if len(fake.reports) != 0 {
		t.Fatalf("read channels %v for a board that hides them", fake.reports)
	}
}

func TestAMembersOwnLayoutComesBeforeTheTeamsUntilTheyDropIt(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	member, _ := memberOfSecondSite(t, client)
	other := teammate(t, client)

	arrange(member, "layout", widgets{{"id": "funnel", "size": "l"}})
	arrange(member, "team-layout", widgets{{"id": "channels", "size": "l"}})

	member.Get("/admin/2").AssertProp("board.source", "team").AssertProp("board.layout.widgets.0.id", "channels")
	other.Get("/admin/2").AssertProp("board.source", "team").AssertProp("board.layout.widgets.0.id", "channels")

	arrange(other, "layout", widgets{{"id": "visits", "size": "s"}})
	other.Get("/admin/2").AssertProp("board.source", "member").AssertProp("board.layout.widgets.0.id", "visits")
	member.Get("/admin/2").AssertProp("board.source", "team")

	other.From("/admin/2").DeleteJSON("/admin/2/layout", nil).AssertRedirectBackWithoutErrors()
	other.Get("/admin/2").AssertProp("board.source", "team").AssertProp("board.layout.widgets.0.id", "channels")
	client.AssertDatabaseCount("boards", 1)
}

func TestALayoutNamesOnlyTheOverviewsWidgets(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)

	member.PutJSON("/admin/2/layout", map[string]any{"widgets": widgets{{"id": "revenue", "size": "m"}, {"id": "funnel", "size": "xl"}}}).
		AssertInvalid("widgets.0.id", "widgets.1.size")
	member.PutJSON("/admin/2/team-layout", map[string]any{"widgets": widgets{}}).AssertInvalid("widgets")
	client.AssertDatabaseCount("boards", 0)
}

func TestOnlyMembersArrangeASitesOverview(t *testing.T) {
	client := tests.New(t)
	layout := map[string]any{"widgets": widgets{{"id": "funnel", "size": "m"}}}

	client.PutJSON("/admin/2/layout", layout).AssertUnauthorized()

	member, _ := memberOfSecondSite(t, client)
	member.PutJSON("/admin/1/layout", layout).AssertNotFound()
	member.PutJSON("/admin/1/team-layout", layout).AssertNotFound()
	client.AssertDatabaseCount("boards", 0)
}
