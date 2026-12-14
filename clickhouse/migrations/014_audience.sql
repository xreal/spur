-- Who visits: where they are, which language their browser asks for and
-- what they browse with. These rollups count visits and how far they got
-- with plain sums, in the hour the visit began, like acquisition_hourly,
-- so every row answers "does this audience convert?" for the site's days.
--
-- Each rollup keeps only the keys that stay few per hour, because a shop
-- with 5M visits a day writes a row for every combination it sees:
--   geo_hourly   country, language and device. Browser languages follow
--                countries closely (de-DE comes from Germany), so the
--                cross stays near the number of countries.
--   city_hourly  region and city, always beneath their country and never
--                crossed with anything else: a busy shop sees thousands of
--                cities an hour, and a device or language beside them would
--                multiply the rows by those.
--   tech_hourly  device, operating system and browser with their versions.
--                The ingest keeps major versions only, and a broken release
--                (Safari 17 on iOS) is what merchants look for here.
-- A report narrows only by the keys its rollup holds; the others are left
-- out of it, never guessed.
--
-- Stop `ingest` while this runs: the views start counting before the
-- backfill below repeats them over the raw events still inside their TTL,
-- and an event inserted in between would be counted twice. `serve` may keep
-- running. Events stored before 008 carry no visit and count in no rollup.

CREATE TABLE IF NOT EXISTS geo_hourly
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
ORDER BY (site_id, channel, hour, country, language, device)
SETTINGS non_replicated_deduplication_window = 10000;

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
GROUP BY site_id, channel, hour, country, language, device;

CREATE TABLE IF NOT EXISTS city_hourly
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
ORDER BY (site_id, channel, hour, country, region, city)
SETTINGS non_replicated_deduplication_window = 10000;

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
GROUP BY site_id, channel, hour, country, region, city;

CREATE TABLE IF NOT EXISTS tech_hourly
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
ORDER BY (site_id, channel, hour, device, os, browser, os_version, browser_version)
SETTINGS non_replicated_deduplication_window = 10000;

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
GROUP BY site_id, channel, hour, device, os, os_version, browser, browser_version;

-- Money stays in the order ledger. To split it by who bought, each cart
-- remembers where its buyer was and what they browsed with when they last
-- touched it, like cart_touch remembers how they arrived; reports join a
-- period's ledger entries to their cart by OrbCart's shared key K. A refund
-- months later still finds its order's place, so this table keeps no TTL;
-- it holds one small row per cart.
CREATE TABLE IF NOT EXISTS cart_audience
(
    site_id  UInt32,
    cart_key String CODEC(ZSTD(1)),
    day      Date,
    audience AggregateFunction(argMax, Tuple(country String, region String, city String, language String, device String, os String, os_version String, browser String, browser_version String), DateTime64(0, 'UTC'))
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (site_id, cart_key)
SETTINGS non_replicated_deduplication_window = 10000;

CREATE MATERIALIZED VIEW IF NOT EXISTS cart_audience_mv TO cart_audience AS
SELECT
    site_id,
    cart_key,
    toDate(timestamp) AS day,
    argMaxState(
        CAST(
            tuple(toString(country), region, city, language, toString(device), os, os_version, browser, browser_version),
            'Tuple(country String, region String, city String, language String, device String, os String, os_version String, browser String, browser_version String)'
        ),
        timestamp
    ) AS audience
FROM events
WHERE cart_key != ''
GROUP BY site_id, cart_key, day;

-- The backfill repeats each view's query; ClickHouse cannot replay a view.
INSERT INTO geo_hourly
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
GROUP BY site_id, channel, hour, country, language, device;

INSERT INTO city_hourly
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
GROUP BY site_id, channel, hour, country, region, city;

INSERT INTO tech_hourly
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
GROUP BY site_id, channel, hour, device, os, os_version, browser, browser_version;

INSERT INTO cart_audience
SELECT
    site_id,
    cart_key,
    toDate(timestamp) AS day,
    argMaxState(
        CAST(
            tuple(toString(country), region, city, language, toString(device), os, os_version, browser, browser_version),
            'Tuple(country String, region String, city String, language String, device String, os String, os_version String, browser String, browser_version String)'
        ),
        timestamp
    ) AS audience
FROM events
WHERE cart_key != ''
GROUP BY site_id, cart_key, day;
