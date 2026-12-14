package catalog

import (
	"fmt"
	"slices"
	"time"

	"app/datasets"
)

// sales reads the order ledger's money and orders in the site's currency.
// Totals, days and stores come from revenue_hourly; channels and campaigns
// need each order's cart and the touch that brought it, so they join the
// ledger to cart_state by order key, as the acquisition screen does. A
// refund months later still finds its order's cart. Orders no tracked
// visit carried count under the empty key.
//
// Money is net sales once every ledger entry of the period splits its
// money, as on the pulse; until then it is what buyers paid less what went
// back.
type sales struct {
	oneRead
	// hourly reads revenue_hourly, ledger order_ledger joined to carts.
	hourly, ledger string
}

const netSales = "if(%s = 0, sum(%s), sum(%s) + sum(%s))"

var (
	netSalesHourly = fmt.Sprintf(netSales, "any(unitemized_in_period)", "net_cents", "gross_cents", "refund_cents")
	netSalesLedger = fmt.Sprintf(netSales, "any(unitemized_in_period)", "l.net_cents", "l.gross_cents", "l.refund_cents")
)

func (m sales) sql(p Plan, s scope) []Statement {
	if p.query.By == Channel || p.query.By == Campaign {
		return m.joined(p, s)
	}

	key, keyArgs := s.key(p.query.By)
	where, whereArgs := s.hours()
	orderBy, orderArgs := order(p)

	return []Statement{{SQL: fmt.Sprintf(`
		SELECT %s AS key, toFloat64(%s) AS value
		FROM revenue_hourly
		CROSS JOIN (
			SELECT sum(unitemized) AS unitemized_in_period FROM revenue_hourly WHERE %[3]s AND currency = ?
		) AS period
		WHERE %[3]s AND currency = ?
		GROUP BY key
		%[4]s`, key, m.hourly, where, orderBy),
		Args: slices.Concat(keyArgs, whereArgs, []any{s.currency}, whereArgs, []any{s.currency}, orderArgs)}}
}

var ledgerKeys = map[Dimension]string{
	Channel:  "if(c.cart_key != '', toString(c.touch.acquisition), '')",
	Campaign: "if(c.cart_key != '', lower(c.touch.utm_campaign), '')",
}

func (m sales) joined(p Plan, s scope) []Statement {
	w := s.window
	orderBy, orderArgs := order(p)
	having := ""
	if p.query.By == Campaign {
		having = "HAVING key != ''"
	}

	return []Statement{{SQL: fmt.Sprintf(`
		SELECT %s AS key, toFloat64(%s) AS value
		FROM order_ledger AS l
		CROSS JOIN (
			SELECT countIf(NOT itemized) AS unitemized_in_period FROM order_ledger
			WHERE site_id = ? AND currency = ? AND occurred_at >= ? AND occurred_at < ?
		) AS period
		LEFT JOIN (
			SELECT cart_key, argMaxMerge(touch) AS touch
			FROM cart_state
			WHERE site_id = ? AND cart_key IN (
				SELECT order_key FROM order_ledger
				WHERE site_id = ? AND currency = ? AND occurred_at >= ? AND occurred_at < ?
			)
			GROUP BY cart_key
		) AS c ON c.cart_key = l.order_key
		WHERE l.site_id = ? AND l.currency = ? AND l.occurred_at >= ? AND l.occurred_at < ?
		GROUP BY key
		%s
		%s`, ledgerKeys[p.query.By], m.ledger, having, orderBy),
		Args: slices.Concat(
			[]any{s.siteID, s.currency, w.Start, w.End},
			[]any{s.siteID, s.siteID, s.currency, w.Start, w.End},
			[]any{s.siteID, s.currency, w.Start, w.End},
			orderArgs,
		)}}
}

// dataset reads one of the merchant's own datasets per day of the site.
// Ad spend splits by channel and campaign; spend without a campaign is
// left out of the campaigns, as orders without one are.
type dataset struct {
	oneRead
	kind datasets.Kind
}

var datasetKeys = map[Dimension]string{
	Total:    "''",
	Day:      "toString(day)",
	Channel:  "channel",
	Campaign: "key",
}

