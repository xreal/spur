-- Where visits come from and what they lead to. Every event carries the way
-- its session arrived (the last campaign, click id or outside referrer, else
-- direct) and the page its visit landed on, so these rollups count visits
-- and how far they got with plain sums, in the hour the visit began, like
-- visit_hourly. channel_daily stays for the ingest's own checks; it counts
-- sessions per UTC day and cannot tell how far a visit got.
--
-- Stop `ingest` while this runs: the views start counting before the
-- backfill below repeats them over the raw events still inside their TTL,
-- and an event inserted in between would be counted twice. `serve` may keep
-- running. Events stored before 008 carry no visit and count in no rollup.
-- From this migration on, `ingest` sets the landing page per visit, not
-- once per session.

CREATE TABLE IF NOT EXISTS acquisition_hourly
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
ORDER BY (site_id, channel, hour, acquisition, device, referrer_domain, utm_source, utm_medium, utm_campaign, click_id)
SETTINGS non_replicated_deduplication_window = 10000;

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
GROUP BY site_id, channel, hour, acquisition, utm_source, utm_medium, utm_campaign, click_id, referrer_domain, device;

-- A visit lands with its first page view, so visits here count those; a
-- visit that saw no page never lands. Its later events carry the same
-- landing page and count how far it got.
CREATE TABLE IF NOT EXISTS landing_hourly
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
ORDER BY (site_id, channel, hour, acquisition, device, landing_path)
SETTINGS non_replicated_deduplication_window = 10000;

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
GROUP BY site_id, channel, hour, acquisition, device, landing_path;

-- Money stays in the order ledger. To split it by where buyers came from,
-- each cart remembers the last way its session arrived and the page its
-- visit landed on; reports join a period's ledger entries to their cart by
-- OrbCart's shared key K. A refund months later still finds its order's
-- source, so this table keeps no TTL; it holds one small row per cart.
CREATE TABLE IF NOT EXISTS cart_touch
(
    site_id  UInt32,
    cart_key String CODEC(ZSTD(1)),
    day      Date,
    touch    AggregateFunction(argMax, Tuple(acquisition String, utm_source String, utm_medium String, utm_campaign String, click_id String, referrer_domain String, landing_path String, device String), DateTime64(0, 'UTC'))
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (site_id, cart_key)
SETTINGS non_replicated_deduplication_window = 10000;

CREATE MATERIALIZED VIEW IF NOT EXISTS cart_touch_mv TO cart_touch AS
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
    ) AS touch
FROM events
WHERE cart_key != ''
GROUP BY site_id, cart_key, day;

-- The backfill repeats each view's query; ClickHouse cannot replay a view.
INSERT INTO acquisition_hourly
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
GROUP BY site_id, channel, hour, acquisition, utm_source, utm_medium, utm_campaign, click_id, referrer_domain, device;

INSERT INTO landing_hourly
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
GROUP BY site_id, channel, hour, acquisition, device, landing_path;

INSERT INTO cart_touch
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
    ) AS touch
FROM events
WHERE cart_key != ''
GROUP BY site_id, cart_key, day;
