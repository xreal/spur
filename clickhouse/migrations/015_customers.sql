-- Who buys again. A buyer is told by the anonymous customer hash a shop's
-- order webhook carries, HMAC(site_secret, customer_id), and where it
-- carries none, as OrbCart's never do, by the browser of a visitor who
-- consented to be recognized (Tier 2). Tier 1 visitors stay anonymous and
-- their orders unrecognized: their ids change every day.
--
-- Stop `ingest` while this runs: the views start counting before the
-- backfill below repeats them over the raw events still inside their TTL,
-- and an event inserted in between would be counted twice. `serve` may keep
-- running.

-- Each cart remembers the consented visitor who held it, so reports find the
-- buyer of a ledger order by OrbCart's shared key K, as cart_touch finds its
-- source. Cohorts reach back months after the raw events are gone, so this
-- table keeps no TTL; it holds one small row per consented cart.
CREATE TABLE IF NOT EXISTS cart_buyer
(
    site_id    UInt32,
    cart_key   String CODEC(ZSTD(1)),
    day        Date,
    visitor    SimpleAggregateFunction(max, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (site_id, cart_key)
SETTINGS non_replicated_deduplication_window = 10000;

CREATE MATERIALIZED VIEW IF NOT EXISTS cart_buyer_mv TO cart_buyer AS
SELECT
    site_id,
    cart_key,
    toDate(timestamp) AS day,
    max(visitor_id) AS visitor
FROM events
WHERE cart_key != '' AND visitor_id != 0
GROUP BY site_id, cart_key, day;

-- The visits of consented visitors per hour they began, and those that
-- bought: how long and how many visits it takes from a first visit to a
-- first purchase. Ordered by visitor, so a report reads only the rows of
-- the visitors who bought in its period. Kept a little over a year: a
-- longer consideration is rare, and a visitor's trail is not kept forever.
CREATE TABLE IF NOT EXISTS consented_visits
(
    site_id         UInt32,
    visitor_id      UInt64,
    hour            DateTime('UTC'),
    visits          SimpleAggregateFunction(sum, UInt64),
    purchase_visits SimpleAggregateFunction(sum, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, visitor_id, hour)
TTL hour + INTERVAL 400 DAY DELETE
SETTINGS ttl_only_drop_parts = 1, non_replicated_deduplication_window = 10000;

CREATE MATERIALIZED VIEW IF NOT EXISTS consented_visits_mv TO consented_visits AS
SELECT
    site_id,
    visitor_id,
    toStartOfHour(visit_start) AS hour,
    countIf(bitTest(visit_firsts, 0)) AS visits,
    countIf(bitTest(visit_firsts, 6)) AS purchase_visits
FROM events
WHERE visitor_id != 0 AND visit_start > 0
GROUP BY site_id, visitor_id, hour;

-- The backfill repeats each view's query; ClickHouse cannot replay a view.
INSERT INTO cart_buyer
SELECT
    site_id,
    cart_key,
    toDate(timestamp) AS day,
    max(visitor_id) AS visitor
FROM events
WHERE cart_key != '' AND visitor_id != 0
GROUP BY site_id, cart_key, day;

INSERT INTO consented_visits
SELECT
    site_id,
    visitor_id,
    toStartOfHour(visit_start) AS hour,
    countIf(bitTest(visit_firsts, 0)) AS visits,
    countIf(bitTest(visit_firsts, 6)) AS purchase_visits
FROM events
WHERE visitor_id != 0 AND visit_start > 0
GROUP BY site_id, visitor_id, hour;
