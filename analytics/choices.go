package analytics

import (
	"context"
	"slices"
)

// Choice names what a choice report groups carts by: the payment method,
// the shipping method or the coupon code each one chose last.
type Choice string

const (
	ByPayment  Choice = "payments"
	ByShipping Choice = "shipping"
	ByCoupon   Choice = "coupons"
)

// choice is what a report reads: the column the per-cart reads name the
// choice by, and which rows it shows. A coupon code shows once two carts
// used it in the period or two orders carried it: a code sent to one buyer
// alone tells nothing about the code and something about the buyer.
type choice struct {
	column, shown string
}

var choices = map[Choice]choice{
	ByPayment:  {column: "payment", shown: "1"},
	ByShipping: {column: "shipping", shown: "1"},
	ByCoupon:   {column: "coupon", shown: "carts >= 2 OR orders >= 2"},
}

// Chosen counts the carts that began checkout in a period and chose
// something last: how many bought and how many saw their payment fail.
type Chosen struct {
	Carts     uint64 `json:"carts"`
	Purchased uint64 `json:"purchased"`
	Failed    uint64 `json:"failed"`
}

// ChoiceRow is one payment method, shipping method or coupon code: the
// carts that chose it in the period and in the one before, whether their
// failed payments clearly rose, and the orders of carts that chose it with
// the money and discounts they moved in the period. Every row splits its
// money the same way. Codes also say who placed their orders.
type ChoiceRow struct {
	Key       string       `json:"key"`
	Current   Chosen       `json:"current"`
	Previous  Chosen       `json:"previous"`
	Rising    bool         `json:"rising"`
	Orders    int64        `json:"orders"`
	Revenue   int64        `json:"revenue"`
	Discounts int64        `json:"discounts"`
	Buyers    *OrderBuyers `json:"buyers,omitempty"`
}

// OrderBuyers count the orders of new and of returning buyers, told apart
// the way Customers tells them. The rest of the orders are of buyers nobody
// recognized. A code that mostly returning buyers use gives away margin
// instead of winning anyone.
type OrderBuyers struct {
	New       int64 `ch:"new" json:"new"`
	Returning int64 `ch:"returning" json:"returning"`
}

// Choices is one choice report of a period, named by the filter it
// applied. Revenue is net sales once every ledger entry of the period
// splits its money, else what buyers paid less what went back; Discounts
// are known only with net sales. Unchosen is the money of orders whose
// cart named no such choice Spur saw: no tracked checkout, no shipping
// chosen, no code used. Under a filter it counts only tracked carts.
type Choices struct {
	Period   Period         `json:"period"`
	Filter   CheckoutFilter `json:"filter"`
	By       Choice         `json:"by"`
	Currency string         `json:"currency"`
	NetSales bool           `json:"netSales"`
	Rows     []ChoiceRow    `json:"rows"`
	Unchosen Untracked      `json:"unchosen"`
}

