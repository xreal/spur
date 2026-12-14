package analytics

import (
	"context"
	"math"
)

// valueBands is about how many bands of equal width an order value
// histogram splits the usual orders into; the rare large ones share an open
// band above them.
const valueBands = 10

// ValueBand counts the orders worth at least From and less than To minor
// units. The last band has no upper end when To is zero.
type ValueBand struct {
	From   int64  `json:"from"`
	To     int64  `json:"to"`
	Orders uint64 `json:"orders"`
}

// OrderValues is how a period's orders spread by value, in one currency. An
// order's value is measured like the pulse's average order: its net sales,
// goods after discounts without tax and shipping, once every order of the
// period splits its money, else the total its buyer paid. Bands share a
// round width that fits the orders below the 95th percentile, so a
// free-shipping threshold or a popular bundle shows as a peak.
type OrderValues struct {
	Period   Period      `json:"period"`
	Currency string      `json:"currency"`
	NetSales bool        `json:"netSales"`
	Orders   uint64      `json:"orders"`
	Median   int64       `json:"median"`
	Average  int64       `json:"average"`
	Bands    []ValueBand `json:"bands"`
}

// OrderValues reads the orders a site's buyers placed in period.
func (c *ClickHouse) OrderValues(ctx context.Context, siteID uint32, currency string, period Period) (OrderValues, error) {
	report := OrderValues{Period: period, Currency: currency, Bands: []ValueBand{}}
	where := `WHERE site_id = ? AND currency = ? AND kind = 'order' AND occurred_at >= ? AND occurred_at < ?`
	args := []any{siteID, currency, period.start(), period.end()}

	var spread struct {
		Orders   uint64  `ch:"orders"`
		NetSales bool    `ch:"net_sales"`
		Median   int64   `ch:"median"`
		Average  float64 `ch:"average"`
		Usual    int64   `ch:"usual"`
		Largest  int64   `ch:"largest"`
	}
	err := c.conn.QueryRow(ctx, `
		WITH (SELECT countIf(NOT itemized) = 0 FROM order_ledger `+where+`) AS itemized_all,
		     if(itemized_all, net_cents, gross_cents) AS value
		SELECT count() AS orders, toBool(itemized_all) AS net_sales,
			toInt64(quantileExactLow(0.5)(value)) AS median, avg(value) AS average,
			toInt64(quantileExactHigh(0.95)(value)) AS usual, toInt64(max(value)) AS largest
		FROM order_ledger
		`+where, append(args, args...)...).ScanStruct(&spread)
	if err != nil || spread.Orders == 0 {
		report.NetSales = true
		return report, err
	}
	report.Orders, report.NetSales, report.Median = spread.Orders, spread.NetSales, spread.Median
	report.Average = int64(math.Round(spread.Average))

	width := roundWidth(spread.Usual)
	bands := int64(spread.Usual/width) + 1
	open := spread.Largest >= bands*width

	column := "gross_cents"
	if report.NetSales {
		column = "net_cents"
	}
	var rows []struct {
		Band   int64  `ch:"band"`
		Orders uint64 `ch:"orders"`
	}
	err = c.conn.Select(ctx, &rows, `
		SELECT least(intDiv(greatest(`+column+`, 0), ?), ?) AS band, count() AS orders
		FROM order_ledger
		`+where+`
		GROUP BY band`, append([]any{width, bands}, args...)...)
	if err != nil {
		return report, err
	}

	for i := range bands {
		report.Bands = append(report.Bands, ValueBand{From: i * width, To: (i + 1) * width})
	}
	if open {
		report.Bands = append(report.Bands, ValueBand{From: bands * width})
	}
	for _, row := range rows {
		report.Bands[row.Band].Orders += row.Orders
	}

	return report, nil
}

// roundWidth is the smallest width of 1, 2, 2.5 or 5 times a power of ten
// that splits the values up to usual into at most valueBands bands.
func roundWidth(usual int64) int64 {
	for scale := int64(1); ; scale *= 10 {
		for _, step := range []int64{10, 20, 25, 50} {
			width := step * scale / 10
			if width > 0 && usual/width < valueBands {
				return width
			}
		}
	}
}
