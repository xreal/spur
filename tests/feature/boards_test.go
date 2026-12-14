package feature_test

import (
	"slices"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/webtest"

	"app/analytics/catalog"
	"app/services"
	"app/tests"
)

type widget = map[string]any

// newsletter is the board of CUSTOM-BOARDS.md stage 2: signups per day,
// their rate per 100 sessions, split by channel and by the prop source, and
// what the size guide does to conversion.
var newsletter = []widget{
	{"id": "w1", "size": "l", "title": "Signups per day", "chart": "trend", "query": widget{"metric": "event_count", "event": "newsletter_signup", "by": "day"}},
	{"id": "w2", "size": "s", "title": "Signups per 100 sessions", "chart": "kpi", "query": widget{"metric": "event_rate", "event": "newsletter_signup"}},
	{"id": "w3", "size": "m", "title": "By channel", "chart": "bars", "query": widget{"metric": "event_count", "event": "newsletter_signup", "by": "channel"}},
	{"id": "w4", "size": "m", "title": "By source", "chart": "bars", "query": widget{"metric": "event_count", "event": "newsletter_signup", "by": "prop", "prop": "source"}},
	{"id": "w5", "size": "m", "title": "Size guide and conversion", "chart": "bars", "query": widget{"metric": "event_conversion", "event": "size_guide_open", "by": "presence"}},
	{"id": "w6", "size": "s", "title": "Quote value", "chart": "kpi", "query": widget{"metric": "event_value_sum", "event": "quote_request", "unit": "pieces"}},
}

func TestAManagerBuildsTheNewsletterBoard(t *testing.T) {
	client := tests.New(t)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	manager, _ := memberOfSecondSite(t, client)

	manager.From("/admin/2/boards").PostJSON("/admin/2/boards", map[string]any{"name": "Newsletter"}).AssertRedirect("/admin/2/boards/1")
	manager.From("/admin/2/event-units").PutJSON("/admin/2/event-units", map[string]any{"event": "quote_request", "unit": "money"}).AssertRedirectBackWithoutErrors()
	manager.From("/admin/2/boards/1").PutJSON("/admin/2/boards/1", map[string]any{"name": "Newsletter", "widgets": newsletter}).AssertRedirectBackWithoutErrors()

	board := manager.Get("/admin/2/boards/1").AssertOK().AssertInertia("Board").
		AssertProp("board.name", "Newsletter").
		AssertProp("board.widgets.3.query", widget{"metric": "event_count", "event": "newsletter_signup", "by": "prop", "prop": "source"}).
		AssertProp("board.widgets.5.query", widget{"metric": "event_value_sum", "event": "quote_request"}).
		AssertProp("board.widgets.4.available", true).
		AssertPropMissing("editor")

	board.LoadDeferredProps().
		AssertProp("widget_w1.current.rows", []map[string]any{{"key": "newsletter_signup", "value": 2}}).
		AssertProp("widget_w6.current.unit", "money")
	// The two KPIs and the trend read the period before as well.
	if len(fake.queries) != len(newsletter)+3 || slices.ContainsFunc(fake.sites, func(site uint32) bool { return site != 2 }) {
		t.Fatalf("read %v for sites %v, want each widget of site 2", fake.queries, fake.sites)
	}

	board.ReloadOnly("editor").
		AssertProp("editor.events.0", map[string]any{"name": "signup_2", "props": []string{"source"}}).
		AssertProp("editor.units", map[string]any{"quote_request": "money"})
	manager.Get("/admin/2/boards").AssertProp("boards", []map[string]any{{"id": 1, "name": "Newsletter", "widgets": len(newsletter)}})
}

func TestBoardNamesStayApartFromEachOtherAndTheOverview(t *testing.T) {
	client := tests.New(t)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	manager, _ := memberOfSecondSite(t, client)
	manager.From("/admin/2/boards").PostJSON("/admin/2/boards", map[string]any{"name": "Newsletter"})

	manager.From("/admin/2/boards").PostJSON("/admin/2/boards", map[string]any{"name": "newsletter"}).AssertInvalid("name")
	manager.From("/admin/2/boards").PostJSON("/admin/2/boards", map[string]any{"name": "Overview"}).AssertInvalid("name")
	manager.Get("/admin/2").AssertProp("board.source", "default")
}

func TestMembersReadBoardsButOnlyManagersChangeThem(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	manager, _ := memberOfSecondSite(t, client)
	manager.From("/admin/2/boards").PostJSON("/admin/2/boards", map[string]any{"name": "Newsletter"})
	member := teammate(t, client)

	member.Get("/admin/2/boards/1").AssertOK()
	member.PostJSON("/admin/2/boards", map[string]any{"name": "Mine"}).AssertForbidden()
	member.PutJSON("/admin/2/boards/1", map[string]any{"name": "Renamed", "widgets": newsletter}).AssertForbidden()
	member.DeleteJSON("/admin/2/boards/1", nil).AssertForbidden()
	member.PutJSON("/admin/2/event-units", map[string]any{"event": "quote_request", "unit": "money"}).AssertForbidden()
	client.AssertDatabaseHas("boards", map[string]any{"name": "Newsletter"})
}

