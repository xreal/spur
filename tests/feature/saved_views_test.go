package feature_test

import (
	"fmt"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/webtest"

	"app/services"
	"app/tests"
)

// At noon UTC on December 13 it is December 13 in Zurich too, so the last
// completed day of site 2 is the 12th.
func TestASavedViewKeepsItsPeriodRelativeUnlessItFixesTheDays(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, time.December, 13, 12, 0, 0, 0, time.UTC))
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	member, _ := memberOfSecondSite(t, client)
	save := func(view map[string]any) {
		member.From("/admin/2/sales").PostJSON("/admin/2/views", view).AssertRedirectBackWithoutErrors()
	}

	save(map[string]any{"name": "PayPal this week", "path": "sales", "query": "payment_method=paypal&from=2026-12-01&to=2026-12-07", "days": 7})
	save(map[string]any{"name": "Today", "path": "", "query": "", "days": 0})
	save(map[string]any{"name": "Black Friday", "path": "acquisition", "query": "compare=off", "from": "2026-11-27", "to": "2026-11-30"})
	save(map[string]any{"name": "Phones", "path": "health", "query": "device=mobile"})

	client.TravelTo(time.Date(2026, time.December, 20, 12, 0, 0, 0, time.UTC))
	member.Get("/admin/2/sales").AssertOK().
		AssertProp("views.0.name", "PayPal this week").
		AssertProp("views.0.href", "/admin/2/sales?from=2026-12-13&payment_method=paypal&to=2026-12-19").
		AssertProp("views.1.href", "/admin/2?from=2026-12-20&to=2026-12-20").
		AssertProp("views.2.href", "/admin/2/acquisition?compare=off&from=2026-11-27&to=2026-11-30").
		AssertProp("views.3.href", "/admin/2/health?device=mobile")
}

func TestASavedViewNamesAScreenAndAtMostNinetyDays(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)
	save := func(view map[string]any) *webtest.Response {
		return member.From("/admin/2").PostJSON("/admin/2/views", view)
	}

	save(map[string]any{"name": "", "path": "settings", "days": 91}).AssertInvalid("name", "path", "days")
	save(map[string]any{"name": "Half", "from": "2026-11-01"}).AssertInvalid("to")
	save(map[string]any{"name": "Backwards", "from": "2026-11-30", "to": "2026-11-01"}).AssertInvalid("to")
	save(map[string]any{"name": "Too long", "from": "2026-01-01", "to": "2026-06-30"}).AssertInvalid("to")
	client.AssertDatabaseCount("saved_views", 0)

	for range 20 {
		save(map[string]any{"name": "Overview", "days": 30}).AssertRedirectBackWithoutErrors()
	}
	save(map[string]any{"name": "One more", "days": 30}).AssertInvalid("name")
}

func TestMembersSeeAndDeleteOnlyTheirOwnViews(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	member, user := memberOfSecondSite(t, client)
	other := teammate(t, client)

	member.From("/admin/2").PostJSON("/admin/2/views", map[string]any{"name": "Mine", "days": 7}).AssertRedirectBackWithoutErrors()
	id, err := db.Table("saved_views").WhereEq("user_id", user.ID).Value[int64](client.Context(), "id")
	must(t, err)

	other.Get("/admin/2").AssertProp("views", []any{})
	other.DeleteJSON(fmt.Sprint("/admin/2/views/", id), nil).AssertNotFound()
	member.PostJSON("/admin/1/views", map[string]any{"name": "Theirs", "days": 7}).AssertNotFound()
	client.PostJSON("/admin/2/views", map[string]any{"name": "Guest", "days": 7}).AssertUnauthorized()

	member.From("/admin/2").DeleteJSON(fmt.Sprint("/admin/2/views/", id), nil).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseCount("saved_views", 0)
}
