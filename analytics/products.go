package analytics

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/date"
)

// ProductActivity is what shoppers did with one product in a period.
// Unavailable counts the views while the product was sold out. Units are
// what browsers reported as bought, never a verified sale.
type ProductActivity struct {
	SKU         string `ch:"sku" json:"sku"`
	Views       uint64 `ch:"views" json:"views"`
	Carts       uint64 `ch:"carts" json:"carts"`
	Units       int64  `ch:"units" json:"units"`
	Unavailable uint64 `ch:"unavailable" json:"unavailable"`
}

// TopProduct is one of a site's best sellers and what shoppers did with it
// in each earlier period, in the order they were asked for.
type TopProduct struct {
	ProductActivity
	Against []ProductTotals `json:"against"`
}

// TopProducts returns a site's best sellers, at most limit, beside each of
// the periods in against. Products that sold as often rank by their views,
// so a shop without a sale yet still sees what its visitors look at.
func (c *ClickHouse) TopProducts(ctx context.Context, siteID uint32, period Period, against []Period, limit int) ([]TopProduct, error) {
	page, err := c.listProducts(ctx, siteID, period, ProductFilter{Sort: ByUnits, PerPage: limit}, false)
	if err != nil {
		return nil, err
	}

	top, skus := make([]TopProduct, len(page.Products)), make([]string, len(page.Products))
	for i, product := range page.Products {
		top[i], skus[i] = TopProduct{ProductActivity: product, Against: make([]ProductTotals, len(against))}, product.SKU
	}
	if len(top) == 0 {
		return top, nil
	}

	reads := make([]func(context.Context) error, len(against))
	for i, earlier := range against {
		reads[i] = func(ctx context.Context) error {
			var rows []ProductActivity
			err := c.conn.Select(ctx, &rows, `
				SELECT sku, sum(views) AS views, sum(add_to_carts) AS carts, sum(units) AS units, sum(out_of_stock_views) AS unavailable
				FROM product_hourly
				WHERE site_id = ? AND sku IN (?) AND hour >= ? AND hour < ?
				GROUP BY sku`, siteID, skus, earlier.start(), earlier.end())
			for _, row := range rows {
				top[slices.Index(skus, row.SKU)].Against[i] = ProductTotals{row.Views, row.Carts, row.Units, row.Unavailable}
			}
			return err
		}
	}

	return top, parallel(ctx, reads...)
}

// ProductSort names what a product list ranks by.
type ProductSort string

const (
	ByViews       ProductSort = "views"
	ByCarts       ProductSort = "carts"
	ByUnits       ProductSort = "units"
	ByUnavailable ProductSort = "unavailable"
)

// The column each sort ranks by; nothing a request sends reaches the SQL.
var sortColumns = map[ProductSort]string{
	ByViews:       "views",
	ByCarts:       "carts",
	ByUnits:       "units",
	ByUnavailable: "unavailable",
}

const ProductsPerPage = 50

// ProductFilter narrows and orders a product list. OutOfStock keeps the
// products viewed while sold out, and Search the SKUs that contain it,
// whatever their case. Pages count from 1.
type ProductFilter struct {
	OutOfStock bool        `json:"outOfStock"`
	Search     string      `json:"search"`
	Sort       ProductSort `json:"sort"`
	Ascending  bool        `json:"ascending"`
	Page       int         `json:"page"`
	PerPage    int         `json:"perPage"`
}

// Normalized fills in the defaults: views first, or sold-out views where
// only sold-out products are listed, 50 to a page, starting at the first.
func (f ProductFilter) Normalized() ProductFilter {
	if _, ok := sortColumns[f.Sort]; !ok {
		f.Sort, f.Ascending = ByViews, false
		if f.OutOfStock {
			f.Sort = ByUnavailable
		}
	}
	if f.PerPage < 1 {
		f.PerPage = ProductsPerPage
	}
	f.Page = max(f.Page, 1)

	return f
}

// ProductPage is one page of a filtered product list. It names the filter
// it applied, so a list never shows one order under another's arrows.
type ProductPage struct {
	Filter   ProductFilter     `json:"filter"`
	Products []ProductActivity `json:"products"`
	Matches  uint64            `json:"matches"`
}

// Products lists a site's products with any activity in period. Equal
// figures fall back to the SKU, so every page holds the same rows each
// time it is read.
func (c *ClickHouse) Products(ctx context.Context, siteID uint32, period Period, filter ProductFilter) (ProductPage, error) {
	return c.listProducts(ctx, siteID, period, filter, true)
}

func (c *ClickHouse) listProducts(ctx context.Context, siteID uint32, period Period, filter ProductFilter, withCount bool) (ProductPage, error) {
	filter = filter.Normalized()
	page := ProductPage{Filter: filter, Products: []ProductActivity{}}

	direction := " DESC"
	if filter.Ascending {
		direction = " ASC"
	}
	tie := ""
	if !withCount {
		tie = ", views DESC"
	}
	having := "views > 0 OR carts > 0 OR units != 0"
	if filter.OutOfStock {
		having = "unavailable > 0"
	}
	searchSQL := ""
	args := []any{siteID, period.start(), period.end()}
	if filter.Search != "" {
		searchSQL = " AND positionCaseInsensitive(sku, ?) > 0"
		args = append(args, filter.Search)
	}
	grouped := `
		SELECT sku, sum(views) AS views, sum(add_to_carts) AS carts, sum(units) AS units, sum(out_of_stock_views) AS unavailable
		FROM product_hourly
		WHERE site_id = ? AND hour >= ? AND hour < ?` + searchSQL + `
		GROUP BY sku
		HAVING ` + having
	orderLimit := `
		ORDER BY ` + sortColumns[filter.Sort] + direction + tie + `, sku
		LIMIT ? OFFSET ?`
	pageArgs := append(args, filter.PerPage, (filter.Page-1)*filter.PerPage)

	if !withCount {
		err := c.conn.Select(ctx, &page.Products, grouped+orderLimit, pageArgs...)
		return page, err
	}

	var rows []struct {
		ProductActivity
		Matches uint64 `ch:"matches"`
	}
	err := c.conn.Select(ctx, &rows, `
		SELECT sku, views, carts, units, unavailable, count() OVER () AS matches
		FROM (`+grouped+`)`+orderLimit, pageArgs...)
	if err != nil {
		return page, err
	}
	if len(rows) > 0 {
		page.Matches = rows[0].Matches
		page.Products = make([]ProductActivity, len(rows))
		for i, row := range rows {
			page.Products[i] = row.ProductActivity
		}
		return page, nil
	}
	// An out-of-range page returns no rows, so only then ask for the count separately.
	if filter.Page > 1 {
		err = c.conn.QueryRow(ctx, `SELECT count() FROM (`+grouped+`)`, args...).Scan(&page.Matches)
	}

	return page, err
}

