package feature_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/webtest"

	"app/analytics"
	"app/services"
	"app/tests"
)

func (f *fakeAnalytics) Checkout(_ context.Context, siteID uint32, period analytics.Period, filter analytics.CheckoutFilter) (analytics.Checkout, error) {
	f.sites = append(f.sites, siteID)
	current := analytics.Checkouts{Began: uint64(siteID) * 10, Purchased: uint64(siteID)}
	return analytics.Checkout{Period: period, Filter: filter, Current: current}, nil
}

func (f *fakeAnalytics) Friction(_ context.Context, siteID uint32, period analytics.Period, _ int) (analytics.Friction, error) {
	f.sites = append(f.sites, siteID)
	refusals := []analytics.Reason{{Key: fmt.Sprint("code-", siteID), Events: 1}}
	return analytics.Friction{Period: period, Failures: []analytics.Reason{}, Refusals: refusals, Rejections: []analytics.Reason{}}, nil
}

func (f *fakeAnalytics) Choices(_ context.Context, siteID uint32, currency string, period analytics.Period, by analytics.Choice, filter analytics.CheckoutFilter, _ int) (analytics.Choices, error) {
	f.sites = append(f.sites, siteID)
	rows := []analytics.ChoiceRow{{Key: fmt.Sprint(by, "-", siteID), Current: analytics.Chosen{Carts: uint64(siteID)}}}
	return analytics.Choices{Period: period, Filter: filter, By: by, Currency: currency, Rows: rows}, nil
}

func (f *fakeAnalytics) OrderHours(_ context.Context, siteID uint32, _ string, period analytics.Period) (analytics.OrderHours, error) {
	f.sites = append(f.sites, siteID)
	orders := make([][]int64, 7)
	for day := range orders {
		orders[day] = make([]int64, 24)
	}
	orders[0][9] = int64(siteID)
	return analytics.OrderHours{Period: period, Orders: orders}, nil
}

func (f *fakeAnalytics) Surfaces(_ context.Context, siteID uint32, currency string, period analytics.Period) (analytics.Surfaces, error) {
	f.sites = append(f.sites, siteID)
	surfaces := []analytics.Surface{{Key: "storefront", Visits: uint64(siteID)}, {Key: "agent"}}
	return analytics.Surfaces{Period: period, Currency: currency, Surfaces: surfaces}, nil
}

// checkoutReads remembers the filter of every checkout read and the
// choices it was asked for.
type checkoutReads struct {
	*fakeAnalytics
	filters []analytics.CheckoutFilter
	choices []analytics.Choice
}

func (f *checkoutReads) Checkout(ctx context.Context, siteID uint32, period analytics.Period, filter analytics.CheckoutFilter) (analytics.Checkout, error) {
	f.filters = append(f.filters, filter)
	return f.fakeAnalytics.Checkout(ctx, siteID, period, filter)
}

func (f *checkoutReads) Choices(ctx context.Context, siteID uint32, currency string, period analytics.Period, by analytics.Choice, filter analytics.CheckoutFilter, limit int) (analytics.Choices, error) {
	f.filters, f.choices = append(f.filters, filter), append(f.choices, by)
	return f.fakeAnalytics.Choices(ctx, siteID, currency, period, by, filter, limit)
}

func TestSalesShowsOnlyTheMembersSite(t *testing.T) {
	client := tests.New(t)
	client.Get("/admin/2/sales").AssertRedirect("/login")

	fake := &checkoutReads{fakeAnalytics: &fakeAnalytics{}}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/1/sales").AssertNotFound()
	member.Get("/admin/2/sales").AssertOK().AssertInertia("Sales").
		AssertProp("site", map[string]any{"id": 2, "name": "Mine", "currency": "CHF"}).
		AssertProp("filter", map[string]any{"payment": "", "shipping": "", "coupon": "", "express": ""}).
		AssertDeferredIn("pulse", "pulse").
		AssertDeferredIn("checkout", "checkout", "friction").
		AssertDeferredIn("payments", "payments").
		AssertDeferredIn("shipping", "shipping").
		AssertDeferredIn("coupons", "coupons").
		AssertDeferredIn("hours", "hours").
		AssertDeferredIn("surfaces", "surfaces").
		LoadDeferredProps().
		AssertProp("pulse.currency", "CHF").
		AssertProp("checkout.current.began", 20).
		AssertProp("friction.refusals.0.key", "code-2").
		AssertProp("payments.rows.0.key", "payments-2").
		AssertProp("shipping.rows.0.key", "shipping-2").
		AssertProp("coupons.rows.0.key", "coupons-2").
		AssertProp("coupons.currency", "CHF").
		AssertProp("hours.orders.0.9", 2).
		AssertProp("surfaces.surfaces.0.visits", 2)
	for _, site := range fake.sites {
		if site != 2 {
			t.Fatalf("read site %d for a member of site 2", site)
		}
	}
	want := []analytics.Choice{analytics.ByCoupon, analytics.ByPayment, analytics.ByShipping}
	if got := slices.Sorted(slices.Values(fake.choices)); !slices.Equal(got, want) {
		t.Errorf("read choices %v, want %v", got, want)
	}
}

func TestSalesReadsItsFilterFromTheLink(t *testing.T) {
	client := tests.New(t)
	fake := &checkoutReads{fakeAnalytics: &fakeAnalytics{}}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	for query, want := range map[string]analytics.CheckoutFilter{
		"":                                     {},
		"?payment_method=paypal":               {Payment: "paypal"},
		"?shipping_method=dhl&express=express": {Shipping: "dhl", Express: analytics.ExpressCheckout},
		"?coupon_code=%20WINTER%20&express=standard": {Coupon: "WINTER", Express: analytics.StandardCheckout},
		"?express=teleport":                          {},
		"?payment_method=" + strings.Repeat("x", 80): {Payment: strings.Repeat("x", 64)},
	} {
		fake.filters = nil
		member.Get("/admin/2/sales"+query).AssertOK().
			LoadDeferredGroups("checkout", "payments").AssertOK().
			AssertProp("checkout.filter.payment", want.Payment).
			AssertProp("payments.filter.express", string(want.Express))
		if len(fake.filters) != 2 || fake.filters[0] != want || fake.filters[1] != want {
			t.Errorf("%q read %+v, want %+v", query, fake.filters, want)
		}
	}
}

func TestAnUnavailableClickHouseLeavesSalesStanding(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2/sales").AssertOK().LoadDeferredProps().AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Missing("pulse").Missing("checkout").Missing("payments").Missing("hours").Missing("surfaces").Etc()
		})
}

func TestTheMorningPulseWatchesTheWholeCheckout(t *testing.T) {
	client := tests.New(t)
	fake := &checkoutReads{fakeAnalytics: &fakeAnalytics{}}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2?payment_method=paypal").AssertOK().
		AssertDeferredIn("checkout", "checkout").
		LoadDeferredGroups("checkout").AssertOK().
		AssertProp("checkout.current.began", 20)
	if len(fake.filters) != 1 || fake.filters[0] != (analytics.CheckoutFilter{}) {
		t.Errorf("the overview read the checkout with %+v, want no filter", fake.filters)
	}
}