func (d dataset) sql(p Plan, s scope) []Statement {
	where, whereArgs := s.days()
	orderBy, orderArgs := order(p)
	having := "HAVING sum(entries) > 0"
	if p.query.By == Campaign {
		having += " AND key != ''"
	}

	return []Statement{{SQL: fmt.Sprintf(`
		SELECT %s AS key, toFloat64(sum(value)) AS value
		FROM dataset_values
		WHERE %s AND dataset = ?
		GROUP BY key
		%s
		%s`, datasetKeys[p.query.By], where, having, orderBy),
		Args: slices.Concat(whereArgs, []any{d.kind}, orderArgs)}}
}

// days scopes a read of a dataset to the site and the site's days of the
// window. A window that ends now, today's, still holds today's day.
func (s scope) days() (string, []any) {
	return "site_id = ? AND day >= toDate(?, ?) AND day <= toDate(?, ?)",
		[]any{s.siteID, s.window.Start, s.window.Zone, s.window.lastMoment(), s.window.Zone}
}

func (w Window) lastMoment() time.Time {
	return w.End.Add(-time.Second)
}

// CostedSales is every SKU's purchases per site day, each with the unit
// cost that applied that day: the latest one imported from that day or
// before. A sale without one is not costed. Units and line revenue are
// what spur.js saw bought, never the ledger, which knows no SKUs. Its
// arguments are the site's zone, the site, the start and end of the
// window, and the site again.
const CostedSales = `
	SELECT p.sku AS sku, p.day AS day, p.units AS units, p.revenue AS revenue,
		c.sku != '' AS costed, p.units * c.cost AS cost
	FROM (
		SELECT sku, toDate(hour, ?) AS day, sum(units) AS units, sum(revenue_cents) AS revenue
		FROM product_hourly
		WHERE site_id = ? AND hour >= ? AND hour < ?
		GROUP BY sku, day
		HAVING units != 0
	) AS p
	ASOF LEFT JOIN (
		SELECT key AS sku, day, sum(value) AS cost
		FROM dataset_values
		WHERE site_id = ? AND dataset = 'product_costs'
		GROUP BY sku, day
		HAVING sum(entries) > 0
	) AS c ON p.sku = c.sku AND p.day >= c.day`

// margin reads gross profit from the costed sales. Only sales with a cost
// count, on both sides of a margin, so a missing cost never passes for a
// free product.
type margin struct {
	oneRead
	value string
}

var marginKeys = map[Dimension]string{
	Total:   "''",
	Day:     "toString(day)",
	Product: "sku",
}

func (m margin) sql(p Plan, s scope) []Statement {
	w := s.window
	orderBy, orderArgs := order(p)

	return []Statement{{SQL: fmt.Sprintf(`
		SELECT %s AS key, toFloat64(%s) AS value
		FROM (%s)
		WHERE costed
		GROUP BY key
		%s`, marginKeys[p.query.By], m.value, CostedSales, orderBy),
		Args: slices.Concat([]any{w.Zone, s.siteID, w.Start, w.End, s.siteID}, orderArgs)}}
}

// target spreads each month's target evenly over its days, so a period
// that covers half a month aims for half its target.
type target struct {
	oneRead
	figure string
}

func (t target) sql(p Plan, s scope) []Statement {
	w := s.window
	key := "''"
	if p.query.By == Day {
		key = "toString(day)"
	}
	orderBy, orderArgs := order(p)

	return []Statement{{SQL: fmt.Sprintf(`
		SELECT %s AS key, sum(daily) AS value
		FROM (
			SELECT arrayJoin(arrayMap(i -> addDays(month, i), range(toUInt32(days)))) AS day, toFloat64(target) / days AS daily
			FROM (
				SELECT day AS month, toDayOfMonth(toLastDayOfMonth(day)) AS days, sum(value) AS target
				FROM dataset_values
				WHERE site_id = ? AND dataset = ? AND key = ?
					AND day >= toStartOfMonth(toDate(?, ?)) AND day <= toDate(?, ?)
				GROUP BY day
				HAVING sum(entries) > 0
			)
		)
		WHERE day >= toDate(?, ?) AND day <= toDate(?, ?)
		GROUP BY key
		%s`, key, orderBy),
		Args: slices.Concat(
			[]any{s.siteID, datasets.Targets, t.figure, w.Start, w.Zone, w.lastMoment(), w.Zone},
			[]any{w.Start, w.Zone, w.lastMoment(), w.Zone},
			orderArgs,
		)}}
}
