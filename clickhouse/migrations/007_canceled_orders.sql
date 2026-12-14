-- Canceled orders count the cancellations that ended their order, every unit
-- canceled. revenue_hourly counted every cancellation entry, which was right
-- while only a released Payment booked one, but a cancellation before
-- capture now books one for a single unit too. The ledger gains
-- `cancels_order`, which OrbCart's `whole` on order.canceled sets, and the
-- rollup's column is spelled canceled_orders, like the rest of Spur.
--
-- Entries booked before were all released Payments, which end their whole
-- order, so they are marked as cancelling it. The mutation only fills the
-- new column; no amount changes.
--
-- Stop `serve` while this runs: it flushes order webhooks into the ledger,
-- and an entry flushed between the view swap and the backfill would be lost
-- or counted twice. `ingest` never writes the ledger and may keep running.

ALTER TABLE order_ledger ADD COLUMN IF NOT EXISTS cancels_order Bool DEFAULT false;

ALTER TABLE order_ledger UPDATE cancels_order = true WHERE kind = 'cancellation'
SETTINGS mutations_sync = 2;

DROP VIEW IF EXISTS revenue_hourly_mv;

ALTER TABLE revenue_hourly RENAME COLUMN IF EXISTS cancelled_orders TO canceled_orders;

-- Emptied first so a run that failed halfway can simply run again.
TRUNCATE TABLE revenue_hourly;

CREATE MATERIALIZED VIEW IF NOT EXISTS revenue_hourly_mv TO revenue_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(occurred_at) AS hour,
    currency,
    sum(gross_cents) AS gross_cents,
    sum(tax_cents) AS tax_cents,
    sum(net_cents) AS net_cents,
    sum(shipping_cents) AS shipping_cents,
    sum(discount_cents) AS discount_cents,
    sum(refund_cents) AS refund_cents,
    sumIf(order_ledger.net_cents, kind != 'order') AS returns_cents,
    toInt64(countIf(kind = 'order')) AS orders,
    toInt64(countIf(cancels_order)) AS canceled_orders,
    toInt64(countIf(kind = 'order' AND returning = 1)) AS returning_orders,
    toInt64(countIf(kind = 'order' AND surface = 'agent')) AS agent_orders,
    toInt64(countIf(NOT itemized)) AS unitemized
FROM order_ledger
GROUP BY site_id, channel, hour, currency;

-- The backfill repeats the view's query; ClickHouse cannot replay a view.
INSERT INTO revenue_hourly
SELECT
    site_id,
    channel,
    toStartOfHour(occurred_at) AS hour,
    currency,
    sum(gross_cents) AS gross_cents,
    sum(tax_cents) AS tax_cents,
    sum(net_cents) AS net_cents,
    sum(shipping_cents) AS shipping_cents,
    sum(discount_cents) AS discount_cents,
    sum(refund_cents) AS refund_cents,
    sumIf(order_ledger.net_cents, kind != 'order') AS returns_cents,
    toInt64(countIf(kind = 'order')) AS orders,
    toInt64(countIf(cancels_order)) AS canceled_orders,
    toInt64(countIf(kind = 'order' AND returning = 1)) AS returning_orders,
    toInt64(countIf(kind = 'order' AND surface = 'agent')) AS agent_orders,
    toInt64(countIf(NOT itemized)) AS unitemized
FROM order_ledger
GROUP BY site_id, channel, hour, currency;
