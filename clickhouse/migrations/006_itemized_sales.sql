-- Net sales in Shopify's terms: gross sales less discounts less returns,
-- with shipping and taxes beside them. The ledger already has the columns;
-- `itemized` now says an entry filled them, so a zero tax is told apart
-- from an unknown one. Entries booked before stay unitemized, and a period
-- with any of them shows no net sales. revenue_hourly gains the returns, the
-- net value of goods that refunds and cancellations gave back, so gross
-- sales stay those of the orders placed, and a count of unitemized entries.
--
-- Stop `serve` while this runs: it flushes order webhooks into the ledger,
-- and an entry flushed between the view swap and the backfill would be
-- lost or counted twice. `ingest` never writes the ledger and may keep
-- running.

ALTER TABLE order_ledger ADD COLUMN IF NOT EXISTS itemized Bool DEFAULT false;

DROP VIEW IF EXISTS revenue_hourly_mv;

ALTER TABLE revenue_hourly
    ADD COLUMN IF NOT EXISTS returns_cents Int64 AFTER refund_cents,
    ADD COLUMN IF NOT EXISTS unitemized Int64;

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
    toInt64(countIf(kind = 'cancellation')) AS cancelled_orders,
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
    toInt64(countIf(kind = 'cancellation')) AS cancelled_orders,
    toInt64(countIf(kind = 'order' AND returning = 1)) AS returning_orders,
    toInt64(countIf(kind = 'order' AND surface = 'agent')) AS agent_orders,
    toInt64(countIf(NOT itemized)) AS unitemized
FROM order_ledger
GROUP BY site_id, channel, hour, currency;
