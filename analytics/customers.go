package analytics

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/date"
)

// Buyers are told apart by the anonymous customer hash a shop's order
// webhook carries and, where it carries none, by the consented visitor who
// held the order's cart (cart_state). An order is a returning buyer's when
// the shop says so or its buyer placed an earlier order that was not
// canceled as a whole; a canceled order never makes its buyer a returning
// one. Orders of buyers nobody recognizes stay unrecognized, never new: a
// guess would flatter the share of new buyers.
//
// buyerOrders classifies orders whose keys are returned by keyScope (a
// subquery of order_key) as of until: it resolves each scoped order's buyer
// and checks whether that buyer has an earlier kept order, without running
// a window sort over unrecognized (buyer = 0) orders.
func buyerOrders(siteID uint32, until time.Time, keyScope string, keyArgs []any) (string, []any) {
	firstKept := `
		SELECT buyer, min((placed, order_key)) AS first_kept
		FROM (
			SELECT o.order_key AS order_key, o.occurred_at AS placed,
				if(o.customer_hash != 0, o.customer_hash, b.visitor) AS buyer
			FROM order_ledger AS o
			LEFT JOIN (
				SELECT cart_key, max(visitor) AS visitor
				FROM cart_state
				WHERE site_id = ? AND cart_key IN (
					SELECT order_key FROM order_ledger WHERE site_id = ? AND kind = 'order' AND customer_hash = 0 AND occurred_at < ?
				)
				GROUP BY cart_key
			) AS b ON b.cart_key = o.order_key
			WHERE o.site_id = ? AND o.kind = 'order' AND o.occurred_at < ?
			  AND o.order_key NOT IN (
				SELECT order_key FROM order_ledger WHERE site_id = ? AND cancels_order AND occurred_at < ?
			  )
		)
		WHERE buyer != 0
		GROUP BY buyer`

	sql := `
		SELECT o.order_key AS order_key, o.placed AS placed, o.buyer AS buyer,
			o.told OR (o.buyer != 0 AND f.buyer != 0 AND (o.placed, o.order_key) > f.first_kept) AS returning
		FROM (
			SELECT o.order_key AS order_key, o.occurred_at AS placed, o.returning AS told,
				if(o.customer_hash != 0, o.customer_hash, b.visitor) AS buyer
			FROM order_ledger AS o
			LEFT JOIN (
				SELECT cart_key, max(visitor) AS visitor
				FROM cart_state
				WHERE site_id = ? AND cart_key IN (` + keyScope + `)
				GROUP BY cart_key
			) AS b ON b.cart_key = o.order_key
			WHERE o.site_id = ? AND o.kind = 'order' AND o.occurred_at < ? AND o.order_key IN (` + keyScope + `)
		) AS o
		LEFT JOIN (` + firstKept + `) AS f ON f.buyer = o.buyer`

	args := slices.Concat(
		[]any{siteID}, keyArgs,
		[]any{siteID, until}, keyArgs,
		[]any{siteID, siteID, until, siteID, until, siteID, until},
	)

	return sql, args
}

// BuyerFigures are what one kind of buyer brought in a period: the orders
// they placed, how many buyers placed them, the value of those orders as
// the pulse measures an average order, and the money all their orders'
// entries moved in the period, refunds of earlier orders included.
type BuyerFigures struct {
	Orders  int64  `json:"orders"`
	Buyers  uint64 `json:"buyers"`
	Ordered int64  `json:"ordered"`
	Revenue int64  `json:"revenue"`
}

// BuyerMix splits a period's orders and money by who placed them.
type BuyerMix struct {
	New          BuyerFigures `json:"new"`
	Returning    BuyerFigures `json:"returning"`
	Unrecognized BuyerFigures `json:"unrecognized"`
}

