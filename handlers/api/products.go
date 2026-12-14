package api

import (
	"context"

	"app/analytics"
	"app/handlers/admin"
	"app/services"
)

var productSorts = []string{string(analytics.ByViews), string(analytics.ByCarts), string(analytics.ByUnits), string(analytics.ByUnavailable)}

var Products = Report{
	Name: "products",
	Tool: "get_products",
	Description: "The site's products by SKU, 50 to a page, with views, carts, units sold and views while sold out. " +
		"Matches says how many products the list holds in all.",
	Params: []Param{
		{Name: "sort", Type: "string", Enum: productSorts, Description: "The figure to list by, highest first; views when left out."},
		{Name: "search", Type: "string", Description: "List only products whose SKU contains this."},
		{Name: "out_of_stock", Type: "boolean", Description: "List only products that were viewed while sold out."},
		{Name: "page", Type: "integer", Description: "The page of the list, from 1."},
	},
	Read: func(ctx context.Context, scope admin.Scope, in Input) (any, error) {
		sort, err := in.Choice("sort", productSorts...)
		if err != nil {
			return nil, err
		}
		search, err := in.Text("search", 64)
		if err != nil {
			return nil, err
		}
		outOfStock, err := in.Flag("out_of_stock")
		if err != nil {
			return nil, err
		}
		page, err := in.Integer("page", 1, 1, 10_000)
		if err != nil {
			return nil, err
		}

		filter := analytics.ProductFilter{OutOfStock: outOfStock, Search: search, Sort: analytics.ProductSort(sort), Page: page}.Normalized()

		return services.From(ctx).Analytics.Products(ctx, scope.Site.ID, scope.Period, filter)
	},
}
