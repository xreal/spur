package feature_test

import (
	"strings"
	"testing"

	"app/analytics"
	"app/services"
	"app/tests"
)

func TestTheProductListShowsOnlyTheMembersSite(t *testing.T) {
	client := tests.New(t)
	client.Get("/admin/2/products").AssertRedirect("/login")

	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/1/products").AssertNotFound()
	member.Get("/admin/2/products").AssertOK().AssertInertia("Products").
		AssertProp("site", map[string]any{"id": 2, "name": "Mine", "currency": "CHF"}).
		AssertProp("detail", nil).
		AssertDeferredIn("stock", "stock").
		AssertDeferredIn("products", "products").
		LoadDeferredProps().
		AssertProp("products.products", []map[string]any{{"sku": "SKU-2", "views": 1, "carts": 0, "units": 0, "unavailable": 0}}).
		AssertProp("stock.current.unavailable", 2)
	for _, site := range fake.sites {
		if site != 2 {
			t.Fatalf("read site %d for a member of site 2", site)
		}
	}
}

func TestTheProductListReadsItsFilterFromTheLink(t *testing.T) {
	client := tests.New(t)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	for _, c := range []struct {
		query string
		want  analytics.ProductFilter
	}{
		{"", analytics.ProductFilter{Sort: analytics.ByViews, Page: 1, PerPage: 50}},
		{"?stock=out", analytics.ProductFilter{OutOfStock: true, Sort: analytics.ByUnavailable, Page: 1, PerPage: 50}},
		{"?sort=-carts&page=3", analytics.ProductFilter{Sort: analytics.ByCarts, Page: 3, PerPage: 50}},
		{"?sort=units&search=%20mug%20", analytics.ProductFilter{Search: "mug", Sort: analytics.ByUnits, Ascending: true, Page: 1, PerPage: 50}},
		{"?sort=revenue_cents&page=-4", analytics.ProductFilter{Sort: analytics.ByViews, Page: 1, PerPage: 50}},
		{"?search=" + strings.Repeat("x", 100), analytics.ProductFilter{Search: strings.Repeat("x", 64), Sort: analytics.ByViews, Page: 1, PerPage: 50}},
	} {
		fake.filters = nil
		member.Get("/admin/2/products" + c.query).AssertOK().LoadDeferredGroups("products").AssertOK()
		if len(fake.filters) != 1 || fake.filters[0] != c.want {
			t.Errorf("%q read %+v, want %+v", c.query, fake.filters, c.want)
		}
	}
}

func TestASelectedProductLoadsItsDetailSeparately(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2/products?sku=MUG-1&from=2026-12-01&to=2026-12-07").AssertOK().
		AssertDeferredIn("detail", "detail").
		LoadDeferredGroups("detail").AssertOK().
		AssertProp("detail.sku", "MUG-1").
		AssertProp("detail.period", map[string]any{"from": "2026-12-01", "to": "2026-12-07"}).
		AssertProp("detail.current.views", 2)
	member.Get("/admin/2/products?sku="+strings.Repeat("x", 129)).AssertOK().AssertProp("detail", nil)
}
