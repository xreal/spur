-- Raw browser events. Typed columns keep a row near 30-60 bytes on disk;
-- an empty props map costs almost nothing.
CREATE TABLE IF NOT EXISTS events
(
    site_id          UInt32,
    channel          LowCardinality(String),
    timestamp        DateTime64(0, 'UTC') CODEC(Delta, ZSTD(1)),
    event_name       LowCardinality(String),
    session_id       UInt64,
    visitor_id       UInt64,
    customer_hash    UInt64,
    consent_level    Enum8('anonymous' = 0, 'full' = 1),
    surface          Enum8('storefront' = 0, 'agent' = 1),
    cart_key         String CODEC(ZSTD(1)),
    path             String CODEC(ZSTD(1)),

    sku              String CODEC(ZSTD(1)),
    variant          LowCardinality(String),
    category         LowCardinality(String),
    brand            LowCardinality(String),
    in_stock         UInt8,
    price_cents      Int32,
    discount_cents   Int32,
    shipping_cents   Int32,
    quantity         Int16,
    currency         FixedString(3),
    coupon_code      LowCardinality(String),
    checkout_step    LowCardinality(String),
    payment_method   LowCardinality(String),
    express_checkout UInt8,
    resumed_cart     UInt8,

    country          FixedString(2),
    device           Enum8('unknown' = 0, 'desktop' = 1, 'mobile' = 2, 'tablet' = 3),
    os               LowCardinality(String),
    browser          LowCardinality(String),

    utm_source       LowCardinality(String),
    utm_medium       LowCardinality(String),
    utm_campaign     LowCardinality(String),
    utm_content      LowCardinality(String),
    utm_term         String CODEC(ZSTD(1)),
    referrer_domain  LowCardinality(String),

    search_query     String CODEC(ZSTD(1)),
    search_results   UInt16,
    search_query_id  String CODEC(ZSTD(1)),

    ttfb_ms          UInt16,
    lcp_ms           UInt16,

    props            Map(LowCardinality(String), String) CODEC(ZSTD(1))
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(timestamp)
ORDER BY (site_id, toDate(timestamp), event_name, session_id, timestamp)
TTL toDateTime(timestamp) + INTERVAL 90 DAY DELETE
SETTINGS ttl_only_drop_parts = 1;

-- Append-only signed financial deltas from deduplicated order webhooks.
-- Never a ReplacingMergeTree: views fire before merges and would count
-- retried deliveries twice.
CREATE TABLE IF NOT EXISTS order_ledger
(
    site_id         UInt32,
    channel         LowCardinality(String),
    occurred_at     DateTime64(0, 'UTC') CODEC(Delta, ZSTD(1)),
    event_id        String,
    order_key       String CODEC(ZSTD(1)),
    kind            Enum8('order' = 0, 'refund' = 1, 'cancellation' = 2),
    customer_hash   UInt64,
    returning       UInt8,
    surface         Enum8('storefront' = 0, 'agent' = 1),
    currency        FixedString(3),
    gross_cents     Int64,
    tax_cents       Int64,
    net_cents       Int64,
    shipping_cents  Int64,
    discount_cents  Int64,
    refund_cents    Int64
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(occurred_at)
ORDER BY (site_id, occurred_at, event_id);

-- Rollups below are tiny and kept forever for year-over-year comparisons.

CREATE TABLE IF NOT EXISTS site_hourly
(
    site_id            UInt32,
    channel            LowCardinality(String),
    hour               DateTime('UTC'),
    visitors           AggregateFunction(uniq, UInt64),
    consented_visitors AggregateFunction(uniq, UInt64),
    pageviews          SimpleAggregateFunction(sum, UInt64),
    events             SimpleAggregateFunction(sum, UInt64),
    consented_events   SimpleAggregateFunction(sum, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, channel, hour);

CREATE MATERIALIZED VIEW IF NOT EXISTS site_hourly_mv TO site_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    uniqState(session_id) AS visitors,
    uniqStateIf(session_id, consent_level = 'full') AS consented_visitors,
    toUInt64(countIf(event_name = 'page_view')) AS pageviews,
    toUInt64(count()) AS events,
    toUInt64(countIf(consent_level = 'full')) AS consented_events
FROM events
GROUP BY site_id, channel, hour;

CREATE TABLE IF NOT EXISTS revenue_daily
(
    site_id          UInt32,
    channel          LowCardinality(String),
    day              Date,
    currency         FixedString(3),
    gross_cents      Int64,
    tax_cents        Int64,
    net_cents        Int64,
    shipping_cents   Int64,
    discount_cents   Int64,
    refund_cents     Int64,
    orders           Int64,
    returning_orders Int64,
    agent_orders     Int64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (site_id, channel, day, currency);

-- A cancellation takes its order back out of the count; a refund does not.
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
    toInt64(countIf(kind = 'order')) - toInt64(countIf(kind = 'cancellation')) AS orders,
    toInt64(countIf(kind = 'order' AND returning = 1)) - toInt64(countIf(kind = 'cancellation' AND returning = 1)) AS returning_orders,
    toInt64(countIf(kind = 'order' AND surface = 'agent')) - toInt64(countIf(kind = 'cancellation' AND surface = 'agent')) AS agent_orders
FROM order_ledger
GROUP BY site_id, channel, day, currency;

CREATE TABLE IF NOT EXISTS product_daily
(
    site_id            UInt32,
    channel            LowCardinality(String),
    day                Date,
    sku                String CODEC(ZSTD(1)),
    views              UInt64,
    out_of_stock_views UInt64,
    add_to_carts       UInt64,
    checkouts          UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (site_id, channel, day, sku);

CREATE MATERIALIZED VIEW IF NOT EXISTS product_daily_mv TO product_daily AS
SELECT
    site_id,
    channel,
    toDate(timestamp) AS day,
    sku,
    countIf(event_name = 'product_view') AS views,
    countIf(event_name = 'product_view' AND in_stock = 0) AS out_of_stock_views,
    countIf(event_name = 'add_to_cart') AS add_to_carts,
    countIf(event_name = 'begin_checkout') AS checkouts
FROM events
WHERE sku != '' AND event_name IN ('product_view', 'add_to_cart', 'begin_checkout')
GROUP BY site_id, channel, day, sku;

CREATE TABLE IF NOT EXISTS channel_daily
(
    site_id         UInt32,
    channel         LowCardinality(String),
    day             Date,
    utm_source      LowCardinality(String),
    utm_medium      LowCardinality(String),
    utm_campaign    LowCardinality(String),
    referrer_domain LowCardinality(String),
    device          Enum8('unknown' = 0, 'desktop' = 1, 'mobile' = 2, 'tablet' = 3),
    country         FixedString(2),
    sessions        AggregateFunction(uniq, UInt64),
    pageviews       SimpleAggregateFunction(sum, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (site_id, channel, day, utm_source, utm_medium, utm_campaign, referrer_domain, device, country);

CREATE MATERIALIZED VIEW IF NOT EXISTS channel_daily_mv TO channel_daily AS
SELECT
    site_id,
    channel,
    toDate(timestamp) AS day,
    utm_source,
    utm_medium,
    utm_campaign,
    referrer_domain,
    device,
    country,
    uniqState(session_id) AS sessions,
    toUInt64(countIf(event_name = 'page_view')) AS pageviews
FROM events
GROUP BY site_id, channel, day, utm_source, utm_medium, utm_campaign, referrer_domain, device, country;

-- Reports show a query's text only once sessions reach 2 (k-anonymity).
CREATE TABLE IF NOT EXISTS search_daily
(
    site_id      UInt32,
    channel      LowCardinality(String),
    day          Date,
    search_query String CODEC(ZSTD(1)),
    searches     SimpleAggregateFunction(sum, UInt64),
    zero_results SimpleAggregateFunction(sum, UInt64),
    sessions     AggregateFunction(uniq, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (site_id, channel, day, search_query);

CREATE MATERIALIZED VIEW IF NOT EXISTS search_daily_mv TO search_daily AS
SELECT
    site_id,
    channel,
    toDate(timestamp) AS day,
    search_query,
    toUInt64(count()) AS searches,
    toUInt64(countIf(search_results = 0)) AS zero_results,
    uniqState(session_id) AS sessions
FROM events
WHERE event_name = 'search' AND search_query != ''
GROUP BY site_id, channel, day, search_query;
