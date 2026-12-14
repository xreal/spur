-- Custom events become metrics boards can split, measure and tie to sales:
--
--   1. custom_event_hourly counts the events that carried a value, sums the
--      values and keeps a t-digest for their median and p95.
--   2. custom_event_props_hourly splits each custom event by its props. The
--      ingest keeps at most 50 values per site, event, key and UTC day and
--      stores every further one as '(other)'; the backfill applies the same
--      cap to the history, keeping each day's first 50 values.
--   3. custom_event_sessions holds one row per session and UTC day with a
--      custom event or a purchase, for conversion and revenue of sessions
--      with and without an event. It expires with the raw events.
--
-- Values count from this migration on: before it a custom event's value was
-- read as money in the site's currency, so the backfills leave them at 0.
--
-- Stop `ingest` while this runs: the views start counting before the
-- backfills repeat them over the raw events still inside their TTL, and an
-- event inserted in between would be counted twice. `serve` may keep running.

DROP VIEW IF EXISTS custom_event_hourly_mv;

ALTER TABLE custom_event_hourly
    ADD COLUMN IF NOT EXISTS valued_events SimpleAggregateFunction(sum, UInt64),
    ADD COLUMN IF NOT EXISTS value_sum SimpleAggregateFunction(sum, Int64),
    ADD COLUMN IF NOT EXISTS value_quantiles AggregateFunction(quantilesTDigest(0.5, 0.95), Int64);

-- A value of 0 reads as no value: the events table has no other mark.
CREATE MATERIALIZED VIEW IF NOT EXISTS custom_event_hourly_mv TO custom_event_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    device,
    event_name,
    acquisition,
    path,
    toUInt64(count()) AS events,
    uniqState(session_id) AS visitors,
    toUInt64(countIf(value_cents != 0)) AS valued_events,
    sum(value_cents) AS value_sum,
    quantilesTDigestStateIf(0.5, 0.95)(value_cents, value_cents != 0) AS value_quantiles
FROM events
WHERE event_name NOT IN (
    'page_view', 'engagement', 'outbound_click',
    'category_view', 'list_view', 'product_view', 'product_select', 'search',
    'add_to_cart', 'remove_from_cart', 'view_cart', 'coupon_entered', 'gift_card_entered',
    'begin_checkout', 'checkout_step', 'checkout_step_complete', 'shipping_select', 'payment_select',
    'checkout_refused', 'order_requested', 'payment_failed', 'purchase', 'refund',
    'ui_pressed', 'ui_opened', 'ui_closed', 'ui_submitted', 'ui_rejected'
)
GROUP BY site_id, channel, hour, device, event_name, acquisition, path;