func TestAnotherSitesBoardIsNotFound(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	manager, _ := memberOfSecondSite(t, client)
	must(t, db.Table("boards").Insert(client.Context(), db.Values{"site_id": 1, "name": "Theirs", "layout": `{"version":2,"widgets":[]}`, "created_at": time.Now(), "updated_at": time.Now()}))

	manager.Get("/admin/2/boards/1").AssertNotFound()
	manager.Get("/admin/1/boards/1").AssertNotFound()
	manager.PutJSON("/admin/2/boards/1", map[string]any{"name": "Mine", "widgets": []widget{}}).AssertNotFound()
	manager.DeleteJSON("/admin/2/boards/1", nil).AssertNotFound()
	manager.Get("/admin/2/boards").AssertProp("boards", []any{})
	client.AssertDatabaseHas("boards", map[string]any{"site_id": 1, "name": "Theirs"})
}

func TestABoardSavesOnlyWidgetsTheCatalogCanRead(t *testing.T) {
	client := tests.New(t)
	manager, _ := memberOfSecondSite(t, client)
	manager.From("/admin/2/boards").PostJSON("/admin/2/boards", map[string]any{"name": "Newsletter"})
	query := func(fields widget) widget {
		w := widget{"id": "w1", "size": "m", "title": "Signups", "chart": "bars"}
		for key, value := range fields {
			w[key] = value
		}
		return w
	}

	for _, tc := range []struct {
		widget widget
		field  string
	}{
		{query(widget{"query": widget{"metric": "net_profit"}}), "widgets.0.query"},
		{query(widget{"query": widget{"metric": "event_count", "event": "purchase", "by": "channel"}}), "widgets.0.query"},
		{query(widget{"query": widget{"metric": "event_count", "event": "newsletter_signup", "by": "prop"}}), "widgets.0.query"},
		{query(widget{"chart": "trend", "query": widget{"metric": "event_count", "event": "newsletter_signup", "by": "channel"}}), "widgets.0.query"},
		{query(widget{"chart": "funnel", "steps": []string{"cart_viewed"}, "query": widget{"metric": "event_sessions"}}), "widgets.0.query"},
		{query(widget{"chart": "pie", "query": widget{"metric": "sessions"}}), "widgets.0.chart"},
		{query(widget{"id": "W 1", "query": widget{"metric": "sessions", "by": "store"}}), "widgets.0.id"},
	} {
		manager.From("/admin/2/boards/1").PutJSON("/admin/2/boards/1", map[string]any{"name": "Newsletter", "widgets": []widget{tc.widget}}).AssertInvalid(tc.field)
	}

	crowded := make([]widget, 13)
	for i := range crowded {
		crowded[i] = query(widget{"id": "w" + string(rune('a'+i)), "query": widget{"metric": "sessions", "by": "store"}})
	}
	manager.PutJSON("/admin/2/boards/1", map[string]any{"name": "Newsletter", "widgets": crowded}).AssertInvalid("widgets")
	manager.Get("/admin/2/boards/1").AssertInertiaMatches(func(props *webtest.JSON) { props.Count("board.widgets", 0).Etc() })
}

// A metric may leave the catalog after a board was saved. The board still
// opens; the widget says it is gone and is never read.
func TestAWidgetWhoseMetricLeftTheCatalogIsNoLongerAvailable(t *testing.T) {
	client := tests.New(t)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	manager, _ := memberOfSecondSite(t, client)
	must(t, db.Table("boards").Insert(client.Context(), db.Values{"site_id": 2, "name": "Old", "layout": `{"version":2,"widgets":[
		{"id":"w1","type":"query","size":"m","title":"Gone","chart":"kpi","query":{"metric":"net_profit"}},
		{"id":"w2","type":"query","size":"m","title":"Sessions","chart":"kpi","query":{"metric":"sessions"}}]}`,
		"created_at": time.Now(), "updated_at": time.Now()}))

	manager.Get("/admin/2/boards/1").AssertOK().
		AssertProp("board.widgets.0.available", false).
		AssertProp("board.widgets.1.available", true).
		LoadDeferredProps().
		AssertPropMissing("widget_w1").
		AssertProp("widget_w2.current.metric", "sessions")
	if slices.ContainsFunc(fake.queries, func(q catalog.Query) bool { return q != catalog.Query{Metric: "sessions"} }) {
		t.Fatalf("read %v, want only the sessions widget", fake.queries)
	}
}
