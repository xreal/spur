package analytics

import "context"

// OrderHours counts a period's orders by the weekday and hour of the
// site's clock they were placed in: seven rows from Monday, 24 hours each.
// The rollup counts per UTC hour, so in a zone offset by half an hour each
// hour counts to the one it starts in, as days do (see Period).
type OrderHours struct {
	Period Period    `json:"period"`
	Orders [][]int64 `json:"orders"`
}

// OrderHours reads when a site's orders in the given currency come in.
func (c *ClickHouse) OrderHours(ctx context.Context, siteID uint32, currency string, period Period) (OrderHours, error) {
	report := OrderHours{Period: period, Orders: make([][]int64, 7)}
	for day := range report.Orders {
		report.Orders[day] = make([]int64, 24)
	}

	var rows []struct {
		Weekday uint8 `ch:"weekday"`
		Hour    uint8 `ch:"clock"`
		Orders  int64 `ch:"orders"`
	}
	err := c.conn.Select(ctx, &rows, `
		SELECT toDayOfWeek(hour, 0, ?) AS weekday, toHour(hour, ?) AS clock, sum(orders) AS orders
		FROM revenue_hourly
		WHERE site_id = ? AND currency = ? AND hour >= ? AND hour < ?
		GROUP BY weekday, clock`, period.timezone(), period.timezone(), siteID, currency, period.start(), period.end())
	if err != nil {
		return report, err
	}

	for _, row := range rows {
		report.Orders[row.Weekday-1][row.Hour] = row.Orders
	}

	return report, nil
}

// Surface is who shopped: people in the storefront or AI agents buying for
// them. Visits and the visits that bought come from the browser, orders and
// their money from the order ledger, measured like Choices.
type Surface struct {
	Key       string `ch:"key" json:"key"`
	Visits    uint64 `ch:"visits" json:"visits"`
	Purchased uint64 `ch:"purchased" json:"purchased"`
	Orders    int64  `ch:"orders" json:"orders"`
	Revenue   int64  `ch:"revenue" json:"revenue"`
}

// Surfaces holds the storefront first and agents second, both always there.
type Surfaces struct {
	Period   Period    `json:"period"`
	Currency string    `json:"currency"`
	NetSales bool      `json:"netSales"`
	Surfaces []Surface `json:"surfaces"`
}

// Surfaces splits a period's visits and orders between the storefront and
// AI agents.
func (c *ClickHouse) Surfaces(ctx context.Context, siteID uint32, currency string, period Period) (Surfaces, error) {
	report := Surfaces{Period: period, Currency: currency, Surfaces: []Surface{{Key: "storefront"}, {Key: "agent"}}}

	var rows []struct {
		Surface
		Net        int64  `ch:"net"`
		Unitemized uint64 `ch:"unitemized"`
	}
	err := c.conn.Select(ctx, &rows, `
		SELECT key, visits, purchased, orders, revenue, net, unitemized
		FROM (
			SELECT toString(surface) AS key, sum(visits) AS visits, sum(purchase_visits) AS purchased
			FROM visit_hourly
			WHERE site_id = ? AND hour >= ? AND hour < ?
			GROUP BY key
		) AS visited
		FULL OUTER JOIN (
			SELECT toString(surface) AS key, toInt64(countIf(kind = 'order')) AS orders,
				sum(gross_cents) + sum(refund_cents) AS revenue, sum(net_cents) AS net, countIf(NOT itemized) AS unitemized
			FROM order_ledger
			WHERE site_id = ? AND currency = ? AND occurred_at >= ? AND occurred_at < ?
			GROUP BY key
		) AS bought USING (key)`,
		siteID, period.start(), period.end(), siteID, currency, period.start(), period.end())
	if err != nil {
		return report, err
	}

	report.NetSales = true
	for _, row := range rows {
		report.NetSales = report.NetSales && row.Unitemized == 0
	}
	for _, row := range rows {
		surface := row.Surface
		if report.NetSales {
			surface.Revenue = row.Net
		}
		if surface.Key == "agent" {
			report.Surfaces[1] = surface
		} else {
			report.Surfaces[0] = surface
		}
	}

	return report, nil
}
