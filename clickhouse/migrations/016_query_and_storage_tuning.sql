-- Tune storage layout and materialized views for fast reads on small hardware:
--
--   1. Drop unused channel_daily rollup (high-cardinality key + uniqState on
--      every event, superseded by acquisition_hourly).
--   2. Reorder events to (site_id, toStartOfTenMinutes(timestamp), event_name,
--      timestamp, session_id) so Live/Activity reads prune to 10-minute blocks
--      instead of scanning a full day, and Delta compression on timestamp works.
--   3. Put hour/day immediately after site_id in every time-series rollup so
--      period queries without a channel filter hit one contiguous key range.
--   4. Consolidate cart_touch, cart_audience and cart_buyer into one cart_state
--      table (one MV, one primary index, a third of the merge work, columnar
--      pruning keeps each report's read narrow).
--   5. Track product_views/out_of_stock_views in site_hourly (so Stock never
--      scans product_hourly) and consented_purchase_visits in visit_hourly +
--      consented_purchases (so Journeys never full-scans consented_visits).
--   6. Filter zero-contribution rows before grouping in visit/consented rollups
--      and filter before ARRAY JOIN in product_hourly and checkout_hourly.
--
-- Stop `ingest` and `serve` while this runs so no batch lands mid-swap.

-- Drop all views before rebuilding target tables.
DROP VIEW IF EXISTS channel_daily_mv;
DROP VIEW IF EXISTS site_hourly_mv;
DROP VIEW IF EXISTS revenue_hourly_mv;
DROP VIEW IF EXISTS product_hourly_mv;
DROP VIEW IF EXISTS search_hourly_mv;
DROP VIEW IF EXISTS visit_hourly_mv;
DROP VIEW IF EXISTS vitals_hourly_mv;
DROP VIEW IF EXISTS vitals_page_daily_mv;
DROP VIEW IF EXISTS uptime_hourly_mv;
DROP VIEW IF EXISTS acquisition_hourly_mv;
DROP VIEW IF EXISTS landing_hourly_mv;
DROP VIEW IF EXISTS page_hourly_mv;
DROP VIEW IF EXISTS outbound_hourly_mv;
DROP VIEW IF EXISTS custom_event_hourly_mv;
DROP VIEW IF EXISTS checkout_hourly_mv;
DROP VIEW IF EXISTS geo_hourly_mv;
DROP VIEW IF EXISTS city_hourly_mv;
DROP VIEW IF EXISTS tech_hourly_mv;
DROP VIEW IF EXISTS cart_touch_mv;
DROP VIEW IF EXISTS cart_audience_mv;
DROP VIEW IF EXISTS cart_buyer_mv;
DROP VIEW IF EXISTS cart_checkout_mv;
DROP VIEW IF EXISTS consented_visits_mv;

DROP TABLE IF EXISTS channel_daily;

-- 1. Rebuild events with 10-minute time bucketing before event_name and
--    timestamp before session_id.
CREATE TABLE IF NOT EXISTS events_v2
(
    site_id          UInt32,
    channel          LowCardinality(String),
    timestamp        DateTime64(0, 'UTC') CODEC(Delta, ZSTD(1)),
    event_name       LowCardinality(String),
    session_id       UInt64,
    visit_start      DateTime64(0, 'UTC') CODEC(Delta, ZSTD(1)),
    visit_firsts     UInt16,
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
    stock            Enum8('unknown' = 0, 'in_stock' = 1, 'out_of_stock' = 2),
    price_cents      Int32,
    value_cents      Int64,
    discount_cents   Int32,
    shipping_cents   Int32,
    tax_cents        Int32,
    quantity         Int16,
    currency         FixedString(3),
    coupon_code      LowCardinality(String),
    checkout_step    LowCardinality(String),
    shipping_method  LowCardinality(String),
    payment_method   LowCardinality(String),
    express_checkout UInt8,
    resumed_cart     UInt8,
    line_skus        Array(String) CODEC(ZSTD(1)),
    line_variants    Array(LowCardinality(String)),
    line_quantities  Array(Int16),
    line_prices      Array(Int32),

    country          FixedString(2),
    region           LowCardinality(String),
    city             LowCardinality(String),
    asn              UInt32,
    as_org           LowCardinality(String),
    device           Enum8('unknown' = 0, 'desktop' = 1, 'mobile' = 2, 'tablet' = 3),
    os               LowCardinality(String),
    os_version       LowCardinality(String),
    browser          LowCardinality(String),
    browser_version  LowCardinality(String),
    language         LowCardinality(String),

    utm_source       LowCardinality(String),
    utm_medium       LowCardinality(String),
    utm_campaign     LowCardinality(String),
    utm_content      LowCardinality(String),
    utm_term         String CODEC(ZSTD(1)),
    referrer_domain  LowCardinality(String),
    acquisition      LowCardinality(String),
    click_id         LowCardinality(String),
    landing_path     String CODEC(ZSTD(1)),

    search_query     String CODEC(ZSTD(1)),
    search_results   UInt16,
    search_query_id  String CODEC(ZSTD(1)),

    vitals_mask      UInt8,
    ttfb_ms          UInt16,
    lcp_ms           UInt16,
    inp_ms           UInt16,
    cls_milli        UInt16,
    rtt_ms           UInt16,
    engaged_ms       UInt32,
    scroll_depth     UInt8,

    props            Map(LowCardinality(String), String) CODEC(ZSTD(1))
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(timestamp)
ORDER BY (site_id, toStartOfTenMinutes(timestamp), event_name, timestamp, session_id)
TTL toDateTime(timestamp) + INTERVAL 90 DAY DELETE
SETTINGS ttl_only_drop_parts = 1, non_replicated_deduplication_window = 10000;

-- Small insert blocks keep the copy inside the low-memory profile: with the
-- defaults it needs well over the 1 GB a query may use on a 4 GB VPS.
INSERT INTO events_v2 SELECT * FROM events
SETTINGS max_threads = 1, max_insert_threads = 1, max_block_size = 16384,
         min_insert_block_size_rows = 262144, min_insert_block_size_bytes = 33554432;
DROP TABLE events;
RENAME TABLE events_v2 TO events;

-- 2. site_hourly: hour before channel, plus product_views and out_of_stock_views.
CREATE TABLE IF NOT EXISTS site_hourly_v2
(
    site_id            UInt32,
    channel            LowCardinality(String),
    hour               DateTime('UTC'),
    visitors           AggregateFunction(uniq, UInt64),
    consented_visitors AggregateFunction(uniq, UInt64),
    converted_visitors AggregateFunction(uniq, UInt64),
    pageviews          SimpleAggregateFunction(sum, UInt64),
    events             SimpleAggregateFunction(sum, UInt64),
    consented_events   SimpleAggregateFunction(sum, UInt64),
    product_views      SimpleAggregateFunction(sum, UInt64),
    out_of_stock_views SimpleAggregateFunction(sum, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, hour, channel)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO site_hourly_v2 (site_id, channel, hour, visitors, consented_visitors, converted_visitors, pageviews, events, consented_events)
SELECT site_id, channel, hour, visitors, consented_visitors, converted_visitors, pageviews, events, consented_events
FROM site_hourly;

INSERT INTO site_hourly_v2 (site_id, channel, hour, product_views, out_of_stock_views)
SELECT site_id, channel, hour, sum(views), sum(out_of_stock_views)
FROM product_hourly
GROUP BY site_id, channel, hour;

DROP TABLE site_hourly;
RENAME TABLE site_hourly_v2 TO site_hourly;

-- 3. revenue_hourly: hour before channel.
CREATE TABLE IF NOT EXISTS revenue_hourly_v2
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
    returns_cents    Int64,
    orders           Int64,
    canceled_orders  Int64,
    returning_orders Int64,
    agent_orders     Int64,
    unitemized       Int64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, hour, currency, channel)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO revenue_hourly_v2 SELECT * FROM revenue_hourly;
DROP TABLE revenue_hourly;
RENAME TABLE revenue_hourly_v2 TO revenue_hourly;

-- 4. product_hourly: hour before channel.
CREATE TABLE IF NOT EXISTS product_hourly_v2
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
ORDER BY (site_id, hour, sku, channel)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO product_hourly_v2 SELECT * FROM product_hourly;
DROP TABLE product_hourly;
RENAME TABLE product_hourly_v2 TO product_hourly;

-- 5. search_hourly: hour before channel.
CREATE TABLE IF NOT EXISTS search_hourly_v2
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
ORDER BY (site_id, hour, search_query, channel)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO search_hourly_v2 SELECT * FROM search_hourly;
DROP TABLE search_hourly;
RENAME TABLE search_hourly_v2 TO search_hourly;

-- 6. visit_hourly: hour before channel, plus consented_purchase_visits for Journeys.
CREATE TABLE IF NOT EXISTS visit_hourly_v2
(
    site_id                   UInt32,
    channel                   LowCardinality(String),
    hour                      DateTime('UTC'),
    device                    Enum8('unknown' = 0, 'desktop' = 1, 'mobile' = 2, 'tablet' = 3),
    surface                   Enum8('storefront' = 0, 'agent' = 1),
    visits                    UInt64,
    paged_visits              UInt64,
    multi_page_visits         UInt64,
    pageviews                 UInt64,
    engaged_ms                UInt64,
    product_visits            UInt64,
    cart_visits               UInt64,
    checkout_visits           UInt64,
    purchase_visits           UInt64,
    consented_purchase_visits UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, hour, device, surface, channel)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO visit_hourly_v2 (site_id, channel, hour, device, surface, visits, paged_visits, multi_page_visits, pageviews, engaged_ms, product_visits, cart_visits, checkout_visits, purchase_visits)
SELECT site_id, channel, hour, device, surface, visits, paged_visits, multi_page_visits, pageviews, engaged_ms, product_visits, cart_visits, checkout_visits, purchase_visits
FROM visit_hourly;

INSERT INTO visit_hourly_v2 (site_id, channel, hour, device, surface, consented_purchase_visits)
SELECT site_id, channel, toStartOfHour(visit_start) AS hour, device, surface, count()
FROM events
WHERE visitor_id != 0 AND visit_start > 0 AND bitTest(visit_firsts, 6)
GROUP BY site_id, channel, hour, device, surface;

DROP TABLE visit_hourly;
RENAME TABLE visit_hourly_v2 TO visit_hourly;

-- 7. vitals_hourly & vitals_page_daily: hour/day before channel.
CREATE TABLE IF NOT EXISTS vitals_hourly_v2
(
    site_id                 UInt32,
    channel                 LowCardinality(String),
    hour                    DateTime('UTC'),
    device                  Enum8('unknown' = 0, 'desktop' = 1, 'mobile' = 2, 'tablet' = 3),
    ttfb_quantiles          AggregateFunction(quantilesTDigest(0.5, 0.75, 0.95), UInt16),
    lcp_quantiles           AggregateFunction(quantilesTDigest(0.5, 0.75, 0.95), UInt16),
    inp_quantiles           AggregateFunction(quantilesTDigest(0.5, 0.75, 0.95), UInt16),
    cls_quantiles           AggregateFunction(quantilesTDigest(0.5, 0.75, 0.95), UInt16),
    ttfb_good               SimpleAggregateFunction(sum, UInt64),
    ttfb_needs_improvement  SimpleAggregateFunction(sum, UInt64),
    ttfb_poor               SimpleAggregateFunction(sum, UInt64),
    lcp_good                SimpleAggregateFunction(sum, UInt64),
    lcp_needs_improvement   SimpleAggregateFunction(sum, UInt64),
    lcp_poor                SimpleAggregateFunction(sum, UInt64),
    inp_good                SimpleAggregateFunction(sum, UInt64),
    inp_needs_improvement   SimpleAggregateFunction(sum, UInt64),
    inp_poor                SimpleAggregateFunction(sum, UInt64),
    cls_good                SimpleAggregateFunction(sum, UInt64),
    cls_needs_improvement   SimpleAggregateFunction(sum, UInt64),
    cls_poor                SimpleAggregateFunction(sum, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, hour, device, channel)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO vitals_hourly_v2 SELECT * FROM vitals_hourly;
DROP TABLE vitals_hourly;
RENAME TABLE vitals_hourly_v2 TO vitals_hourly;

CREATE TABLE IF NOT EXISTS vitals_page_daily_v2
(
    site_id       UInt32,
    channel       LowCardinality(String),
    day           Date,
    device        Enum8('unknown' = 0, 'desktop' = 1, 'mobile' = 2, 'tablet' = 3),
    path          String CODEC(ZSTD(1)),
    ttfb_p75      AggregateFunction(quantileTDigest(0.75), UInt16),
    lcp_p75       AggregateFunction(quantileTDigest(0.75), UInt16),
    inp_p75       AggregateFunction(quantileTDigest(0.75), UInt16),
    ttfb_samples  SimpleAggregateFunction(sum, UInt64),
    lcp_samples   SimpleAggregateFunction(sum, UInt64),
    inp_samples   SimpleAggregateFunction(sum, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (site_id, day, device, channel, path)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO vitals_page_daily_v2 SELECT * FROM vitals_page_daily;
DROP TABLE vitals_page_daily;
RENAME TABLE vitals_page_daily_v2 TO vitals_page_daily;

-- 8. uptime_hourly: hour before monitor_id.
CREATE TABLE IF NOT EXISTS uptime_hourly_v2
(
    site_id            UInt32,
    monitor_id         UInt32,
    hour               DateTime('UTC'),
    checks             SimpleAggregateFunction(sum, UInt64),
    failed             SimpleAggregateFunction(sum, UInt64),
    latency_quantiles  AggregateFunction(quantilesTDigest(0.5, 0.95), UInt16),
    ttfb_quantiles     AggregateFunction(quantilesTDigest(0.5, 0.95), UInt16)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, hour, monitor_id)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO uptime_hourly_v2 SELECT * FROM uptime_hourly;
DROP TABLE uptime_hourly;
RENAME TABLE uptime_hourly_v2 TO uptime_hourly;

-- 9. acquisition_hourly & landing_hourly: hour before channel.
CREATE TABLE IF NOT EXISTS acquisition_hourly_v2
(
    site_id           UInt32,
    channel           LowCardinality(String),
    hour              DateTime('UTC'),
    acquisition       LowCardinality(String),
    utm_source        LowCardinality(String),
    utm_medium        LowCardinality(String),
    utm_campaign      LowCardinality(String),
    click_id          LowCardinality(String),
    referrer_domain   LowCardinality(String),
    device            Enum8('unknown' = 0, 'desktop' = 1, 'mobile' = 2, 'tablet' = 3),
    visits            UInt64,
    paged_visits      UInt64,
    multi_page_visits UInt64,
    pageviews         UInt64,
    engaged_ms        UInt64,
    product_visits    UInt64,
    cart_visits       UInt64,
    checkout_visits   UInt64,
    purchase_visits   UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, hour, acquisition, device, referrer_domain, utm_source, utm_medium, utm_campaign, click_id, channel)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO acquisition_hourly_v2 SELECT * FROM acquisition_hourly;
DROP TABLE acquisition_hourly;
RENAME TABLE acquisition_hourly_v2 TO acquisition_hourly;

CREATE TABLE IF NOT EXISTS landing_hourly_v2
(
    site_id           UInt32,
    channel           LowCardinality(String),
    hour              DateTime('UTC'),
    acquisition       LowCardinality(String),
    device            Enum8('unknown' = 0, 'desktop' = 1, 'mobile' = 2, 'tablet' = 3),
    landing_path      String CODEC(ZSTD(1)),
    visits            UInt64,
    multi_page_visits UInt64,
    pageviews         UInt64,
    engaged_ms        UInt64,
    product_visits    UInt64,
    cart_visits       UInt64,
    checkout_visits   UInt64,
    purchase_visits   UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, hour, acquisition, device, landing_path, channel)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO landing_hourly_v2 SELECT * FROM landing_hourly;
DROP TABLE landing_hourly;
RENAME TABLE landing_hourly_v2 TO landing_hourly;

-- 10. page_hourly, outbound_hourly, custom_event_hourly, checkout_hourly: hour before channel.
CREATE TABLE IF NOT EXISTS page_hourly_v2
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
ORDER BY (site_id, hour, device, path, channel)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO page_hourly_v2 SELECT * FROM page_hourly;
DROP TABLE page_hourly;
RENAME TABLE page_hourly_v2 TO page_hourly;

CREATE TABLE IF NOT EXISTS outbound_hourly_v2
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
ORDER BY (site_id, hour, device, domain, path, channel)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO outbound_hourly_v2 SELECT * FROM outbound_hourly;
DROP TABLE outbound_hourly;
RENAME TABLE outbound_hourly_v2 TO outbound_hourly;

CREATE TABLE IF NOT EXISTS custom_event_hourly_v2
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
ORDER BY (site_id, hour, event_name, device, acquisition, path, channel)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO custom_event_hourly_v2 SELECT * FROM custom_event_hourly;
DROP TABLE custom_event_hourly;
RENAME TABLE custom_event_hourly_v2 TO custom_event_hourly;

CREATE TABLE IF NOT EXISTS checkout_hourly_v2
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
ORDER BY (site_id, hour, kind, reason, channel)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO checkout_hourly_v2 SELECT * FROM checkout_hourly;
DROP TABLE checkout_hourly;
RENAME TABLE checkout_hourly_v2 TO checkout_hourly;

-- 11. geo_hourly, city_hourly, tech_hourly: hour before channel.
CREATE TABLE IF NOT EXISTS geo_hourly_v2
(
    site_id           UInt32,
    channel           LowCardinality(String),
    hour              DateTime('UTC'),
    country           LowCardinality(String),
    language          LowCardinality(String),
    device            Enum8('unknown' = 0, 'desktop' = 1, 'mobile' = 2, 'tablet' = 3),
    visits            UInt64,
    paged_visits      UInt64,
    multi_page_visits UInt64,
    pageviews         UInt64,
    engaged_ms        UInt64,
    product_visits    UInt64,
    cart_visits       UInt64,
    checkout_visits   UInt64,
    purchase_visits   UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, hour, country, language, device, channel)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO geo_hourly_v2 SELECT * FROM geo_hourly;
DROP TABLE geo_hourly;
RENAME TABLE geo_hourly_v2 TO geo_hourly;

CREATE TABLE IF NOT EXISTS city_hourly_v2
(
    site_id           UInt32,
    channel           LowCardinality(String),
    hour              DateTime('UTC'),
    country           LowCardinality(String),
    region            LowCardinality(String),
    city              LowCardinality(String),
    visits            UInt64,
    paged_visits      UInt64,
    multi_page_visits UInt64,
    pageviews         UInt64,
    engaged_ms        UInt64,
    product_visits    UInt64,
    cart_visits       UInt64,
    checkout_visits   UInt64,
    purchase_visits   UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, hour, country, region, city, channel)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO city_hourly_v2 SELECT * FROM city_hourly;
DROP TABLE city_hourly;
RENAME TABLE city_hourly_v2 TO city_hourly;

CREATE TABLE IF NOT EXISTS tech_hourly_v2
(
    site_id           UInt32,
    channel           LowCardinality(String),
    hour              DateTime('UTC'),
    device            Enum8('unknown' = 0, 'desktop' = 1, 'mobile' = 2, 'tablet' = 3),
    os                LowCardinality(String),
    os_version        LowCardinality(String),
    browser           LowCardinality(String),
    browser_version   LowCardinality(String),
    visits            UInt64,
    paged_visits      UInt64,
    multi_page_visits UInt64,
    pageviews         UInt64,
    engaged_ms        UInt64,
    product_visits    UInt64,
    cart_visits       UInt64,
    checkout_visits   UInt64,
    purchase_visits   UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, hour, device, os, browser, os_version, browser_version, channel)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO tech_hourly_v2 SELECT * FROM tech_hourly;
DROP TABLE tech_hourly;
RENAME TABLE tech_hourly_v2 TO tech_hourly;

-- 12. Consolidate cart_touch, cart_audience and cart_buyer into one cart_state
--     table. Separate columns let wide parts prune unused attributes per query
--     while cutting write amplification and primary index overhead by 3x.
CREATE TABLE IF NOT EXISTS cart_state
(
    site_id  UInt32,
    cart_key String CODEC(ZSTD(1)),
    day      Date,
    touch    AggregateFunction(argMax, Tuple(acquisition String, utm_source String, utm_medium String, utm_campaign String, click_id String, referrer_domain String, landing_path String, device String), DateTime64(0, 'UTC')),
    audience AggregateFunction(argMax, Tuple(country String, region String, city String, language String, device String, os String, os_version String, browser String, browser_version String), DateTime64(0, 'UTC')),
    visitor  SimpleAggregateFunction(max, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (site_id, cart_key)
SETTINGS non_replicated_deduplication_window = 10000;

INSERT INTO cart_state (site_id, cart_key, day, touch)
SELECT site_id, cart_key, day, touch FROM cart_touch;

INSERT INTO cart_state (site_id, cart_key, day, audience)
SELECT site_id, cart_key, day, audience FROM cart_audience;

INSERT INTO cart_state (site_id, cart_key, day, visitor)
SELECT site_id, cart_key, day, visitor FROM cart_buyer;

DROP TABLE IF EXISTS cart_touch;
DROP TABLE IF EXISTS cart_audience;
DROP TABLE IF EXISTS cart_buyer;

-- 13. Add a minmax skipping index on cart_checkout.began so time-ordered cart
--     keys skip granules outside the requested checkout window.
ALTER TABLE cart_checkout ADD INDEX IF NOT EXISTS idx_began began TYPE minmax GRANULARITY 4;
ALTER TABLE cart_checkout MATERIALIZE INDEX idx_began SETTINGS mutations_sync = 2;

-- 14. Tiny time-ordered index of consented buyers so Journeys finds a period's
--     buyers in O(log N) instead of full-scanning consented_visits.
CREATE TABLE IF NOT EXISTS consented_purchases
(
    site_id    UInt32,
    hour       DateTime('UTC'),
    visitor_id UInt64
)
ENGINE = ReplacingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, hour, visitor_id)
TTL hour + INTERVAL 400 DAY DELETE
SETTINGS ttl_only_drop_parts = 1, non_replicated_deduplication_window = 10000;

INSERT INTO consented_purchases
SELECT site_id, hour, visitor_id
FROM consented_visits
WHERE purchase_visits > 0
GROUP BY site_id, hour, visitor_id;

-- Recreate all Materialized Views with pre-aggregation / pre-ARRAY-JOIN filters.

CREATE MATERIALIZED VIEW IF NOT EXISTS site_hourly_mv TO site_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    uniqState(session_id) AS visitors,
    uniqStateIf(session_id, consent_level = 'full') AS consented_visitors,
    uniqStateIf(session_id, event_name = 'purchase') AS converted_visitors,
    toUInt64(countIf(event_name = 'page_view')) AS pageviews,
    toUInt64(count()) AS events,
    toUInt64(countIf(consent_level = 'full')) AS consented_events,
    toUInt64(sumIf(if(empty(line_skus), toUInt64(sku != ''), toUInt64(arrayCount(x -> x != '', line_skus))), event_name = 'product_view')) AS product_views,
    toUInt64(sumIf(if(empty(line_skus), toUInt64(sku != ''), toUInt64(arrayCount(x -> x != '', line_skus))), event_name = 'product_view' AND stock = 'out_of_stock')) AS out_of_stock_views
FROM events
GROUP BY site_id, channel, hour;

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
WHERE event_name IN ('product_view', 'list_view', 'product_select', 'add_to_cart', 'remove_from_cart', 'begin_checkout', 'purchase')
  AND (events.sku != '' OR NOT empty(line_skus))
  AND line.1 != ''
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

CREATE MATERIALIZED VIEW IF NOT EXISTS visit_hourly_mv TO visit_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(visit_start) AS hour,
    device,
    surface,
    countIf(bitTest(visit_firsts, 0)) AS visits,
    countIf(bitTest(visit_firsts, 1)) AS paged_visits,
    countIf(bitTest(visit_firsts, 2)) AS multi_page_visits,
    countIf(event_name = 'page_view') AS pageviews,
    sum(engaged_ms) AS engaged_ms,
    countIf(bitTest(visit_firsts, 3)) AS product_visits,
    countIf(bitTest(visit_firsts, 4)) AS cart_visits,
    countIf(bitTest(visit_firsts, 5)) AS checkout_visits,
    countIf(bitTest(visit_firsts, 6)) AS purchase_visits,
    countIf(bitTest(visit_firsts, 6) AND visitor_id != 0) AS consented_purchase_visits
FROM events
WHERE visit_start > 0
  AND (visit_firsts > 0 OR event_name = 'page_view' OR events.engaged_ms > 0)
GROUP BY site_id, channel, hour, device, surface;

CREATE MATERIALIZED VIEW IF NOT EXISTS vitals_hourly_mv TO vitals_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    device,
    quantilesTDigestStateIf(0.5, 0.75, 0.95)(ttfb_ms, bitTest(vitals_mask, 0)) AS ttfb_quantiles,
    quantilesTDigestStateIf(0.5, 0.75, 0.95)(lcp_ms, bitTest(vitals_mask, 1)) AS lcp_quantiles,
    quantilesTDigestStateIf(0.5, 0.75, 0.95)(inp_ms, bitTest(vitals_mask, 2)) AS inp_quantiles,
    quantilesTDigestStateIf(0.5, 0.75, 0.95)(cls_milli, bitTest(vitals_mask, 3)) AS cls_quantiles,
    countIf(bitTest(vitals_mask, 0) AND ttfb_ms <= 800) AS ttfb_good,
    countIf(bitTest(vitals_mask, 0) AND ttfb_ms > 800 AND ttfb_ms <= 1800) AS ttfb_needs_improvement,
    countIf(bitTest(vitals_mask, 0) AND ttfb_ms > 1800) AS ttfb_poor,
    countIf(bitTest(vitals_mask, 1) AND lcp_ms <= 2500) AS lcp_good,
    countIf(bitTest(vitals_mask, 1) AND lcp_ms > 2500 AND lcp_ms <= 4000) AS lcp_needs_improvement,
    countIf(bitTest(vitals_mask, 1) AND lcp_ms > 4000) AS lcp_poor,
    countIf(bitTest(vitals_mask, 2) AND inp_ms <= 200) AS inp_good,
    countIf(bitTest(vitals_mask, 2) AND inp_ms > 200 AND inp_ms <= 500) AS inp_needs_improvement,
    countIf(bitTest(vitals_mask, 2) AND inp_ms > 500) AS inp_poor,
    countIf(bitTest(vitals_mask, 3) AND cls_milli <= 100) AS cls_good,
    countIf(bitTest(vitals_mask, 3) AND cls_milli > 100 AND cls_milli <= 250) AS cls_needs_improvement,
    countIf(bitTest(vitals_mask, 3) AND cls_milli > 250) AS cls_poor
FROM events
WHERE vitals_mask > 0
GROUP BY site_id, channel, hour, device;

CREATE MATERIALIZED VIEW IF NOT EXISTS vitals_page_daily_mv TO vitals_page_daily AS
SELECT
    site_id,
    channel,
    toDate(timestamp) AS day,
    device,
    path,
    quantileTDigestStateIf(0.75)(ttfb_ms, bitTest(vitals_mask, 0)) AS ttfb_p75,
    quantileTDigestStateIf(0.75)(lcp_ms, bitTest(vitals_mask, 1)) AS lcp_p75,
    quantileTDigestStateIf(0.75)(inp_ms, bitTest(vitals_mask, 2)) AS inp_p75,
    countIf(bitTest(vitals_mask, 0)) AS ttfb_samples,
    countIf(bitTest(vitals_mask, 1)) AS lcp_samples,
    countIf(bitTest(vitals_mask, 2)) AS inp_samples
FROM events
WHERE bitAnd(vitals_mask, 7) > 0
GROUP BY site_id, channel, day, device, path;

CREATE MATERIALIZED VIEW IF NOT EXISTS uptime_hourly_mv TO uptime_hourly AS
SELECT
    site_id,
    monitor_id,
    toStartOfHour(checked_at) AS hour,
    countIf(retried = 0) AS checks,
    countIf(retried = 0 AND ok = 0) AS failed,
    quantilesTDigestStateIf(0.5, 0.95)(total_ms, ok = 1) AS latency_quantiles,
    quantilesTDigestStateIf(0.5, 0.95)(ttfb_ms, ok = 1) AS ttfb_quantiles
FROM uptime_checks
GROUP BY site_id, monitor_id, hour;

CREATE MATERIALIZED VIEW IF NOT EXISTS acquisition_hourly_mv TO acquisition_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(visit_start) AS hour,
    acquisition,
    utm_source,
    utm_medium,
    utm_campaign,
    click_id,
    referrer_domain,
    device,
    countIf(bitTest(visit_firsts, 0)) AS visits,
    countIf(bitTest(visit_firsts, 1)) AS paged_visits,
    countIf(bitTest(visit_firsts, 2)) AS multi_page_visits,
    countIf(event_name = 'page_view') AS pageviews,
    sum(engaged_ms) AS engaged_ms,
    countIf(bitTest(visit_firsts, 3)) AS product_visits,
    countIf(bitTest(visit_firsts, 4)) AS cart_visits,
    countIf(bitTest(visit_firsts, 5)) AS checkout_visits,
    countIf(bitTest(visit_firsts, 6)) AS purchase_visits
FROM events
WHERE visit_start > 0
  AND (visit_firsts > 0 OR event_name = 'page_view' OR events.engaged_ms > 0)
GROUP BY site_id, channel, hour, acquisition, utm_source, utm_medium, utm_campaign, click_id, referrer_domain, device;

CREATE MATERIALIZED VIEW IF NOT EXISTS landing_hourly_mv TO landing_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(visit_start) AS hour,
    acquisition,
    device,
    landing_path,
    countIf(bitTest(visit_firsts, 1)) AS visits,
    countIf(bitTest(visit_firsts, 2)) AS multi_page_visits,
    countIf(event_name = 'page_view') AS pageviews,
    sum(engaged_ms) AS engaged_ms,
    countIf(bitTest(visit_firsts, 3)) AS product_visits,
    countIf(bitTest(visit_firsts, 4)) AS cart_visits,
    countIf(bitTest(visit_firsts, 5)) AS checkout_visits,
    countIf(bitTest(visit_firsts, 6)) AS purchase_visits
FROM events
WHERE visit_start > 0 AND landing_path != ''
  AND (bitAnd(visit_firsts, 126) > 0 OR event_name = 'page_view' OR events.engaged_ms > 0)
GROUP BY site_id, channel, hour, acquisition, device, landing_path;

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
   OR (event_name = 'ui_rejected' AND startsWith(props['scope'], 'checkout'))
GROUP BY site_id, channel, hour, kind, reason;

CREATE MATERIALIZED VIEW IF NOT EXISTS geo_hourly_mv TO geo_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(visit_start) AS hour,
    toString(country) AS country,
    language,
    device,
    countIf(bitTest(visit_firsts, 0)) AS visits,
    countIf(bitTest(visit_firsts, 1)) AS paged_visits,
    countIf(bitTest(visit_firsts, 2)) AS multi_page_visits,
    countIf(event_name = 'page_view') AS pageviews,
    sum(engaged_ms) AS engaged_ms,
    countIf(bitTest(visit_firsts, 3)) AS product_visits,
    countIf(bitTest(visit_firsts, 4)) AS cart_visits,
    countIf(bitTest(visit_firsts, 5)) AS checkout_visits,
    countIf(bitTest(visit_firsts, 6)) AS purchase_visits
FROM events
WHERE visit_start > 0
  AND (visit_firsts > 0 OR event_name = 'page_view' OR events.engaged_ms > 0)
GROUP BY site_id, channel, hour, country, language, device;

CREATE MATERIALIZED VIEW IF NOT EXISTS city_hourly_mv TO city_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(visit_start) AS hour,
    toString(country) AS country,
    region,
    city,
    countIf(bitTest(visit_firsts, 0)) AS visits,
    countIf(bitTest(visit_firsts, 1)) AS paged_visits,
    countIf(bitTest(visit_firsts, 2)) AS multi_page_visits,
    countIf(event_name = 'page_view') AS pageviews,
    sum(engaged_ms) AS engaged_ms,
    countIf(bitTest(visit_firsts, 3)) AS product_visits,
    countIf(bitTest(visit_firsts, 4)) AS cart_visits,
    countIf(bitTest(visit_firsts, 5)) AS checkout_visits,
    countIf(bitTest(visit_firsts, 6)) AS purchase_visits
FROM events
WHERE visit_start > 0
  AND (visit_firsts > 0 OR event_name = 'page_view' OR events.engaged_ms > 0)
GROUP BY site_id, channel, hour, country, region, city;

CREATE MATERIALIZED VIEW IF NOT EXISTS tech_hourly_mv TO tech_hourly AS
SELECT
    site_id,
    channel,
    toStartOfHour(visit_start) AS hour,
    device,
    os,
    os_version,
    browser,
    browser_version,
    countIf(bitTest(visit_firsts, 0)) AS visits,
    countIf(bitTest(visit_firsts, 1)) AS paged_visits,
    countIf(bitTest(visit_firsts, 2)) AS multi_page_visits,
    countIf(event_name = 'page_view') AS pageviews,
    sum(engaged_ms) AS engaged_ms,
    countIf(bitTest(visit_firsts, 3)) AS product_visits,
    countIf(bitTest(visit_firsts, 4)) AS cart_visits,
    countIf(bitTest(visit_firsts, 5)) AS checkout_visits,
    countIf(bitTest(visit_firsts, 6)) AS purchase_visits
FROM events
WHERE visit_start > 0
  AND (visit_firsts > 0 OR event_name = 'page_view' OR events.engaged_ms > 0)
GROUP BY site_id, channel, hour, device, os, os_version, browser, browser_version;

CREATE MATERIALIZED VIEW IF NOT EXISTS cart_state_mv TO cart_state AS
SELECT
    site_id,
    cart_key,
    toDate(timestamp) AS day,
    argMaxState(
        CAST(
            tuple(acquisition, utm_source, utm_medium, utm_campaign, click_id, referrer_domain, landing_path, toString(device)),
            'Tuple(acquisition String, utm_source String, utm_medium String, utm_campaign String, click_id String, referrer_domain String, landing_path String, device String)'
        ),
        timestamp
    ) AS touch,
    argMaxState(
        CAST(
            tuple(toString(country), region, city, language, toString(device), os, os_version, browser, browser_version),
            'Tuple(country String, region String, city String, language String, device String, os String, os_version String, browser String, browser_version String)'
        ),
        timestamp
    ) AS audience,
    max(visitor_id) AS visitor
FROM events
WHERE cart_key != ''
GROUP BY site_id, cart_key, day;

CREATE MATERIALIZED VIEW IF NOT EXISTS cart_checkout_mv TO cart_checkout AS
WITH splitByChar(',', props['regions']) AS regions, props['outcome'] AS outcome
SELECT
    site_id,
    cart_key,
    toDate(timestamp) AS day,
    min(timestamp) AS began,
    groupBitOr(toUInt16(
          if(event_name IN ('checkout_step', 'checkout_step_complete')
              AND (checkout_step = 'address' OR has(regions, 'address')), 1, 0)
        + if(event_name = 'shipping_select' OR event_name IN ('checkout_step', 'checkout_step_complete')
              AND (checkout_step = 'shipping' OR has(regions, 'shipping')), 2, 0)
        + if(event_name IN ('payment_select', 'payment_failed') OR event_name IN ('checkout_step', 'checkout_step_complete')
              AND (checkout_step = 'payment' OR has(regions, 'payment')), 4, 0)
        + if(event_name = 'order_requested', 8, 0)
        + if(event_name = 'purchase', 16, 0)
        + if(event_name = 'payment_failed' AND outcome != 'canceled', 32, 0)
        + if(event_name = 'payment_failed' AND outcome = 'canceled', 64, 0)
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

CREATE MATERIALIZED VIEW IF NOT EXISTS consented_visits_mv TO consented_visits AS
SELECT
    site_id,
    visitor_id,
    toStartOfHour(visit_start) AS hour,
    countIf(bitTest(visit_firsts, 0)) AS visits,
    countIf(bitTest(visit_firsts, 6)) AS purchase_visits
FROM events
WHERE visitor_id != 0 AND visit_start > 0 AND bitAnd(visit_firsts, 65) > 0
GROUP BY site_id, visitor_id, hour;

CREATE MATERIALIZED VIEW IF NOT EXISTS consented_purchases_mv TO consented_purchases AS
SELECT
    site_id,
    toStartOfHour(visit_start) AS hour,
    visitor_id
FROM events
WHERE visitor_id != 0 AND visit_start > 0 AND bitTest(visit_firsts, 6)
GROUP BY site_id, hour, visitor_id;
