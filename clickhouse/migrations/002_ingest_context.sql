-- Phase 1: everything the ingest path learns about an event gets a typed,
-- compact column. Empty values compress to almost nothing, so a rich row
-- still stays inside the 30-60 bytes/event budget.

-- in_stock = 0 could not tell "sold out" from "nobody said", so every view
-- without stock data counted as an out-of-stock view. The product view is
-- rebuilt below on the three-valued replacement.
DROP VIEW IF EXISTS product_daily_mv;

ALTER TABLE events
    DROP COLUMN IF EXISTS in_stock,
    ADD COLUMN IF NOT EXISTS stock Enum8('unknown' = 0, 'in_stock' = 1, 'out_of_stock' = 2) AFTER brand,
    ADD COLUMN IF NOT EXISTS value_cents Int64 AFTER price_cents,
    ADD COLUMN IF NOT EXISTS tax_cents Int32 AFTER shipping_cents,
    ADD COLUMN IF NOT EXISTS shipping_method LowCardinality(String) AFTER checkout_step,
    ADD COLUMN IF NOT EXISTS line_skus Array(String) CODEC(ZSTD(1)) AFTER resumed_cart,
    ADD COLUMN IF NOT EXISTS line_variants Array(LowCardinality(String)) AFTER line_skus,
    ADD COLUMN IF NOT EXISTS line_quantities Array(Int16) AFTER line_variants,
    ADD COLUMN IF NOT EXISTS line_prices Array(Int32) AFTER line_quantities,
    ADD COLUMN IF NOT EXISTS region LowCardinality(String) AFTER country,
    ADD COLUMN IF NOT EXISTS city LowCardinality(String) AFTER region,
    ADD COLUMN IF NOT EXISTS asn UInt32 AFTER city,
    ADD COLUMN IF NOT EXISTS as_org LowCardinality(String) AFTER asn,
    ADD COLUMN IF NOT EXISTS os_version LowCardinality(String) AFTER os,
    ADD COLUMN IF NOT EXISTS browser_version LowCardinality(String) AFTER browser,
    ADD COLUMN IF NOT EXISTS language LowCardinality(String) AFTER browser_version,
    ADD COLUMN IF NOT EXISTS acquisition LowCardinality(String) AFTER referrer_domain,
    ADD COLUMN IF NOT EXISTS click_id LowCardinality(String) AFTER acquisition,
    ADD COLUMN IF NOT EXISTS landing_path String CODEC(ZSTD(1)) AFTER click_id,
    ADD COLUMN IF NOT EXISTS inp_ms UInt16 AFTER lcp_ms,
    ADD COLUMN IF NOT EXISTS cls_milli UInt16 AFTER inp_ms,
    ADD COLUMN IF NOT EXISTS rtt_ms UInt16 AFTER cls_milli,
    ADD COLUMN IF NOT EXISTS engaged_ms UInt32 AFTER rtt_ms,
    ADD COLUMN IF NOT EXISTS scroll_depth UInt8 AFTER engaged_ms;

-- Every ingest batch carries an insert_deduplication_token, so a batch that
-- reached ClickHouse but whose acknowledgement got lost is skipped when the
-- disk WAL replays it. Views still receive the replayed block and check it
-- against their own target table (deduplicate_blocks_in_dependent_materialized_views),
-- so every rollup needs a window too, or a replay double-counts dashboards.
-- The order ledger relies on the same mechanism for webhook retries.
-- Consequence: every insert into these tables must carry a token.
ALTER TABLE events MODIFY SETTING non_replicated_deduplication_window = 10000;
ALTER TABLE order_ledger MODIFY SETTING non_replicated_deduplication_window = 10000;
ALTER TABLE site_hourly MODIFY SETTING non_replicated_deduplication_window = 10000;
ALTER TABLE revenue_daily MODIFY SETTING non_replicated_deduplication_window = 10000;
ALTER TABLE product_daily MODIFY SETTING non_replicated_deduplication_window = 10000;
ALTER TABLE channel_daily MODIFY SETTING non_replicated_deduplication_window = 10000;
ALTER TABLE search_daily MODIFY SETTING non_replicated_deduplication_window = 10000;

ALTER TABLE product_daily
    ADD COLUMN IF NOT EXISTS impressions UInt64 AFTER out_of_stock_views,
    ADD COLUMN IF NOT EXISTS selects UInt64 AFTER impressions,
    ADD COLUMN IF NOT EXISTS removals UInt64 AFTER add_to_carts,
    ADD COLUMN IF NOT EXISTS purchases UInt64 AFTER checkouts,
    ADD COLUMN IF NOT EXISTS units Int64 AFTER purchases,
    ADD COLUMN IF NOT EXISTS revenue_cents Int64 AFTER units;

-- Single-product events carry sku; cart, checkout and order events carry
-- their lines. Both unfold into one row per product.
CREATE MATERIALIZED VIEW IF NOT EXISTS product_daily_mv TO product_daily AS
SELECT
    site_id,
    channel,
    toDate(timestamp) AS day,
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
GROUP BY site_id, channel, day, sku;

-- Acquisition joins the channel rollup's key; ClickHouse allows extending a
-- sorting key with a column added in the same statement.
DROP VIEW IF EXISTS channel_daily_mv;

ALTER TABLE channel_daily
    ADD COLUMN IF NOT EXISTS acquisition LowCardinality(String),
    MODIFY ORDER BY (site_id, channel, day, utm_source, utm_medium, utm_campaign, referrer_domain, device, country, acquisition);

ALTER TABLE channel_daily
    ADD COLUMN IF NOT EXISTS engaged_ms SimpleAggregateFunction(sum, UInt64);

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
    acquisition,
    uniqState(session_id) AS sessions,
    toUInt64(countIf(event_name = 'page_view')) AS pageviews,
    toUInt64(sum(engaged_ms)) AS engaged_ms
FROM events
GROUP BY site_id, channel, day, utm_source, utm_medium, utm_campaign, referrer_domain, device, country, acquisition;
