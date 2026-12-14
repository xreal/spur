-- A visit is a stretch of a session's activity: a pause of 30 minutes starts
-- the next. The ingest remembers each live visit and stamps every event with
-- when its visit began and what the event did first in it (the bits of
-- events.Firsts), so rollups count visits with plain sums. Events stored
-- before carry no visit.
--
-- Apply before starting the new ingest, which writes these columns; the old
-- one leaves them at their defaults and may keep running. Let the old ingest
-- drain its WAL first: the new one cannot replay batches of the old schema
-- and moves them to rejected/.

ALTER TABLE events
    ADD COLUMN IF NOT EXISTS visit_start DateTime64(0, 'UTC') CODEC(Delta, ZSTD(1)) AFTER session_id,
    ADD COLUMN IF NOT EXISTS visit_firsts UInt16 AFTER visit_start;

-- Visits per hour they began, by how far they got. A visit counts once, in
-- the hour of its first event, however long it lasts; its page views and
-- engaged time count there too. Bits of visit_firsts: 0 the visit, 1 its
-- first page view, 2 its second, 3 product view, 4 add to cart, 5 checkout,
-- 6 purchase.
CREATE TABLE IF NOT EXISTS visit_hourly
(
    site_id           UInt32,
    channel           LowCardinality(String),
    hour              DateTime('UTC'),
    device            Enum8('unknown' = 0, 'desktop' = 1, 'mobile' = 2, 'tablet' = 3),
    surface           Enum8('storefront' = 0, 'agent' = 1),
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
ORDER BY (site_id, channel, hour, device, surface)
SETTINGS non_replicated_deduplication_window = 10000;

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
    countIf(bitTest(visit_firsts, 6)) AS purchase_visits
FROM events
WHERE visit_start > 0
GROUP BY site_id, channel, hour, device, surface;
