-- A merchant's own figures, imported next to what Spur measures: ad spend
-- per day, channel and campaign, unit costs per SKU from the day they
-- apply, and monthly targets. The app's database keeps the current value of
-- every row; ClickHouse only ever receives signed deltas from its outbox,
-- each batch with its own deduplication token. Summing is then exact: a
-- corrected row adds the difference, a removed one takes its value back,
-- and a retried batch is skipped. Never a ReplacingMergeTree.
--
-- `entries` counts the rows behind a key (+1 when one appears, -1 when it is
-- removed), so a key whose rows were all taken back reads as absent rather
-- than as a value of 0.
--
-- It only creates a table: apply it any time before the app starts.

CREATE TABLE IF NOT EXISTS dataset_values
(
    site_id UInt32,
    dataset LowCardinality(String),
    day     Date,
    channel LowCardinality(String),
    key     String CODEC(ZSTD(1)),
    value   Int64,
    entries Int64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (site_id, dataset, day, channel, key)
SETTINGS non_replicated_deduplication_window = 10000;
