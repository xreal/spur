package feature_test

import (
	"testing"

	"go.laravel.com/webtest"

	"app/services"
	"app/tests"
)

func TestCustomersShowOnlyTheMembersSite(t *testing.T) {
	client := tests.New(t)
	client.Get("/admin/2/customers").AssertRedirect("/login")

	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/1/customers").AssertNotFound()
	member.Get("/admin/2/customers").AssertOK().AssertInertia("Customers").
		AssertProp("site", map[string]any{"id": 2, "name": "Mine", "currency": "CHF"}).
		AssertDeferredIn("customers", "customers").
		AssertDeferredIn("cohorts", "cohorts").
		AssertDeferredIn("orderValues", "orderValues").
		AssertDeferredIn("journeys", "journeys").
		LoadDeferredProps().
		AssertProp("customers.currency", "CHF").
		AssertProp("customers.current.returning.orders", 2).
		AssertProp("cohorts.months.0.buyers", 2).
		AssertProp("orderValues.currency", "CHF").
		AssertProp("orderValues.orders", 2).
		AssertProp("journeys.buyers", 2)
	for _, site := range fake.sites {
		if site != 2 {
			t.Fatalf("read site %d for a member of site 2", site)
		}
	}
}

func TestAnUnavailableClickHouseLeavesCustomersStanding(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2/customers").AssertOK().LoadDeferredProps().AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Missing("customers").Missing("cohorts").Missing("orderValues").Missing("journeys").Etc()
		})
}
