package analytics

import (
	"context"

	"github.com/ClickHouse/clickhouse-go/v2"

	"app/pkg/events"
)

// RecordLedger appends one batch of order ledger deltas as a single block.
// The token makes the insert idempotent: a batch whose acknowledgement was
// lost is skipped when it is sent again, and so is its revenue_hourly share.
func (c *ClickHouse) RecordLedger(ctx context.Context, token string, entries []events.OrderLedgerEntry) error {
	ctx = clickhouse.Context(ctx, clickhouse.WithSettings(clickhouse.Settings{
		"insert_deduplication_token": token,
		"async_insert":               0,
	}))

	batch, err := c.conn.PrepareBatch(ctx, `INSERT INTO order_ledger (
		site_id, channel, occurred_at, event_id, order_key, kind, customer_hash, returning, surface, currency,
		gross_cents, tax_cents, net_cents, shipping_cents, discount_cents, refund_cents, itemized, cancels_order)`)
	if err != nil {
		return err
	}
	defer batch.Close()

	for _, e := range entries {
		err := batch.Append(
			e.SiteID, e.Channel, e.OccurredAt, e.EventID, e.OrderKey, int8(e.Kind), e.CustomerHash, e.Returning, int8(e.Surface), e.Currency,
			e.GrossCents, e.TaxCents, e.NetCents, e.ShippingCents, e.DiscountCents, e.RefundCents, e.Itemized, e.CancelsOrder,
		)
		if err != nil {
			return err
		}
	}

	return batch.Send()
}

// cartJoin reads a period's ledger entries in one currency, each with what
// one per-cart rollup knows about its order's cart. The join goes by order
// key, so a refund months later still finds its order's cart. Entries are
// few next to events and the ledger is ordered by site and time, so the join
// stays a small, bounded read.
type cartJoin struct {
	rollup  string // a per-cart table ordered by site_id, cart_key
	merged  string // what each cart merges to, read back as c
	columns string // what each entry takes from c, under the names its report groups by
}

// touchEntries carry the touch that brought each order's cart, under the
// columns the visit rollups use.
var touchEntries = cartJoin{
	rollup: "cart_state",
	merged: "argMaxMerge(touch) AS touch",
	columns: `c.touch.acquisition AS acquisition, c.touch.utm_source AS utm_source, c.touch.utm_medium AS utm_medium,
		c.touch.utm_campaign AS utm_campaign, c.touch.click_id AS click_id, c.touch.referrer_domain AS referrer_domain,
		c.touch.landing_path AS landing_path, c.touch.device AS device`,
}

func (j cartJoin) query(siteID uint32, currency string, period Period) (string, []any) {
	return `
		SELECT l.order_key AS order_key, l.occurred_at AS occurred_at, l.kind AS kind, l.gross_cents AS gross_cents, l.refund_cents AS refund_cents,
			l.net_cents AS net_cents, l.discount_cents AS discount_cents, l.itemized AS itemized,
			toBool(c.cart_key != '') AS tracked, ` + j.columns + `
		FROM order_ledger AS l
		LEFT JOIN (
			SELECT cart_key, ` + j.merged + `
			FROM ` + j.rollup + `
			WHERE site_id = ? AND cart_key IN (
				SELECT order_key FROM order_ledger
				WHERE site_id = ? AND currency = ? AND occurred_at >= ? AND occurred_at < ?
			)
			GROUP BY cart_key
		) AS c ON c.cart_key = l.order_key
		WHERE l.site_id = ? AND l.currency = ? AND l.occurred_at >= ? AND l.occurred_at < ?`,
		[]any{siteID, siteID, currency, period.start(), period.end(), siteID, currency, period.start(), period.end()}
}

// periodNetSales reports whether every ledger entry of period in currency
// splits its money, without touching any cart table.
func (c *ClickHouse) periodNetSales(ctx context.Context, siteID uint32, currency string, period Period) (bool, error) {
	var unitemized uint64
	err := c.conn.QueryRow(ctx, `
		SELECT countIf(NOT itemized)
		FROM order_ledger
		WHERE site_id = ? AND currency = ? AND occurred_at >= ? AND occurred_at < ?`,
		siteID, currency, period.start(), period.end()).Scan(&unitemized)

	return unitemized == 0, err
}

// chooseMoney picks net sales once every entry splits its money, else revenue.
func chooseMoney(netSales bool, revenue, net int64) int64 {
	if netSales {
		return net
	}

	return revenue
}
