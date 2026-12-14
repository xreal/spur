package analytics_test

import (
	"testing"

	"app/analytics"
	"app/pkg/events"
)

func TestPagesCountViewsAndWhatTheirReadersDid(t *testing.T) {
	clickhouse, conn := open(t)
	read := func(session uint64, path string, device events.Device) event {
		return event{site: 7, day: monday, name: "page_view", session: session, path: path, device: device}
	}
	left := func(session uint64, path string, engaged uint32, scroll uint8) event {
		return event{site: 7, day: monday, name: "engagement", session: session, path: path, engaged: engaged, scroll: scroll}
	}
	track(t, conn,
		read(1, "/blog/sofas", events.Mobile), read(1, "/blog/sofas", events.Mobile), read(2, "/blog/sofas", events.Desktop),
		left(1, "/blog/sofas", 40_000, 90), left(2, "/blog/sofas", 20_000, 30),
		event{site: 7, day: monday, name: "outbound_click", session: 2, path: "/blog/sofas", props: map[string]string{"domain": "maker.example"}},
		read(3, "/", events.Desktop),
		event{site: 7, day: monday.AddDays(-1), name: "page_view", session: 4, path: "/"},
		event{site: 8, day: monday, name: "page_view", session: 5, path: "/neighbour"},
	)

	pages, err := clickhouse.Pages(t.Context(), 7, week, analytics.PageFilter{}, 10)
	must(t, err)
	equal(t, "pages", pages.Pages, []analytics.Page{
		{Path: "/blog/sofas", Views: 3, Visitors: 2, Engagements: 2, EngagedMillis: 60_000, Scroll: 120, OutboundClicks: 1},
		{Path: "/", Views: 1, Visitors: 1},
	})

	mobile, err := clickhouse.Pages(t.Context(), 7, week, analytics.PageFilter{Device: analytics.Mobile}, 10)
	must(t, err)
	equal(t, "on phones", mobile.Pages, []analytics.Page{{Path: "/blog/sofas", Views: 2, Visitors: 1}})

	blog, err := clickhouse.Pages(t.Context(), 7, week, analytics.PageFilter{Prefix: "/blog/", Device: "toaster"}, 10)
	must(t, err)
	equal(t, "below /blog/", len(blog.Pages), 1)
	equal(t, "filter", blog.Filter, analytics.PageFilter{Prefix: "/blog/"})
}

func TestExitsRankTheHostsVisitorsLeftFor(t *testing.T) {
	clickhouse, conn := open(t)
	click := func(session uint64, path, domain string) event {
		return event{site: 7, day: tuesday, name: "outbound_click", session: session, path: path, props: map[string]string{"domain": domain}}
	}
	track(t, conn,
		click(1, "/blog/sofas", "maker.example"), click(1, "/blog/sofas", "maker.example"), click(2, "/", "maker.example"),
		click(3, "/", "instagram.com"),
		event{site: 8, day: tuesday, name: "outbound_click", session: 4, path: "/", props: map[string]string{"domain": "neighbour.example"}},
	)

	exits, err := clickhouse.Exits(t.Context(), 7, week, analytics.PageFilter{}, 10)
	must(t, err)
	equal(t, "exits", exits.Exits, []analytics.Exit{
		{Domain: "maker.example", Clicks: 3, Visitors: 2},
		{Domain: "instagram.com", Clicks: 1, Visitors: 1},
	})

	blog, err := clickhouse.Exits(t.Context(), 7, week, analytics.PageFilter{Prefix: "/blog/"}, 10)
	must(t, err)
	equal(t, "from the blog", blog.Exits, []analytics.Exit{{Domain: "maker.example", Clicks: 2, Visitors: 1}})
}

func TestGoalsCountAMerchantsOwnEventsAgainstVisits(t *testing.T) {
	clickhouse, conn := open(t)
	goal := func(session uint64, name, path string, how arrival) event {
		return event{site: 7, day: monday, name: name, session: session, path: path, arrived: how}
	}
	var rows []event
	for session := range uint64(4) {
		rows = append(rows, visit(7, session+1, monday, typedIn, 1, "")...)
	}
	track(t, conn, append(rows,
		goal(1, "newsletter_signup", "/blog/sofas", searched),
		goal(1, "newsletter_signup", "/blog/sofas", searched),
		goal(2, "newsletter_signup", "/", typedIn),
		goal(3, "size_guide_open", "/p/sofa", typedIn),
		goal(3, "product_view", "/p/sofa", typedIn),
		event{site: 8, day: monday, name: "newsletter_signup", session: 9},
	)...)

	goals, err := clickhouse.Goals(t.Context(), 7, week, analytics.GoalFilter{}, 10)
	must(t, err)
	equal(t, "visits", goals.Visits, uint64(4))
	equal(t, "goals", goals.Goals, []analytics.Goal{
		{Key: "newsletter_signup", Events: 3, Visitors: 2},
		{Key: "size_guide_open", Events: 1, Visitors: 1},
	})
	equal(t, "no breakdown without a goal", goals.Sources, []analytics.Goal{})

	signups, err := clickhouse.Goals(t.Context(), 7, week, analytics.GoalFilter{Goal: "newsletter_signup"}, 10)
	must(t, err)
	equal(t, "by source", signups.Sources, []analytics.Goal{
		{Key: "organic_search", Events: 2, Visitors: 1},
		{Key: "direct", Events: 1, Visitors: 1},
	})
	equal(t, "by page", signups.Pages, []analytics.Goal{
		{Key: "/blog/sofas", Events: 2, Visitors: 1},
		{Key: "/", Events: 1, Visitors: 1},
	})

	builtin, err := clickhouse.Goals(t.Context(), 7, week, analytics.GoalFilter{Goal: "product_view"}, 10)
	must(t, err)
	equal(t, "a built-in event is no goal", builtin.Filter.Goal, "")
}

func TestSearchesShowTextTwoSessionsTypedAndCountEverySearch(t *testing.T) {
	clickhouse, conn := open(t)
	search := func(session uint64, query string, results uint16) event {
		return event{site: 7, day: monday, name: "search", session: session, query: query, results: results}
	}
	track(t, conn,
		search(1, "whispered once", 0), search(1, "whispered once", 0),
		search(1, "sofa bed", 0), search(2, "sofa bed", 0),
		search(1, "lamp", 12), search(2, "lamp", 12), search(3, "lamp", 0),
		event{site: 8, day: monday, name: "search", session: 4, query: "neighbour"},
		event{site: 8, day: monday, name: "search", session: 5, query: "neighbour"},
	)

	all, err := clickhouse.Searches(t.Context(), 7, week, false, 10)
	must(t, err)
	equal(t, "terms", all.Terms, []analytics.SearchTerm{
		{Query: "lamp", Searches: 3, ZeroResults: 1},
		{Query: "sofa bed", Searches: 2, ZeroResults: 2},
	})
	equal(t, "total", all.Total, analytics.SearchCounts{Searches: 7, ZeroResults: 5})

	empty, err := clickhouse.Searches(t.Context(), 7, week, true, 10)
	must(t, err)
	equal(t, "without results", empty.Terms, []analytics.SearchTerm{
		{Query: "sofa bed", Searches: 2, ZeroResults: 2},
		{Query: "lamp", Searches: 3, ZeroResults: 1},
	})
}
