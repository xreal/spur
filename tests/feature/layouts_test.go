package feature_test

import (
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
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
		AssertProp("board.layout.widgets.0", map[string]any{"id": "performance", "type": "panel", "size": "l", "least": "t", "hidden": false}).
		AssertProp("board.default.widgets.8", map[string]any{"id": "searches", "type": "panel", "size": "s", "least": "s", "hidden": false})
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
		AssertProp("board.layout.widgets.0", map[string]any{"id": "searches", "type": "panel", "size": "l", "least": "s", "hidden": false}).
		AssertProp("board.layout.widgets.1", map[string]any{"id": "products", "type": "panel", "size": "s", "least": "s", "hidden": true}).
		// Widgets the layout does not name yet join behind the one they follow on Spur's own board.
		AssertProp("board.layout.widgets.3.id", "funnel").
		AssertProp("board.layout.widgets.6.id", "performance").
		AssertProp("board.layout.widgets.7.id", "trend").
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("board.layout.widgets", 9).Etc() })

	page.LoadDeferredProps().
		AssertProp("searches", []map[string]any{{"query": "query-2", "searches": 2}}).
		AssertProp("pulse.current.stock.unavailable", 2).
		AssertPropMissing("products").
		AssertPropMissing("channels")
	if len(fake.reports) != 0 {
		t.Fatalf("read channels %v for a board that hides them", fake.reports)
	}
}

func TestAWidgetNeverGetsLessRoomThanItsFiguresNeed(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	member, _ := memberOfSecondSite(t, client)

	arrange(member, "layout", widgets{
		{"id": "products", "size": "q"},
		{"id": "trend", "size": "s"},
		{"id": "sales", "size": "t"},
	})

	board := member.Get("/admin/2").AssertOK()
	board.AssertProp("board.layout.widgets.0.id", "products").AssertProp("board.layout.widgets.0.size", "s")
	board.AssertProp("board.layout.widgets.3.id", "trend").AssertProp("board.layout.widgets.3.size", "m")

	// Layouts saved before a widget had a least size are held to it when they are shown.
	must(t, model.Create(client.Context(), &models.Board{SiteID: 2, Name: models.OverviewBoard, Layout: db.NewJSON(models.Layout{
		Version: models.LayoutVersion, Widgets: []models.Widget{{ID: "sales", Size: models.Small}},
	})}))
	teammate(t, client).Get("/admin/2").AssertOK().
		AssertProp("board.source", "team").
		AssertProp("board.layout.widgets.0.id", "sales").
		AssertProp("board.layout.widgets.0.size", "m")
}

func TestARowClosesWhenAWidgetIsLeftOut(t *testing.T) {
	size := func(layout models.Layout, id string) models.Size {
		return layout.Widgets[slices.Index(layout.IDs(), id)].Size
	}
	layout := models.OverviewLayout

	without := layout.Without("now")
	if slices.Contains(without.IDs(), "now") || size(without, "trend") != models.Large {
		t.Fatalf("the trend did not take the row: %+v", without.Widgets)
	}
	if size(layout, "trend") != models.TwoThirds {
		t.Fatal("leaving a widget out changed the layout it came from")
	}
	if size(layout.Without("searches"), "visits") != models.Large || len(layout.Without("nothing").Widgets) != len(layout.Widgets) {
		t.Fatal("only the row of the widget left out may change")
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
