-- What visitors did on the site's pages, and the goals merchants track
-- themselves. Each rollup counts per UTC hour so reports group the hours
-- into the site's own days. Paths arrive masked and without query strings.
--
-- Stop `ingest` while this runs: the views start counting before the
-- backfill below repeats them over the raw events still inside their TTL,
-- and an event inserted in between would be counted twice. `serve` may keep
-- running.

-- spur.js reports each page view's engaged time and deepest scroll in one
-- engagement event when the page is left; averages divide by those reports.
CREATE TABLE IF NOT EXISTS page_hourly
(
    site_id         UInt32,
    channel         LowCardinality(String),
    hour            DateTime('UTC'),
    device          Enum8('unknown' = 0, 'desktop' = 1, 'mobile' = 2, 'tablet' = 3),
    path            String CODEC(ZSTD(1)),
    pageviews       SimpleAggregateFunction(sum, UInt64),
    visitors        AggregateFunction(uniq, UInt64),
    engagements     SimpleAggregateFunction(sum, UInt64),
    engaged_ms      SimpleAggregateFunction(sum, UInt64),
    scroll_depth    SimpleAggregateFunction(sum, UInt64),
    outbound_clicks SimpleAggregateFunction(sum, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, channel, hour, device, path)
SETTINGS non_replicated_deduplication_window = 10000;

CREATE MATERIALIZED VIEW IF NOT EXISTS page_hourly_mv TO page_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    device,
    path,
    toUInt64(countIf(event_name = 'page_view')) AS pageviews,
    uniqStateIf(session_id, event_name = 'page_view') AS visitors,
    toUInt64(countIf(event_name = 'engagement')) AS engagements,
    toUInt64(sumIf(engaged_ms, event_name = 'engagement')) AS engaged_ms,
    toUInt64(sumIf(scroll_depth, event_name = 'engagement')) AS scroll_depth,
    toUInt64(countIf(event_name = 'outbound_click')) AS outbound_clicks
FROM events
WHERE event_name IN ('page_view', 'engagement', 'outbound_click') AND path != ''
GROUP BY site_id, channel, hour, device, path;

-- Where visitors left to: the host of each outbound link, and the page
-- they left from.
CREATE TABLE IF NOT EXISTS outbound_hourly
(
    site_id  UInt32,
    channel  LowCardinality(String),
    hour     DateTime('UTC'),
    device   Enum8('unknown' = 0, 'desktop' = 1, 'mobile' = 2, 'tablet' = 3),
    domain   LowCardinality(String),
    path     String CODEC(ZSTD(1)),
    clicks   SimpleAggregateFunction(sum, UInt64),
    visitors AggregateFunction(uniq, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, channel, hour, device, domain, path)
SETTINGS non_replicated_deduplication_window = 10000;

CREATE MATERIALIZED VIEW IF NOT EXISTS outbound_hourly_mv TO outbound_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    device,
    props['domain'] AS domain,
    path,
    toUInt64(count()) AS clicks,
    uniqState(session_id) AS visitors
FROM events
WHERE event_name = 'outbound_click' AND props['domain'] != ''
GROUP BY site_id, channel, hour, device, domain, path;

-- A merchant's own events, by the way their session arrived and the page
-- they happened on. The ingest admits at most 100 custom names per site
-- (ingest.MaxCustomNames), which bounds this table per site. The list below
-- is Spur's own taxonomy (pkg/events/names.go); a built-in name added there
-- belongs here too.
CREATE TABLE IF NOT EXISTS custom_event_hourly
(
    site_id     UInt32,
    channel     LowCardinality(String),
    hour        DateTime('UTC'),
    device      Enum8('unknown' = 0, 'desktop' = 1, 'mobile' = 2, 'tablet' = 3),
    event_name  LowCardinality(String),
    acquisition LowCardinality(String),
    path        String CODEC(ZSTD(1)),
    events      SimpleAggregateFunction(sum, UInt64),
    visitors    AggregateFunction(uniq, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, channel, hour, device, event_name, acquisition, path)
SETTINGS non_replicated_deduplication_window = 10000;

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
    uniqState(session_id) AS visitors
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

-- The backfill repeats each view's query; ClickHouse cannot replay a view.
INSERT INTO page_hourly
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    device,
    path,
    toUInt64(countIf(event_name = 'page_view')) AS pageviews,
    uniqStateIf(session_id, event_name = 'page_view') AS visitors,
    toUInt64(countIf(event_name = 'engagement')) AS engagements,
    toUInt64(sumIf(engaged_ms, event_name = 'engagement')) AS engaged_ms,
    toUInt64(sumIf(scroll_depth, event_name = 'engagement')) AS scroll_depth,
    toUInt64(countIf(event_name = 'outbound_click')) AS outbound_clicks
FROM events
WHERE event_name IN ('page_view', 'engagement', 'outbound_click') AND path != ''
GROUP BY site_id, channel, hour, device, path;

INSERT INTO outbound_hourly
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    device,
    props['domain'] AS domain,
    path,
    toUInt64(count()) AS clicks,
    uniqState(session_id) AS visitors
FROM events
WHERE event_name = 'outbound_click' AND props['domain'] != ''
GROUP BY site_id, channel, hour, device, domain, path;

INSERT INTO custom_event_hourly
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    device,
    event_name,
    acquisition,
    path,
    toUInt64(count()) AS events,
    uniqState(session_id) AS visitors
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
