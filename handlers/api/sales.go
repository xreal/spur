package api

import (
	"context"

	"app/analytics"
	"app/handlers/admin"
	"app/services"
)

// SalesReport is how a site's checkout went: the funnel from cart to
// purchase with what got in the way, and what carts chose to pay with,
// ship with and redeem.
type SalesReport struct {
	Checkout analytics.Checkout `json:"checkout"`
	Payments analytics.Choices  `json:"payments"`
	Shipping analytics.Choices  `json:"shipping"`
	Coupons  analytics.Choices  `json:"coupons"`
}

var Sales = Report{
	Name: "sales",
	Tool: "get_sales",
	Description: "How the checkout went: carts that began, reached address, shipping and payment and purchased, " +
		"failed, canceled and refused payments, and the payment methods, shipping methods and coupons carts chose, " +
		"each with orders and revenue. The period before is included for comparison.",
	Params: []Param{limitParam},
	Read: func(ctx context.Context, scope admin.Scope, in Input) (any, error) {
		rows, err := in.Rows()
		if err != nil {
			return nil, err
		}

		clickhouse := services.From(ctx).Analytics
		site, period, filter := scope.Site, scope.Period, analytics.CheckoutFilter{}
		var report SalesReport
		if report.Checkout, err = clickhouse.Checkout(ctx, site.ID, period, filter); err != nil {
			return nil, err
		}
		if report.Payments, err = clickhouse.Choices(ctx, site.ID, site.Currency, period, analytics.ByPayment, filter, rows); err != nil {
			return nil, err
		}
		if report.Shipping, err = clickhouse.Choices(ctx, site.ID, site.Currency, period, analytics.ByShipping, filter, rows); err != nil {
			return nil, err
		}
		if report.Coupons, err = clickhouse.Choices(ctx, site.ID, site.Currency, period, analytics.ByCoupon, filter, rows); err != nil {
			return nil, err
		}

		return report, nil
	},
}
