-- A site reports in its own time zone: its day starts at local midnight,
-- and "today" compares with yesterday up to the same time. Revenue,
-- product and search rollups therefore count per UTC hour, like
-- site_hourly already does, and reports group the hours into the site's
-- days when they read. A site that changes its zone sees its history
-- regrouped, never a mix of old and new days. Zones offset by half an hour
-- count each hour to the day it starts in.
--
-- Stop `ingest` and `serve` while this runs: the views are swapped before
-- the backfill, and anything inserted in between would be lost or counted
-- twice. Product and search rollups are rebuilt from raw events, so the
-- guards below refuse to run once a daily rollup holds a day whose raw
-- events the TTL has already dropped; that history would be lost.

SELECT throwIf(count() > 0, 'product_daily holds days without raw events, migrate them by hand')
FROM product_daily
WHERE (site_id, day) NOT IN (SELECT DISTINCT site_id, toDate(timestamp) FROM events);

SELECT throwIf(count() > 0, 'search_daily holds days without raw events, migrate them by hand')
FROM search_daily
WHERE (site_id, day) NOT IN (SELECT DISTINCT site_id, toDate(timestamp) FROM events);

DROP VIEW IF EXISTS revenue_daily_mv;
DROP VIEW IF EXISTS product_daily_mv;
DROP VIEW IF EXISTS search_daily_mv;

CREATE TABLE IF NOT EXISTS revenue_hourly
(
    site_id          UInt32,
    channel          LowCardinality(String),
    hour             DateTime('UTC'),
    currency         FixedString(3),
    gross_cents      Int64,
    tax_cents        Int64,
    net_cents        Int64,
    shipping_cents   Int64,
    discount_cents   Int64,
    refund_cents     Int64,
    orders           Int64,
    cancelled_orders Int64,
    returning_orders Int64,
    agent_orders     Int64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, channel, hour, currency)
SETTINGS non_replicated_deduplication_window = 10000;

CREATE TABLE IF NOT EXISTS product_hourly
(
    site_id            UInt32,
    channel            LowCardinality(String),
    hour               DateTime('UTC'),
    sku                String CODEC(ZSTD(1)),
    views              UInt64,
    out_of_stock_views UInt64,
    impressions        UInt64,
    selects            UInt64,
    add_to_carts       UInt64,
    removals           UInt64,
    checkouts          UInt64,
    purchases          UInt64,
    units              Int64,
    revenue_cents      Int64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, channel, hour, sku)
SETTINGS non_replicated_deduplication_window = 10000;

-- Reports show a query's text only once sessions reach 2 on a day (k-anonymity).
CREATE TABLE IF NOT EXISTS search_hourly
(
    site_id      UInt32,
    channel      LowCardinality(String),
    hour         DateTime('UTC'),
    search_query String CODEC(ZSTD(1)),
    searches     SimpleAggregateFunction(sum, UInt64),
    zero_results SimpleAggregateFunction(sum, UInt64),
    sessions     AggregateFunction(uniq, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, channel, hour, search_query)
SETTINGS non_replicated_deduplication_window = 10000;

-- Emptied first so a run that failed halfway can simply run again.
TRUNCATE TABLE revenue_hourly;
TRUNCATE TABLE product_hourly;
TRUNCATE TABLE search_hourly;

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
    toInt64(countIf(kind = 'order')) AS orders,
    toInt64(countIf(kind = 'cancellation')) AS cancelled_orders,
    toInt64(countIf(kind = 'order' AND returning = 1)) AS returning_orders,
    toInt64(countIf(kind = 'order' AND surface = 'agent')) AS agent_orders
FROM order_ledger
GROUP BY site_id, channel, hour, currency;

-- Single-product events carry sku; cart, checkout and order events carry
-- their lines. Both unfold into one row per product.
CREATE MATERIALIZED VIEW IF NOT EXISTS product_hourly_mv TO product_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    line.1 AS sku,
    countIf(event_name = 'product_view') AS views,
    countIf(event_name = 'product_view' AND stock = 'out_of_stock') AS out_of_stock_views,
    countIf(event_name = 'list_view') AS impressions,
    countIf(event_name = 'product_select') AS selects,
    countIf(event_name = 'add_to_cart') AS add_to_carts,
    countIf(event_name = 'remove_from_cart') AS removals,
    countIf(event_name = 'begin_checkout') AS checkouts,
    countIf(event_name = 'purchase') AS purchases,
    sumIf(toInt64(line.2), event_name = 'purchase') AS units,
    sumIf(toInt64(line.2) * line.3, event_name = 'purchase') AS revenue_cents
FROM events
ARRAY JOIN arrayZip(
    if(empty(line_skus), [events.sku], line_skus),
    if(empty(line_skus), [events.quantity], line_quantities),
    if(empty(line_skus), [events.price_cents], line_prices)
) AS line
WHERE line.1 != ''
  AND event_name IN ('product_view', 'list_view', 'product_select', 'add_to_cart', 'remove_from_cart', 'begin_checkout', 'purchase')
GROUP BY site_id, channel, hour, sku;

CREATE MATERIALIZED VIEW IF NOT EXISTS search_hourly_mv TO search_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    search_query,
    toUInt64(count()) AS searches,
    toUInt64(countIf(search_results = 0)) AS zero_results,
    uniqState(session_id) AS sessions
FROM events
WHERE event_name = 'search' AND search_query != ''
GROUP BY site_id, channel, hour, search_query;

-- The backfill repeats each view's query; ClickHouse cannot replay a view.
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
    toInt64(countIf(kind = 'order')) AS orders,
    toInt64(countIf(kind = 'cancellation')) AS cancelled_orders,
    toInt64(countIf(kind = 'order' AND returning = 1)) AS returning_orders,
    toInt64(countIf(kind = 'order' AND surface = 'agent')) AS agent_orders
FROM order_ledger
GROUP BY site_id, channel, hour, currency;

INSERT INTO product_hourly
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    line.1 AS sku,
    countIf(event_name = 'product_view') AS views,
    countIf(event_name = 'product_view' AND stock = 'out_of_stock') AS out_of_stock_views,
    countIf(event_name = 'list_view') AS impressions,
    countIf(event_name = 'product_select') AS selects,
    countIf(event_name = 'add_to_cart') AS add_to_carts,
    countIf(event_name = 'remove_from_cart') AS removals,
    countIf(event_name = 'begin_checkout') AS checkouts,
    countIf(event_name = 'purchase') AS purchases,
    sumIf(toInt64(line.2), event_name = 'purchase') AS units,
    sumIf(toInt64(line.2) * line.3, event_name = 'purchase') AS revenue_cents
FROM events
ARRAY JOIN arrayZip(
    if(empty(line_skus), [events.sku], line_skus),
    if(empty(line_skus), [events.quantity], line_quantities),
    if(empty(line_skus), [events.price_cents], line_prices)
) AS line
WHERE line.1 != ''
  AND event_name IN ('product_view', 'list_view', 'product_select', 'add_to_cart', 'remove_from_cart', 'begin_checkout', 'purchase')
GROUP BY site_id, channel, hour, sku;

INSERT INTO search_hourly
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    search_query,
    toUInt64(count()) AS searches,
    toUInt64(countIf(search_results = 0)) AS zero_results,
    uniqState(session_id) AS sessions
FROM events
WHERE event_name = 'search' AND search_query != ''
GROUP BY site_id, channel, hour, search_query;

DROP TABLE IF EXISTS revenue_daily;
DROP TABLE IF EXISTS product_daily;
DROP TABLE IF EXISTS search_daily;