CREATE TABLE IF NOT EXISTS custom_event_props_hourly
(
    site_id    UInt32,
    hour       DateTime('UTC'),
    event_name LowCardinality(String),
    prop_key   LowCardinality(String),
    prop_value String CODEC(ZSTD(1)),
    events     SimpleAggregateFunction(sum, UInt64),
    sessions   AggregateFunction(uniq, UInt64),
    value_sum  SimpleAggregateFunction(sum, Int64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, hour, event_name, prop_key, prop_value)
SETTINGS non_replicated_deduplication_window = 10000;

CREATE MATERIALIZED VIEW IF NOT EXISTS custom_event_props_hourly_mv TO custom_event_props_hourly AS
SELECT
    site_id,
    toStartOfHour(timestamp) AS hour,
    event_name,
    prop_key,
    prop_value,
    toUInt64(count()) AS events,
    uniqState(session_id) AS sessions,
    sum(value_cents) AS value_sum
FROM events
ARRAY JOIN mapKeys(props) AS prop_key, mapValues(props) AS prop_value
WHERE notEmpty(props) AND event_name NOT IN (
    'page_view', 'engagement', 'outbound_click',
    'category_view', 'list_view', 'product_view', 'product_select', 'search',
    'add_to_cart', 'remove_from_cart', 'view_cart', 'coupon_entered', 'gift_card_entered',
    'begin_checkout', 'checkout_step', 'checkout_step_complete', 'shipping_select', 'payment_select',
    'checkout_refused', 'order_requested', 'payment_failed', 'purchase', 'refund',
    'ui_pressed', 'ui_opened', 'ui_closed', 'ui_submitted', 'ui_rejected'
)
GROUP BY site_id, hour, event_name, prop_key, prop_value;

-- first_hour is when the session first threw a custom event or bought that
-- day; it places the session in a period of the site's own days.
CREATE TABLE IF NOT EXISTS custom_event_sessions
(
    site_id        UInt32,
    day            Date,
    session_id     UInt64,
    first_hour     SimpleAggregateFunction(min, DateTime('UTC')),
    event_names    SimpleAggregateFunction(groupUniqArrayArray, Array(String)),
    purchases      SimpleAggregateFunction(sum, UInt64),
    order_cents    SimpleAggregateFunction(sum, Int64),
    order_currency SimpleAggregateFunction(max, FixedString(3))
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (site_id, day, session_id)
TTL day + INTERVAL 90 DAY DELETE
SETTINGS ttl_only_drop_parts = 1, non_replicated_deduplication_window = 10000;

CREATE MATERIALIZED VIEW IF NOT EXISTS custom_event_sessions_mv TO custom_event_sessions AS
SELECT
    site_id,
    toDate(timestamp) AS day,
    session_id,
    toStartOfHour(min(timestamp)) AS first_hour,
    groupUniqArrayIf(event_name, event_name != 'purchase') AS event_names,
    toUInt64(countIf(event_name = 'purchase')) AS purchases,
    sumIf(value_cents, event_name = 'purchase') AS order_cents,
    maxIf(currency, event_name = 'purchase') AS order_currency
FROM events
WHERE session_id != 0 AND (event_name = 'purchase' OR event_name NOT IN (
    'page_view', 'engagement', 'outbound_click',
    'category_view', 'list_view', 'product_view', 'product_select', 'search',
    'add_to_cart', 'remove_from_cart', 'view_cart', 'coupon_entered', 'gift_card_entered',
    'begin_checkout', 'checkout_step', 'checkout_step_complete', 'shipping_select', 'payment_select',
    'checkout_refused', 'order_requested', 'payment_failed', 'purchase', 'refund',
    'ui_pressed', 'ui_opened', 'ui_closed', 'ui_submitted', 'ui_rejected'
))
GROUP BY site_id, day, session_id;

-- The backfills repeat each view's query over the raw events; ClickHouse
-- cannot replay a view. Single-threaded small blocks keep them inside the
-- 1 GB a query may use on a 4 GB VPS, and larger groupings spill to disk.
INSERT INTO custom_event_props_hourly
WITH sent AS (
    SELECT site_id, timestamp, toStartOfHour(timestamp) AS sent_hour, toDate(timestamp) AS sent_day,
        event_name, session_id, sent_key, sent_value
    FROM events
    ARRAY JOIN mapKeys(props) AS sent_key, mapValues(props) AS sent_value
    WHERE notEmpty(props) AND event_name NOT IN (
        'page_view', 'engagement', 'outbound_click',
        'category_view', 'list_view', 'product_view', 'product_select', 'search',
        'add_to_cart', 'remove_from_cart', 'view_cart', 'coupon_entered', 'gift_card_entered',
        'begin_checkout', 'checkout_step', 'checkout_step_complete', 'shipping_select', 'payment_select',
        'checkout_refused', 'order_requested', 'payment_failed', 'purchase', 'refund',
        'ui_pressed', 'ui_opened', 'ui_closed', 'ui_submitted', 'ui_rejected'
    )
),
first_values AS (
    SELECT site_id, sent_day, event_name, sent_key, sent_value
    FROM sent
    GROUP BY site_id, sent_day, event_name, sent_key, sent_value
    ORDER BY min(timestamp)
    LIMIT 50 BY site_id, sent_day, event_name, sent_key
)
SELECT
    site_id,
    sent_hour AS hour,
    event_name,
    sent_key AS prop_key,
    kept_value AS prop_value,
    toUInt64(count()) AS events,
    uniqState(session_id) AS sessions,
    toInt64(0) AS value_sum
FROM (
    SELECT site_id, sent_hour, event_name, session_id, sent_key,
        if((site_id, sent_day, event_name, sent_key, sent_value) IN first_values, sent_value, '(other)') AS kept_value
    FROM sent
)
GROUP BY site_id, hour, event_name, prop_key, prop_value
SETTINGS max_threads = 1, max_insert_threads = 1, max_block_size = 16384,
         min_insert_block_size_rows = 262144, min_insert_block_size_bytes = 33554432;

INSERT INTO custom_event_sessions
SELECT
    site_id,
    toDate(timestamp) AS day,
    session_id,
    toStartOfHour(min(timestamp)) AS first_hour,
    groupUniqArrayIf(event_name, event_name != 'purchase') AS event_names,
    toUInt64(countIf(event_name = 'purchase')) AS purchases,
    sumIf(value_cents, event_name = 'purchase') AS order_cents,
    maxIf(currency, event_name = 'purchase') AS order_currency
FROM events
WHERE session_id != 0 AND (event_name = 'purchase' OR event_name NOT IN (
    'page_view', 'engagement', 'outbound_click',
    'category_view', 'list_view', 'product_view', 'product_select', 'search',
    'add_to_cart', 'remove_from_cart', 'view_cart', 'coupon_entered', 'gift_card_entered',
    'begin_checkout', 'checkout_step', 'checkout_step_complete', 'shipping_select', 'payment_select',
    'checkout_refused', 'order_requested', 'payment_failed', 'purchase', 'refund',
    'ui_pressed', 'ui_opened', 'ui_closed', 'ui_submitted', 'ui_rejected'
))
GROUP BY site_id, day, session_id
SETTINGS max_threads = 1, max_insert_threads = 1, max_block_size = 16384,
         min_insert_block_size_rows = 262144, min_insert_block_size_bytes = 33554432;
