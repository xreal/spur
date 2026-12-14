-- How carts go through checkout and why some stumble. A checkout belongs to
-- its cart, not to a visit: a payment provider's redirect or a cart resumed
-- days later carries it into another visit, and the order ledger names the
-- order by the same cart (OrbCart's shared key K). So reports count carts,
-- never events: a cart whose payment failed three times is one cart whose
-- payment failed. Events that name no cart count in no checkout.
--
-- Stop `ingest` while this runs: the views start counting before the
-- backfill below repeats them over the raw events still inside their TTL,
-- and an event inserted in between would be counted twice. `serve` may keep
-- running; it never writes events.

-- One row per cart and month: when its checkout began (its first checkout
-- event, which places it in a period), the steps it reached and what went
-- wrong as bits of `steps`, and the last payment method, shipping method
-- and coupon code it named; a later event naming none keeps the earlier
-- choice. Reports merge a cart's months when they read. Like cart_touch it
-- keeps no TTL: a refund months later still finds what its order chose.
--
-- Bits of steps: 0 address, 1 shipping, 2 payment, 3 order requested,
-- 4 purchased, 5 payment failed, 6 payment canceled by the buyer, 7 refused
-- by the checkout, 8 express checkout, 9 resumed cart. A step counts when
-- the shop said the cart entered or completed it under that name, or when
-- the checkout saved that region (OrbCart names its steps freely but its
-- regions not); choosing a method or a failing payment reaches its step.
CREATE TABLE IF NOT EXISTS cart_checkout
(
    site_id  UInt32,
    cart_key String CODEC(ZSTD(1)),
    day      Date,
    began    SimpleAggregateFunction(min, DateTime64(0, 'UTC')),
    steps    SimpleAggregateFunction(groupBitOr, UInt16),
    payment  AggregateFunction(argMax, String, DateTime64(0, 'UTC')),
    shipping AggregateFunction(argMax, String, DateTime64(0, 'UTC')),
    coupon   AggregateFunction(argMax, String, DateTime64(0, 'UTC'))
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (site_id, cart_key)
SETTINGS non_replicated_deduplication_window = 10000;

CREATE MATERIALIZED VIEW IF NOT EXISTS cart_checkout_mv TO cart_checkout AS
SELECT
    site_id,
    cart_key,
    toDate(timestamp) AS day,
    min(timestamp) AS began,
    groupBitOr(toUInt16(
          if(event_name IN ('checkout_step', 'checkout_step_complete')
              AND (checkout_step = 'address' OR has(splitByChar(',', props['regions']), 'address')), 1, 0)
        + if(event_name = 'shipping_select' OR event_name IN ('checkout_step', 'checkout_step_complete')
              AND (checkout_step = 'shipping' OR has(splitByChar(',', props['regions']), 'shipping')), 2, 0)
        + if(event_name IN ('payment_select', 'payment_failed') OR event_name IN ('checkout_step', 'checkout_step_complete')
              AND (checkout_step = 'payment' OR has(splitByChar(',', props['regions']), 'payment')), 4, 0)
        + if(event_name = 'order_requested', 8, 0)
        + if(event_name = 'purchase', 16, 0)
        + if(event_name = 'payment_failed' AND props['outcome'] != 'canceled', 32, 0)
        + if(event_name = 'payment_failed' AND props['outcome'] = 'canceled', 64, 0)
        + if(event_name = 'checkout_refused', 128, 0)
        + if(express_checkout = 1, 256, 0)
        + if(resumed_cart = 1, 512, 0)
    )) AS steps,
    argMaxStateIf(toString(payment_method), timestamp, payment_method != '') AS payment,
    argMaxStateIf(toString(shipping_method), timestamp, shipping_method != '') AS shipping,
    argMaxStateIf(toString(coupon_code), timestamp, coupon_code != '') AS coupon
FROM events
WHERE cart_key != ''
  AND event_name IN ('begin_checkout', 'checkout_step', 'checkout_step_complete', 'shipping_select', 'payment_select',
                     'checkout_refused', 'order_requested', 'payment_failed', 'purchase')
GROUP BY site_id, cart_key, day;

-- Why checkouts stumble, per hour: each failed payment by its outcome, each
-- refusal by its code and each field a checkout form rejected by its name.
-- These count events, not buyers; the carts behind failures and refusals
-- are in cart_checkout. A form names no cart, so its rejections count only
-- here, and only those of forms inside the checkout.
CREATE TABLE IF NOT EXISTS checkout_hourly
(
    site_id UInt32,
    channel LowCardinality(String),
    hour    DateTime('UTC'),
    kind    LowCardinality(String),
    reason  LowCardinality(String),
    events  UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, channel, hour, kind, reason)
SETTINGS non_replicated_deduplication_window = 10000;

CREATE MATERIALIZED VIEW IF NOT EXISTS checkout_hourly_mv TO checkout_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    toString(event_name) AS kind,
    reason,
    count() AS events
FROM events
ARRAY JOIN if(event_name = 'ui_rejected', splitByChar(',', props['fields']),
              [if(event_name = 'payment_failed', props['outcome'], props['code'])]) AS reason
WHERE event_name IN ('payment_failed', 'checkout_refused')
   OR event_name = 'ui_rejected' AND startsWith(props['scope'], 'checkout')
GROUP BY site_id, channel, hour, kind, reason;

-- The backfill repeats each view's query; ClickHouse cannot replay a view.
INSERT INTO cart_checkout
SELECT
    site_id,
    cart_key,
    toDate(timestamp) AS day,
    min(timestamp) AS began,
    groupBitOr(toUInt16(
          if(event_name IN ('checkout_step', 'checkout_step_complete')
              AND (checkout_step = 'address' OR has(splitByChar(',', props['regions']), 'address')), 1, 0)
        + if(event_name = 'shipping_select' OR event_name IN ('checkout_step', 'checkout_step_complete')
              AND (checkout_step = 'shipping' OR has(splitByChar(',', props['regions']), 'shipping')), 2, 0)
        + if(event_name IN ('payment_select', 'payment_failed') OR event_name IN ('checkout_step', 'checkout_step_complete')
              AND (checkout_step = 'payment' OR has(splitByChar(',', props['regions']), 'payment')), 4, 0)
        + if(event_name = 'order_requested', 8, 0)
        + if(event_name = 'purchase', 16, 0)
        + if(event_name = 'payment_failed' AND props['outcome'] != 'canceled', 32, 0)
        + if(event_name = 'payment_failed' AND props['outcome'] = 'canceled', 64, 0)
        + if(event_name = 'checkout_refused', 128, 0)
        + if(express_checkout = 1, 256, 0)
        + if(resumed_cart = 1, 512, 0)
    )) AS steps,
    argMaxStateIf(toString(payment_method), timestamp, payment_method != '') AS payment,
    argMaxStateIf(toString(shipping_method), timestamp, shipping_method != '') AS shipping,
    argMaxStateIf(toString(coupon_code), timestamp, coupon_code != '') AS coupon
FROM events
WHERE cart_key != ''
  AND event_name IN ('begin_checkout', 'checkout_step', 'checkout_step_complete', 'shipping_select', 'payment_select',
                     'checkout_refused', 'order_requested', 'payment_failed', 'purchase')
GROUP BY site_id, cart_key, day;

INSERT INTO checkout_hourly
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    toString(event_name) AS kind,
    reason,
    count() AS events
FROM events
ARRAY JOIN if(event_name = 'ui_rejected', splitByChar(',', props['fields']),
              [if(event_name = 'payment_failed', props['outcome'], props['code'])]) AS reason
WHERE event_name IN ('payment_failed', 'checkout_refused')
   OR event_name = 'ui_rejected' AND startsWith(props['scope'], 'checkout')
GROUP BY site_id, channel, hour, kind, reason;
