package analytics_test

import (
	"testing"
	"time"

	"app/analytics"
)

const soldOut = 2

func TestProductsAreFilteredSortedAndPagedForOneSiteOnly(t *testing.T) {
	clickhouse, conn := open(t)
	track(t, conn,
		event{site: 7, day: monday, name: "product_view", session: 1, sku: "MUG-RED", stock: soldOut},
		event{site: 7, day: monday, name: "product_view", session: 2, sku: "MUG-RED"},
		event{site: 7, day: monday, name: "product_view", session: 3, sku: "MUG-RED"},
		event{site: 7, day: monday, name: "product_view", session: 1, sku: "mug-blue", stock: soldOut},
		event{site: 7, day: monday, name: "product_view", session: 2, sku: "mug-blue", stock: soldOut},
		event{site: 7, day: tuesday, name: "add_to_cart", session: 2, sku: "mug-blue"},
		event{site: 7, day: tuesday, name: "product_view", session: 4, sku: "CUP"},
		event{site: 7, day: tuesday, name: "product_view", session: 5, sku: "BOWL"},
		event{site: 7, day: tuesday, name: "purchase", session: 5, sku: "BOWL", quantity: 3},
		event{site: 8, day: monday, name: "product_view", session: 6, sku: "MUG-GREEN", stock: soldOut},
	)
	list := func(filter analytics.ProductFilter) analytics.ProductPage {
		t.Helper()
		page, err := clickhouse.Products(t.Context(), 7, week, filter)
		must(t, err)

		return page
	}
	skus := func(page analytics.ProductPage) []string {
		skus := []string{}
		for _, product := range page.Products {
			skus = append(skus, product.SKU)
		}

		return skus
	}

	all := list(analytics.ProductFilter{})
	equal(t, "by views, ties by SKU", skus(all), []string{"MUG-RED", "mug-blue", "BOWL", "CUP"})
	equal(t, "matches", all.Matches, 4)
	equal(t, "applied filter", all.Filter, analytics.ProductFilter{Sort: analytics.ByViews, Page: 1, PerPage: 50})
	equal(t, "a product", all.Products[2], analytics.ProductActivity{SKU: "BOWL", Views: 1, Units: 3})

	soldOutFirst := list(analytics.ProductFilter{OutOfStock: true})
	equal(t, "sold out", skus(soldOutFirst), []string{"mug-blue", "MUG-RED"})
	equal(t, "sold-out sort", soldOutFirst.Filter.Sort, analytics.ByUnavailable)

	equal(t, "fewest carts first", skus(list(analytics.ProductFilter{Sort: analytics.ByCarts, Ascending: true})),
		[]string{"BOWL", "CUP", "MUG-RED", "mug-blue"})
	equal(t, "search ignores case", skus(list(analytics.ProductFilter{Search: "MUG"})), []string{"MUG-RED", "mug-blue"})

	second := list(analytics.ProductFilter{Page: 2, PerPage: 3})
	equal(t, "second page", skus(second), []string{"CUP"})
	equal(t, "matches on every page", second.Matches, 4)
	equal(t, "past the last page", skus(list(analytics.ProductFilter{Page: 9})), []string{})
}

func TestStockComparesSoldOutViewsWithThePeriodBefore(t *testing.T) {
	clickhouse, conn := open(t)
	sunday := monday.AddDays(-1)
	track(t, conn,
		event{site: 7, day: sunday, name: "product_view", session: 1, sku: "MUG", stock: soldOut},
		event{site: 7, day: tuesday, name: "product_view", session: 2, sku: "MUG", stock: soldOut},
		event{site: 7, day: tuesday, name: "product_view", session: 3, sku: "CUP"},
		event{site: 8, day: tuesday, name: "product_view", session: 4, sku: "MUG", stock: soldOut},
	)

	stock, err := clickhouse.Stock(t.Context(), 7, analytics.Period{From: tuesday, To: tuesday})
	must(t, err)

	equal(t, "current", stock.Current, analytics.StockViews{Views: 2, Unavailable: 1})
	equal(t, "previous", stock.Previous, analytics.StockViews{})
	if stock.Period.From != tuesday {
		t.Errorf("stock read for %s, want %s", stock.Period.From, tuesday)
	}
}

func TestProductDetailCountsTheSitesDays(t *testing.T) {
	clickhouse, conn := open(t)
	berlin := zone(t, "Europe/Berlin")
	// 23:30 UTC on Monday is half past midnight on Tuesday in Berlin.
	late := monday.In(time.UTC).Add(23*time.Hour + 30*time.Minute)
	track(t, conn,
		event{site: 7, at: late, name: "product_view", session: 1, sku: "MUG", stock: soldOut},
		event{site: 7, at: late, name: "add_to_cart", session: 1, sku: "MUG"},
		event{site: 7, day: monday, name: "product_view", session: 2, sku: "MUG"},
		event{site: 7, day: tuesday, name: "product_view", session: 3, sku: "CUP", stock: soldOut},
		event{site: 8, at: late, name: "product_view", session: 4, sku: "MUG", stock: soldOut},
	)

	inBerlin := week.AsOf(tuesday.In(berlin).AddDate(0, 0, 7))
	detail, err := clickhouse.ProductDetail(t.Context(), 7, inBerlin, "MUG")
	must(t, err)

	equal(t, "monday", detail.Days[0].Current, analytics.ProductTotals{Views: 1})
	equal(t, "tuesday", detail.Days[1].Current, analytics.ProductTotals{Views: 1, Carts: 1, Unavailable: 1})
	equal(t, "period", detail.Current, analytics.ProductTotals{Views: 2, Carts: 1, Unavailable: 1})
	equal(t, "shop", detail.Shop.Current, analytics.StockViews{Views: 3, Unavailable: 2})
	equal(t, "sku", detail.SKU, "MUG")
}