// StockViews counts product views and those that found the product sold
// out.
type StockViews struct {
	Views       uint64 `json:"views"`
	Unavailable uint64 `json:"unavailable"`
}

// Stock is a site's product views in period and in the period before.
type Stock struct {
	Period   Period     `json:"period"`
	Current  StockViews `json:"current"`
	Previous StockViews `json:"previous"`
}

func (c *ClickHouse) Stock(ctx context.Context, siteID uint32, period Period) (Stock, error) {
	previous := period.Previous()
	stock := Stock{Period: period}
	err := c.conn.QueryRow(ctx, `
		SELECT
			sumIf(product_views, hour >= ? AND hour < ?), sumIf(out_of_stock_views, hour >= ? AND hour < ?),
			sumIf(product_views, hour >= ? AND hour < ?), sumIf(out_of_stock_views, hour >= ? AND hour < ?)
		FROM site_hourly
		WHERE site_id = ? AND (hour >= ? AND hour < ? OR hour >= ? AND hour < ?)`,
		period.start(), period.end(), period.start(), period.end(),
		previous.start(), previous.end(), previous.start(), previous.end(),
		siteID, previous.start(), previous.end(), period.start(), period.end(),
	).Scan(&stock.Current.Views, &stock.Current.Unavailable, &stock.Previous.Views, &stock.Previous.Unavailable)

	return stock, err
}

// ProductTotals is what shoppers did with a product on a day or in a period.
type ProductTotals struct {
	Views       uint64 `json:"views"`
	Carts       uint64 `json:"carts"`
	Units       int64  `json:"units"`
	Unavailable uint64 `json:"unavailable"`
}

func (t ProductTotals) plus(o ProductTotals) ProductTotals {
	return ProductTotals{t.Views + o.Views, t.Carts + o.Carts, t.Units + o.Units, t.Unavailable + o.Unavailable}
}

// ProductDay pairs a day with the day at the same position of the period
// before.
type ProductDay struct {
	Date     date.Date     `json:"date"`
	Current  ProductTotals `json:"current"`
	Previous ProductTotals `json:"previous"`
}

// ProductDetail is one product's period day by day, beside the shop's
// stock, so its sold-out views read both as a share of its own views and
// as its part of the shop's problem.
type ProductDetail struct {
	SKU      string        `json:"sku"`
	Period   Period        `json:"period"`
	Current  ProductTotals `json:"current"`
	Previous ProductTotals `json:"previous"`
	Days     []ProductDay  `json:"days"`
	Shop     Stock         `json:"shop"`
}

// ProductDetail reads one product's days in the site's time zone.
func (c *ClickHouse) ProductDetail(ctx context.Context, siteID uint32, period Period, sku string) (ProductDetail, error) {
	previous := period.Previous()
	var (
		rows []struct {
			Day         time.Time `ch:"day"`
			Views       uint64    `ch:"views"`
			Carts       uint64    `ch:"carts"`
			Units       int64     `ch:"units"`
			Unavailable uint64    `ch:"unavailable"`
		}
		shop Stock
	)
	err := parallel(ctx,
		func(ctx context.Context) error {
			return c.conn.Select(ctx, &rows, `
				SELECT
					toDate(hour, ?) AS day, sum(views) AS views, sum(add_to_carts) AS carts, sum(units) AS units,
					sum(out_of_stock_views) AS unavailable
				FROM product_hourly
				WHERE site_id = ? AND sku = ? AND (hour >= ? AND hour < ? OR hour >= ? AND hour < ?)
				GROUP BY day`, period.timezone(), siteID, sku, previous.start(), previous.end(), period.start(), period.end())
		},
		func(ctx context.Context) error {
			var err error
			shop, err = c.Stock(ctx, siteID, period)
			return err
		},
	)
	if err != nil {
		return ProductDetail{}, err
	}

	daily := make(map[date.Date]ProductTotals, len(rows))
	for _, row := range rows {
		daily[date.Of(row.Day)] = ProductTotals{row.Views, row.Carts, row.Units, row.Unavailable}
	}

	detail := ProductDetail{SKU: sku, Period: period, Days: make([]ProductDay, period.Days()), Shop: shop}
	for i := range detail.Days {
		day := ProductDay{Date: period.From.AddDays(i), Current: daily[period.From.AddDays(i)], Previous: daily[previous.From.AddDays(i)]}
		detail.Days[i] = day
		detail.Current = detail.Current.plus(day.Current)
		detail.Previous = detail.Previous.plus(day.Previous)
	}

	return detail, nil
}
