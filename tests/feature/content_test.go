package feature_test

import (
	"strings"
	"testing"

	"app/analytics"
	"app/services"
	"app/tests"
)

func TestPagesAndSearchShowOnlyTheMembersSite(t *testing.T) {
	client := tests.New(t)
	client.Get("/admin/2/pages").AssertRedirect("/login")

	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/1/pages").AssertNotFound()
	member.Get("/admin/2/pages").AssertOK().AssertInertia("PagesAndSearch").
		AssertProp("filter", map[string]any{"device": "", "prefix": "", "goal": "", "zero": false}).
		AssertDeferredIn("pages", "pages").
		AssertDeferredIn("landings", "landings").
		AssertDeferredIn("exits", "exits").
		AssertDeferredIn("searches", "searches").
		AssertDeferredIn("goals", "goals").
		LoadDeferredProps().
		AssertProp("pages.pages.0.path", "/site-2").
		AssertProp("landings.rows.0.key", "landings-2").
		AssertProp("exits.exits.0.domain", "site-2.example").
		AssertProp("searches.terms.0.query", "query-2").
		AssertProp("goals.goals.0.key", "goal_2")
	for _, site := range fake.sites {
		if site != 2 {
			t.Fatalf("read site %d for a member of site 2", site)
		}
	}
}

func TestPagesAndSearchReadTheirFiltersFromTheLink(t *testing.T) {
	client := tests.New(t)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	for _, c := range []struct {
		query string
		pages analytics.PageFilter
		goal  string
		zero  bool
	}{
		{"", analytics.PageFilter{}, "", false},
		{"?device=mobile&prefix=/blog/&goal=newsletter_signup&zero=1", analytics.PageFilter{Device: analytics.Mobile, Prefix: "/blog/"}, "newsletter_signup", true},
		{"?device=toaster&prefix=blog&goal=purchase&zero=yes", analytics.PageFilter{}, "", false},
		{"?prefix=/" + strings.Repeat("x", 200), analytics.PageFilter{}, "", false},
	} {
		fake.pages, fake.goals, fake.sources, fake.zero = nil, nil, nil, nil
		member.Get("/admin/2/pages"+c.query).AssertOK().
			LoadDeferredGroups("pages", "landings", "searches", "goals").AssertOK()
		if len(fake.pages) != 1 || fake.pages[0] != c.pages {
			t.Errorf("%q read pages %+v, want %+v", c.query, fake.pages, c.pages)
		}
		if want := (analytics.SourceFilter{Device: c.pages.Device, Landing: c.pages.Prefix}); len(fake.sources) != 1 || fake.sources[0] != want {
			t.Errorf("%q read landing pages %+v, want %+v", c.query, fake.sources, want)
		}
		if want := (analytics.GoalFilter{PageFilter: c.pages, Goal: c.goal}); len(fake.goals) != 1 || fake.goals[0] != want {
			t.Errorf("%q read goals %+v, want %+v", c.query, fake.goals, want)
		}
		if len(fake.zero) != 1 || fake.zero[0] != c.zero {
			t.Errorf("%q read searches without results %v, want %v", c.query, fake.zero, c.zero)
		}
	}
}
