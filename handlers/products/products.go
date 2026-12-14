package products

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/analytics"
	"app/handlers/admin"
	"app/services"
)

// A search matches part of a SKU; anything longer can't be one.
const (
	searchLength = 64
	skuLength    = 128
)

type listQuery struct {
	Stock  string `json:"stock"`
	Sort   string `json:"sort"`
	Page   string `json:"page"`
	Search string `json:"search"`
	SKU    string `json:"sku"`
}

// Index renders the product list. The shop's stock, the page of products
// and the selected product's detail each load in their own deferred group,
// so sorting or paging reloads the list alone and a new selection only its
// detail.
func Index(r *web.Request) *web.Response {
	query, err := r.Query[listQuery]()
	if err != nil {
		return web.Fail(err)
	}

	scope := admin.From(r)
	site, period := scope.Site, scope.Period
	filter := query.filter()
	clickhouse := services.From(r).Analytics

	props := inertia.Props{
		"stock": inertia.Defer(func(ctx context.Context) (analytics.Stock, error) {
			return clickhouse.Stock(ctx, site.ID, period)
		}, "stock").Rescue(),
		"products": inertia.Defer(func(ctx context.Context) (analytics.ProductPage, error) {
			return clickhouse.Products(ctx, site.ID, period, filter)
		}, "products").Rescue(),
		"detail": nil,
	}
	if sku := query.selected(); sku != "" {
		props["detail"] = inertia.Defer(func(ctx context.Context) (analytics.ProductDetail, error) {
			return clickhouse.ProductDetail(ctx, site.ID, period, sku)
		}, "detail").Rescue()
	}

	return inertia.Render("Products", props)
}

// A sort names its figure, with a leading minus for the highest first.
func (q listQuery) filter() analytics.ProductFilter {
	sort, descending := strings.CutPrefix(q.Sort, "-")
	page, _ := strconv.Atoi(q.Page)

	return analytics.ProductFilter{
		OutOfStock: q.Stock == "out",
		Search:     truncate(strings.TrimSpace(q.Search), searchLength),
		Sort:       analytics.ProductSort(sort),
		Ascending:  !descending,
		Page:       page,
	}.Normalized()
}

func (q listQuery) selected() string {
	if len(q.SKU) > skuLength {
		return ""
	}

	return q.SKU
}

func truncate(text string, length int) string {
	runes := []rune(text)

	return string(runes[:min(len(runes), length)])
}
