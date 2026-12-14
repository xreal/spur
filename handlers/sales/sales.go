// Package sales renders how a site's net revenue comes together and where
// its checkout loses buyers: the sales statement, the store and checkout
// funnels, what got in the way, and what carts chose.
package sales

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/analytics"
	"app/handlers/admin"
	"app/services"
)

// Rows is how many payment methods, shipping methods or coupon codes a
// tab lists, most carts first; Reasons how many of each kind of friction.
const (
	Rows    = 50
	Reasons = 5
)

type checkoutQuery struct {
	Payment  string `json:"payment_method"`
	Shipping string `json:"shipping_method"`
	Coupon   string `json:"coupon_code"`
	Express  string `json:"express"`
}

// Index renders Sales & checkout. Each panel loads in its own deferred
// group, so a slow ledger join never holds up the statement. The filter
// narrows what carts chose, so it reloads only the checkout and its tabs;
// the statement, the store funnel and the order hours read the whole shop.
func Index(r *web.Request) *web.Response {
	query, err := r.Query[checkoutQuery]()
	if err != nil {
		return web.Fail(err)
	}

	scope := admin.From(r)
	site, period := scope.Site, scope.Period
	filter := analytics.CheckoutFilter{
		Payment: query.Payment, Shipping: query.Shipping, Coupon: query.Coupon, Express: analytics.Express(query.Express),
	}.Normalized()
	clickhouse := services.From(r).Analytics

	choices := func(by analytics.Choice) *inertia.Prop {
		return inertia.Defer(func(ctx context.Context) (analytics.Choices, error) {
			return clickhouse.Choices(ctx, site.ID, site.Currency, period, by, filter, Rows)
		}, string(by)).Rescue()
	}

	return inertia.Render("Sales", inertia.Props{
		"filter": filter,
		"pulse": inertia.Defer(func(ctx context.Context) (analytics.Pulse, error) {
			return clickhouse.Pulse(ctx, site.ID, site.Currency, period)
		}, "pulse").Rescue(),
		"checkout": inertia.Defer(func(ctx context.Context) (analytics.Checkout, error) {
			return clickhouse.Checkout(ctx, site.ID, period, filter)
		}, "checkout").Rescue(),
		"friction": inertia.Defer(func(ctx context.Context) (analytics.Friction, error) {
			return clickhouse.Friction(ctx, site.ID, period, Reasons)
		}, "checkout").Rescue(),
		"payments": choices(analytics.ByPayment),
		"shipping": choices(analytics.ByShipping),
		"coupons":  choices(analytics.ByCoupon),
		"hours": inertia.Defer(func(ctx context.Context) (analytics.OrderHours, error) {
			return clickhouse.OrderHours(ctx, site.ID, site.Currency, period)
		}, "hours").Rescue(),
		"surfaces": inertia.Defer(func(ctx context.Context) (analytics.Surfaces, error) {
			return clickhouse.Surfaces(ctx, site.ID, site.Currency, period)
		}, "surfaces").Rescue(),
	})
}
