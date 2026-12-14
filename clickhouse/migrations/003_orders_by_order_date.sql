-- Orders count on the day they are placed, money on the day it moves: a
-- cancellation takes its amount back as a refund on its own day but never
-- the order out of a day's count, so no day reports negative orders and an
-- order value is never split from its order. Cancellations get their own
-- count instead.
--
-- order_ledger has no TTL and is the source of truth, so the rollup is
-- rebuilt from it. Stop `serve` while this runs: a ledger batch written
-- between the view's recreation and the rebuild would be counted twice.
DROP VIEW IF EXISTS revenue_daily_mv;

ALTER TABLE revenue_daily ADD COLUMN IF NOT EXISTS cancelled_orders Int64 AFTER orders;

TRUNCATE TABLE revenue_daily;

CREATE MATERIALIZED VIEW IF NOT EXISTS revenue_daily_mv TO revenue_daily AS
SELECT
    site_id,
    channel,
    toDate(occurred_at) AS day,
    currency,
    sum(gross_cents) AS gross_cents,
    sum(tax_cents) AS tax_cents,
    sum(net_cents) AS net_cents,
    sum(shipping_cents) AS shipping_cents,
    sum(discount_cents) AS discount_cents,
    sum(refund_cents) AS refund_cents,
    toInt64(countIf(kind = 'order')) AS orders,
    toInt64(countIf(kind = 'cancellation')) AS cancelled_orders,
    toInt64(countIf(kind = 'order' AND returning = 1)) AS returning_orders,
    toInt64(countIf(kind = 'order' AND surface = 'agent')) AS agent_orders
FROM order_ledger
GROUP BY site_id, channel, day, currency;

INSERT INTO revenue_daily (site_id, channel, day, currency, gross_cents, tax_cents, net_cents, shipping_cents,
    discount_cents, refund_cents, orders, cancelled_orders, returning_orders, agent_orders)
SELECT
    site_id,
    channel,
    toDate(occurred_at) AS day,
    currency,
    sum(gross_cents) AS gross_cents,
    sum(tax_cents) AS tax_cents,
    sum(net_cents) AS net_cents,
    sum(shipping_cents) AS shipping_cents,
    sum(discount_cents) AS discount_cents,
    sum(refund_cents) AS refund_cents,
    toInt64(countIf(kind = 'order')) AS orders,
    toInt64(countIf(kind = 'cancellation')) AS cancelled_orders,
    toInt64(countIf(kind = 'order' AND returning = 1)) AS returning_orders,
    toInt64(countIf(kind = 'order' AND surface = 'agent')) AS agent_orders
FROM order_ledger
GROUP BY site_id, channel, day, currency;