// Choices ranks a period's carts by what they chose last, most carts
// first, at most limit. The money comes only from the order ledger, in the
// given currency, joined to each order's cart.
func (c *ClickHouse) Choices(ctx context.Context, siteID uint32, currency string, period Period, by Choice, filter CheckoutFilter, limit int) (Choices, error) {
	report, ok := choices[by]
	if !ok {
		by, report = ByPayment, choices[ByPayment]
	}
	filter = filter.Normalized()
	result := Choices{Period: period, Filter: filter, By: by, Currency: currency, Rows: []ChoiceRow{}}

	narrow, narrowArgs := filter.where()
	cohort, cohortArgs := carts(siteID, period, period.Previous())
	entries, entriesArgs := checkoutEntries.query(siteID, currency, period)
	tracked := "1"
	if filter != (CheckoutFilter{}) {
		tracked = "tracked"
	}

	var (
		netSales bool
		rows     []struct {
			Key       string `ch:"key"`
			Carts     uint64 `ch:"carts"`
			Purchased uint64 `ch:"purchased"`
			Failed    uint64 `ch:"failed"`
			Before    uint64 `ch:"before"`
			Bought    uint64 `ch:"bought"`
			Declined  uint64 `ch:"declined"`
			Orders    int64  `ch:"orders"`
			Revenue   int64  `ch:"revenue"`
			Net       int64  `ch:"net"`
			Discounts int64  `ch:"discounts"`
		}
	)
	// The row of orders without a choice sorts first, so the limit never
	// cuts it.
	err := parallel(ctx,
		func(ctx context.Context) error {
			var err error
			netSales, err = c.periodNetSales(ctx, siteID, currency, period)
			return err
		},
		func(ctx context.Context) error {
			return c.conn.Select(bounded(ctx), &rows, `
				SELECT key, carts, purchased, failed, before, bought, declined, orders, revenue, net, discounts
				FROM (
					SELECT `+report.column+` AS key,
						countIf(current) AS carts, countIf(current AND bitTest(steps, 4)) AS purchased,
						countIf(current AND bitTest(steps, 5)) AS failed,
						countIf(NOT current) AS before, countIf(NOT current AND bitTest(steps, 4)) AS bought,
						countIf(NOT current AND bitTest(steps, 5)) AS declined
					FROM (`+cohort+`)
					WHERE key != ''`+narrow+`
					GROUP BY key
				) AS chosen
				FULL OUTER JOIN (
					SELECT `+report.column+` AS key, toInt64(countIf(kind = 'order')) AS orders,
						sum(gross_cents) + sum(refund_cents) AS revenue, sum(net_cents) AS net, sum(discount_cents) AS discounts
					FROM (`+entries+`)
					WHERE `+tracked+narrow+`
					GROUP BY key
				) AS bought USING (key)
				WHERE key = '' OR `+report.shown+`
				ORDER BY key != '', carts DESC, orders DESC, key
				LIMIT ?`, slices.Concat(cohortArgs, narrowArgs, entriesArgs, narrowArgs, []any{limit + 1})...)
		},
	)
	if err != nil {
		return result, err
	}

	result.NetSales = netSales
	for _, row := range rows {
		money := chooseMoney(netSales, row.Revenue, row.Net)
		if row.Key == "" {
			result.Unchosen = Untracked{Orders: row.Orders, Revenue: money}
			continue
		}
		now, before := Chosen{row.Carts, row.Purchased, row.Failed}, Chosen{row.Before, row.Bought, row.Declined}
		result.Rows = append(result.Rows, ChoiceRow{
			Key: row.Key, Current: now, Previous: before,
			Rising: rose(share{now.Failed, now.Carts}, share{before.Failed, before.Carts}),
			Orders: row.Orders, Revenue: money, Discounts: row.Discounts,
		})
	}
	if len(result.Rows) > limit {
		result.Rows = result.Rows[:limit]
	}
	if by != ByCoupon || len(result.Rows) == 0 {
		return result, nil
	}

	buyers, err := c.codeBuyers(ctx, siteID, currency, period, filter)
	for i, row := range result.Rows {
		result.Rows[i].Buyers = &OrderBuyers{}
		if counted, ok := buyers[row.Key]; ok {
			result.Rows[i].Buyers = &counted
		}
	}

	return result, err
}

// codeBuyers splits the period's orders of carts that used a code by who
// placed them.
func (c *ClickHouse) codeBuyers(ctx context.Context, siteID uint32, currency string, period Period, filter CheckoutFilter) (map[string]OrderBuyers, error) {
	narrow, narrowArgs := filter.where()
	entries, entriesArgs := checkoutEntries.query(siteID, currency, period)
	keyScope := `SELECT order_key FROM order_ledger WHERE site_id = ? AND currency = ? AND kind = 'order' AND occurred_at >= ? AND occurred_at < ?`
	keyArgs := []any{siteID, currency, period.start(), period.end()}
	orders, ordersArgs := buyerOrders(siteID, period.end(), keyScope, keyArgs)
	var rows []struct {
		Key string `ch:"key"`
		OrderBuyers
	}
	err := c.conn.Select(history(ctx), &rows, `
		SELECT e.coupon AS key,
			toInt64(countIf(b.buyer != 0 AND NOT b.returning)) AS new,
			toInt64(countIf(b.returning)) AS returning
		FROM (`+entries+`) AS e
		LEFT JOIN (`+orders+`) AS b ON b.order_key = e.order_key
		WHERE e.kind = 'order' AND e.coupon != ''`+narrow+`
		GROUP BY key`, slices.Concat(entriesArgs, ordersArgs, narrowArgs)...)

	buyers := make(map[string]OrderBuyers, len(rows))
	for _, row := range rows {
		buyers[row.Key] = row.OrderBuyers
	}

	return buyers, err
}

// checkoutEntries carry what each order's cart chose in checkout, under
// the names the per-cart reads use.
var checkoutEntries = cartJoin{
	rollup: "cart_checkout",
	merged: `groupBitOr(steps) AS steps,
		argMaxMerge(payment) AS payment, argMaxMerge(shipping) AS shipping, argMaxMerge(coupon) AS coupon`,
	columns: "c.steps AS steps, c.payment AS payment, c.shipping AS shipping, c.coupon AS coupon",
}