// Customers compares the buyer mix of a period with the period before it.
// Money is net sales once every ledger entry of both periods splits it, else
// what buyers paid less what went back, so a change never compares one
// measure with the other. FirstOrder is the day of the oldest order the
// ledger knows: buyers whose earlier orders Spur never saw count as new.
type Customers struct {
	Period     Period     `json:"period"`
	Currency   string     `json:"currency"`
	NetSales   bool       `json:"netSales"`
	FirstOrder *date.Date `json:"firstOrder"`
	Current    BuyerMix   `json:"current"`
	Previous   BuyerMix   `json:"previous"`
}

// Customers reads who placed a site's orders in period and the one before,
// in one currency.
func (c *ClickHouse) Customers(ctx context.Context, siteID uint32, currency string, period Period) (Customers, error) {
	previous := period.Previous()
	report := Customers{Period: period, Currency: currency}
	ctx = history(ctx)

	var first []struct {
		At time.Time `ch:"at"`
	}
	err := c.conn.Select(ctx, &first, `
		SELECT occurred_at AS at
		FROM order_ledger
		WHERE site_id = ? AND kind = 'order' AND occurred_at < ?
		ORDER BY occurred_at ASC
		LIMIT 1`, siteID, period.end())
	if err != nil || len(first) == 0 {
		report.NetSales = true
		return report, err
	}
	day := date.Of(first[0].At.In(period.location()))
	report.FirstOrder = &day

	periodWhere := `site_id = ? AND currency = ? AND (occurred_at >= ? AND occurred_at < ? OR occurred_at >= ? AND occurred_at < ?)`
	periodArgs := []any{siteID, currency, previous.start(), previous.end(), period.start(), period.end()}
	keyScope := `SELECT order_key FROM order_ledger WHERE ` + periodWhere
	orders, ordersArgs := buyerOrders(siteID, period.end(), keyScope, periodArgs)

	var rows []struct {
		Side       string `ch:"side"`
		Kind       string `ch:"buyer_kind"`
		Orders     int64  `ch:"orders"`
		Buyers     uint64 `ch:"buyers"`
		Gross      int64  `ch:"gross"`
		Net        int64  `ch:"net"`
		Revenue    int64  `ch:"revenue"`
		Sales      int64  `ch:"sales"`
		Unitemized uint64 `ch:"unitemized"`
	}
	err = c.conn.Select(ctx, &rows, `
		SELECT if(e.occurred_at >= ?, 'current', 'previous') AS side,
			multiIf(b.returning, 'returning', b.buyer != 0, 'new', 'unrecognized') AS buyer_kind,
			toInt64(countIf(e.kind = 'order')) AS orders,
			uniqExactIf(b.buyer, e.kind = 'order' AND b.buyer != 0) AS buyers,
			sumIf(e.gross_cents, e.kind = 'order') AS gross,
			sumIf(e.net_cents, e.kind = 'order') AS net,
			sum(e.gross_cents) + sum(e.refund_cents) AS revenue,
			sum(e.net_cents) AS sales,
			countIf(NOT e.itemized) AS unitemized
		FROM order_ledger AS e
		LEFT JOIN (`+orders+`) AS b ON b.order_key = e.order_key
		WHERE e.site_id = ? AND e.currency = ? AND (e.occurred_at >= ? AND e.occurred_at < ? OR e.occurred_at >= ? AND e.occurred_at < ?)
		GROUP BY side, buyer_kind`,
		slices.Concat([]any{period.start()}, ordersArgs, periodArgs)...)
	if err != nil {
		return report, err
	}

	report.NetSales = true
	for _, row := range rows {
		report.NetSales = report.NetSales && row.Unitemized == 0
	}
	for _, row := range rows {
		figures := BuyerFigures{Orders: row.Orders, Buyers: row.Buyers, Ordered: row.Gross, Revenue: row.Revenue}
		if report.NetSales {
			figures.Ordered, figures.Revenue = row.Net, row.Sales
		}
		mix := &report.Previous
		if row.Side == "current" {
			mix = &report.Current
		}
		switch row.Kind {
		case "new":
			mix.New = figures
		case "returning":
			mix.Returning = figures
		default:
			mix.Unrecognized = figures
		}
	}

	return report, nil
}

