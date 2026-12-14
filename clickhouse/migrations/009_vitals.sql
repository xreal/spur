-- Web vitals as real visitors felt them. A browser sends only the vitals it
-- could measure, and a flawless layout shift is 0, so the ingest marks the
-- measured ones in vitals_mask (bits: 0 ttfb, 1 lcp, 2 inp, 3 cls) and the
-- rollups read nothing else. Events stored before carry no mask and count
-- in no vitals rollup.
--
-- Apply before starting the new ingest, which writes the mask; the old one
-- leaves it at 0 and may keep running. Let the old ingest drain its WAL
-- first: the new one cannot replay batches of the old schema and moves them
-- to rejected/.

ALTER TABLE events
    ADD COLUMN IF NOT EXISTS vitals_mask UInt8 AFTER search_query_id;

-- Each vital per hour: its quantiles, mergeable over any period and time
-- zone, and exact counts of page loads Google rates good, needing
-- improvement or poor. The thresholds are Google's (CLS in thousandths);
-- analytics/vitals.go rates the 75th percentile with the same ones.
CREATE TABLE IF NOT EXISTS vitals_hourly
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
ORDER BY (site_id, channel, hour, device)
SETTINGS non_replicated_deduplication_window = 10000;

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

-- The 75th percentile of each page's loading vitals per UTC day, for the
-- slowest pages. Paths arrive masked and without query strings. CLS is left
-- out: a page's layout shift says little without the element that moved.
CREATE TABLE IF NOT EXISTS vitals_page_daily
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
ORDER BY (site_id, channel, day, device, path)
SETTINGS non_replicated_deduplication_window = 10000;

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
