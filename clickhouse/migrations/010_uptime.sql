-- Uptime probes of the monitors the app keeps, one row per request. A
-- failing probe is confirmed by a second one a few seconds later; the first
-- is then marked retried and the second decides. Only deciding probes count
-- in the rollup, so a single lost packet never lowers availability, while
-- the raw rows still show it for 90 days.
--
-- Nothing else depends on these tables: apply any time, before the app
-- starts its uptime checks.

CREATE TABLE IF NOT EXISTS uptime_checks
(
    site_id      UInt32,
    monitor_id   UInt32,
    checked_at   DateTime64(0, 'UTC') CODEC(Delta, ZSTD(1)),
    ok           UInt8,
    retried      UInt8,
    status_code  UInt16,
    error_kind   LowCardinality(String),
    dns_ms       UInt16,
    tls_ms       UInt16,
    ttfb_ms      UInt16,
    total_ms     UInt16
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(checked_at)
ORDER BY (site_id, monitor_id, checked_at)
TTL toDateTime(checked_at) + INTERVAL 90 DAY DELETE
SETTINGS ttl_only_drop_parts = 1, non_replicated_deduplication_window = 10000;

-- Deciding checks per monitor and hour, how many failed, and the response
-- times of the ones that passed. Kept forever: a year of one monitor is a
-- few thousand rows.
CREATE TABLE IF NOT EXISTS uptime_hourly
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
ORDER BY (site_id, monitor_id, hour)
SETTINGS non_replicated_deduplication_window = 10000;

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