// cohortMonths is how many months of first orders a cohort table follows,
// and how many months after its first each one is followed.
const cohortMonths = 6

// Cohort is the recognized buyers whose first order fell in Month, and how
// many of them ordered again in each calendar month after it: Returned[0]
// in the next month, Returned[1] in the one after. It holds only the months
// that have begun by the end of the period; the last of them may still be
// running.
type Cohort struct {
	Month    date.Date `json:"month"`
	Buyers   uint64    `json:"buyers"`
	Returned []uint64  `json:"returned"`
}

// Cohorts follow the buyers of the six months before the one a period ends
// in, as of its end. Orders canceled as a whole count neither as a first
// order nor as a return.
type Cohorts struct {
	Period Period   `json:"period"`
	Months []Cohort `json:"months"`
}

// Cohorts reads a site's repeat purchases by the month of each buyer's
// first order, in the site's time zone.
func (c *ClickHouse) Cohorts(ctx context.Context, siteID uint32, period Period) (Cohorts, error) {
	latest := date.Date{Year: period.To.Year, Month: period.To.Month, Day: 1}
	report := Cohorts{Period: period, Months: make([]Cohort, cohortMonths)}
	for i := range report.Months {
		month := latest.AddMonths(i - cohortMonths)
		report.Months[i] = Cohort{Month: month, Returned: make([]uint64, cohortMonths-i)}
	}

	until := period.end()
	var rows []struct {
		Month    time.Time `ch:"cohort"`
		Buyers   uint64    `ch:"buyers"`
		Returned []uint64  `ch:"returned"`
	}
	err := c.conn.Select(history(ctx), &rows, `
		SELECT cohort,
			count() AS buyers,
			[countIf(has(months, addMonths(cohort, 1))),
			 countIf(has(months, addMonths(cohort, 2))),
			 countIf(has(months, addMonths(cohort, 3))),
			 countIf(has(months, addMonths(cohort, 4))),
			 countIf(has(months, addMonths(cohort, 5))),
			 countIf(has(months, addMonths(cohort, 6)))] AS returned
		FROM (
			SELECT buyer, min(month) AS cohort, groupUniqArray(month) AS months
			FROM (
				SELECT if(o.customer_hash != 0, o.customer_hash, b.visitor) AS buyer,
					toStartOfMonth(o.occurred_at, ?) AS month
				FROM order_ledger AS o
				LEFT JOIN (
					SELECT cart_key, max(visitor) AS visitor
					FROM cart_state
					WHERE site_id = ? AND cart_key IN (
						SELECT order_key FROM order_ledger WHERE site_id = ? AND kind = 'order' AND customer_hash = 0 AND occurred_at < ?
					)
					GROUP BY cart_key
				) AS b ON b.cart_key = o.order_key
				WHERE o.site_id = ? AND o.kind = 'order' AND o.occurred_at < ?
				  AND o.order_key NOT IN (
					SELECT order_key FROM order_ledger WHERE site_id = ? AND cancels_order AND occurred_at < ?
				  )
			)
			WHERE buyer != 0
			GROUP BY buyer
			HAVING cohort >= toDate(?) AND cohort < toDate(?)
		)
		GROUP BY cohort`,
		period.timezone(), siteID, siteID, until, siteID, until, siteID, until,
		report.Months[0].Month.String(), latest.String())
	if err != nil {
		return report, err
	}

	for _, row := range rows {
		i := slices.IndexFunc(report.Months, func(m Cohort) bool { return m.Month == date.Of(row.Month) })
		if i < 0 {
			continue
		}
		report.Months[i].Buyers = row.Buyers
		copy(report.Months[i].Returned, row.Returned)
	}

	return report, nil
}

// history bounds the reads that join a site's whole order history.
func history(ctx context.Context) context.Context {
	return limited(ctx, 10*time.Second, 512<<20)
}
