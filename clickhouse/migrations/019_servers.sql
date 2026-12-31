-- What the agents on a shop's servers measure, one row per server and
-- minute. Shares of time are basis points (10000 is all of it), sizes
-- bytes. A kernel without pressure stall information, or a container
-- without disks, has no such figures: the has_ flags keep "not measured"
-- apart from zero.
--
-- It only creates tables: apply it any time before the app starts.

CREATE TABLE IF NOT EXISTS server_minutes
(
    site_id                    UInt32,
    server_id                  UInt32,
    ended_at                   DateTime64(0, 'UTC') CODEC(Delta, ZSTD(1)),
    duration_ms                UInt32 CODEC(T64, ZSTD(1)),
    samples                    UInt16 CODEC(T64, ZSTD(1)),
    uptime_s                   UInt32 CODEC(Delta, ZSTD(1)),

    cpu_cores                  UInt16 CODEC(T64, ZSTD(1)),
    load_hundredths            UInt32 CODEC(T64, ZSTD(1)),
    cpu_busy_avg               UInt16 CODEC(T64, ZSTD(1)),
    cpu_busy_max               UInt16 CODEC(T64, ZSTD(1)),
    cpu_iowait_avg             UInt16 CODEC(T64, ZSTD(1)),
    cpu_iowait_max             UInt16 CODEC(T64, ZSTD(1)),
    cpu_steal_avg              UInt16 CODEC(T64, ZSTD(1)),
    cpu_steal_max              UInt16 CODEC(T64, ZSTD(1)),

    memory_total               UInt64 CODEC(T64, ZSTD(1)),
    memory_available_avg       UInt64 CODEC(T64, ZSTD(1)),
    memory_available_min       UInt64 CODEC(T64, ZSTD(1)),
    swap_total                 UInt64 CODEC(T64, ZSTD(1)),
    swap_used                  UInt64 CODEC(T64, ZSTD(1)),
    swapped_in                 UInt64 CODEC(T64, ZSTD(1)),
    swapped_out                UInt64 CODEC(T64, ZSTD(1)),
    oom_kills                  UInt32 CODEC(T64, ZSTD(1)),

    has_pressure               UInt8,
    pressure_cpu_avg           UInt16 CODEC(T64, ZSTD(1)),
    pressure_cpu_max           UInt16 CODEC(T64, ZSTD(1)),
    pressure_memory_avg        UInt16 CODEC(T64, ZSTD(1)),
    pressure_memory_max        UInt16 CODEC(T64, ZSTD(1)),
    pressure_memory_full_avg   UInt16 CODEC(T64, ZSTD(1)),
    pressure_memory_full_max   UInt16 CODEC(T64, ZSTD(1)),
    pressure_io_avg            UInt16 CODEC(T64, ZSTD(1)),
    pressure_io_max            UInt16 CODEC(T64, ZSTD(1)),
    pressure_io_full_avg       UInt16 CODEC(T64, ZSTD(1)),
    pressure_io_full_max       UInt16 CODEC(T64, ZSTD(1)),

    has_disk                   UInt8,
    disk_read_bytes            UInt64 CODEC(T64, ZSTD(1)),
    disk_read_peak             UInt64 CODEC(T64, ZSTD(1)),
    disk_written_bytes         UInt64 CODEC(T64, ZSTD(1)),
    disk_written_peak          UInt64 CODEC(T64, ZSTD(1)),
    disk_operations            UInt64 CODEC(T64, ZSTD(1)),
    disk_wait_ms               UInt64 CODEC(T64, ZSTD(1)),

    has_network                UInt8,
    network_received_bytes     UInt64 CODEC(T64, ZSTD(1)),
    network_received_peak      UInt64 CODEC(T64, ZSTD(1)),
    network_sent_bytes         UInt64 CODEC(T64, ZSTD(1)),
    network_sent_peak          UInt64 CODEC(T64, ZSTD(1)),
    network_faults             UInt64 CODEC(T64, ZSTD(1))
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(ended_at)
ORDER BY (site_id, server_id, ended_at)
TTL toDateTime(ended_at) + INTERVAL 30 DAY DELETE
SETTINGS ttl_only_drop_parts = 1, non_replicated_deduplication_window = 10000;

-- inodes is 0 on a filesystem that makes them as it goes, such as btrfs.
CREATE TABLE IF NOT EXISTS server_filesystems
(
    site_id      UInt32,
    server_id    UInt32,
    path         LowCardinality(String),
    ended_at     DateTime64(0, 'UTC') CODEC(Delta, ZSTD(1)),
    total        UInt64 CODEC(T64, ZSTD(1)),
    available    UInt64 CODEC(T64, ZSTD(1)),
    inodes       UInt64 CODEC(T64, ZSTD(1)),
    inodes_free  UInt64 CODEC(T64, ZSTD(1))
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(ended_at)
ORDER BY (site_id, server_id, path, ended_at)
TTL toDateTime(ended_at) + INTERVAL 30 DAY DELETE
SETTINGS ttl_only_drop_parts = 1, non_replicated_deduplication_window = 10000;

-- Docker containers by name, so one that was replaced carries on where the
-- old one ended. cpu is a share of the whole server; memory_limit is 0 for a
-- container that may take all memory.
CREATE TABLE IF NOT EXISTS server_containers
(
    site_id       UInt32,
    server_id     UInt32,
    name          LowCardinality(String),
    ended_at      DateTime64(0, 'UTC') CODEC(Delta, ZSTD(1)),
    duration_ms   UInt32 CODEC(T64, ZSTD(1)),
    cpu           UInt16 CODEC(T64, ZSTD(1)),
    memory        UInt64 CODEC(T64, ZSTD(1)),
    memory_limit  UInt64 CODEC(T64, ZSTD(1)),
    oom_kills     UInt32 CODEC(T64, ZSTD(1)),
    restarts      UInt32 CODEC(T64, ZSTD(1))
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(ended_at)
ORDER BY (site_id, server_id, name, ended_at)
TTL toDateTime(ended_at) + INTERVAL 30 DAY DELETE
SETTINGS ttl_only_drop_parts = 1, non_replicated_deduplication_window = 10000;

-- Per hour, kept forever: a year of one server is 8,760 rows. Averages are
-- kept as a sum weighted by time (figure * duration_ms), to divide by
-- measured_ms, so short windows count for as long as they lasted. Pressure
-- divides by its own pressure_ms: hours without it have no average.
CREATE TABLE IF NOT EXISTS server_hourly
(
    site_id                    UInt32,
    server_id                  UInt32,
    hour                       DateTime('UTC'),
    measured_ms                SimpleAggregateFunction(sum, UInt64),
    uptime_s                   SimpleAggregateFunction(min, UInt32),

    cpu_cores                  SimpleAggregateFunction(max, UInt16),
    load_weighted              SimpleAggregateFunction(sum, UInt64),
    cpu_busy_weighted          SimpleAggregateFunction(sum, UInt64),
    cpu_busy_max               SimpleAggregateFunction(max, UInt16),
    cpu_iowait_weighted        SimpleAggregateFunction(sum, UInt64),
    cpu_iowait_max             SimpleAggregateFunction(max, UInt16),
    cpu_steal_weighted         SimpleAggregateFunction(sum, UInt64),
    cpu_steal_max              SimpleAggregateFunction(max, UInt16),

    memory_total               SimpleAggregateFunction(max, UInt64),
    memory_available_weighted  SimpleAggregateFunction(sum, Float64),
    memory_available_min       SimpleAggregateFunction(min, UInt64),
    swap_total                 SimpleAggregateFunction(max, UInt64),
    swap_used_max              SimpleAggregateFunction(max, UInt64),
    swapped_in                 SimpleAggregateFunction(sum, UInt64),
    swapped_out                SimpleAggregateFunction(sum, UInt64),
    oom_kills                  SimpleAggregateFunction(sum, UInt64),

    pressure_ms                SimpleAggregateFunction(sum, UInt64),
    pressure_cpu_weighted      SimpleAggregateFunction(sum, UInt64),
    pressure_cpu_max           SimpleAggregateFunction(max, UInt16),
    pressure_memory_weighted   SimpleAggregateFunction(sum, UInt64),
    pressure_memory_max        SimpleAggregateFunction(max, UInt16),
    pressure_io_weighted       SimpleAggregateFunction(sum, UInt64),
    pressure_io_max            SimpleAggregateFunction(max, UInt16),

    disk_read_bytes            SimpleAggregateFunction(sum, UInt64),
    disk_read_peak             SimpleAggregateFunction(max, UInt64),
    disk_written_bytes         SimpleAggregateFunction(sum, UInt64),
    disk_written_peak          SimpleAggregateFunction(max, UInt64),
    disk_operations            SimpleAggregateFunction(sum, UInt64),
    disk_wait_ms               SimpleAggregateFunction(sum, UInt64),

    network_received_bytes     SimpleAggregateFunction(sum, UInt64),
    network_received_peak      SimpleAggregateFunction(max, UInt64),
    network_sent_bytes         SimpleAggregateFunction(sum, UInt64),
    network_sent_peak          SimpleAggregateFunction(max, UInt64),
    network_faults             SimpleAggregateFunction(sum, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, server_id, hour)
SETTINGS non_replicated_deduplication_window = 10000;

CREATE MATERIALIZED VIEW IF NOT EXISTS server_hourly_mv TO server_hourly AS
SELECT
    site_id,
    server_id,
    toStartOfHour(m.ended_at) AS hour,
    sum(toUInt64(m.duration_ms)) AS measured_ms,
    min(m.uptime_s) AS uptime_s,

    max(m.cpu_cores) AS cpu_cores,
    sum(toUInt64(m.load_hundredths) * m.duration_ms) AS load_weighted,
    sum(toUInt64(m.cpu_busy_avg) * m.duration_ms) AS cpu_busy_weighted,
    max(m.cpu_busy_max) AS cpu_busy_max,
    sum(toUInt64(m.cpu_iowait_avg) * m.duration_ms) AS cpu_iowait_weighted,
    max(m.cpu_iowait_max) AS cpu_iowait_max,
    sum(toUInt64(m.cpu_steal_avg) * m.duration_ms) AS cpu_steal_weighted,
    max(m.cpu_steal_max) AS cpu_steal_max,

    max(m.memory_total) AS memory_total,
    sum(toFloat64(m.memory_available_avg) * m.duration_ms) AS memory_available_weighted,
    min(m.memory_available_min) AS memory_available_min,
    max(m.swap_total) AS swap_total,
    max(m.swap_used) AS swap_used_max,
    sum(m.swapped_in) AS swapped_in,
    sum(m.swapped_out) AS swapped_out,
    sum(toUInt64(m.oom_kills)) AS oom_kills,

    sumIf(toUInt64(m.duration_ms), m.has_pressure = 1) AS pressure_ms,
    sum(toUInt64(m.pressure_cpu_avg) * m.duration_ms) AS pressure_cpu_weighted,
    max(m.pressure_cpu_max) AS pressure_cpu_max,
    sum(toUInt64(m.pressure_memory_avg) * m.duration_ms) AS pressure_memory_weighted,
    max(m.pressure_memory_max) AS pressure_memory_max,
    sum(toUInt64(m.pressure_io_avg) * m.duration_ms) AS pressure_io_weighted,
    max(m.pressure_io_max) AS pressure_io_max,

    sum(m.disk_read_bytes) AS disk_read_bytes,
    max(m.disk_read_peak) AS disk_read_peak,
    sum(m.disk_written_bytes) AS disk_written_bytes,
    max(m.disk_written_peak) AS disk_written_peak,
    sum(m.disk_operations) AS disk_operations,
    sum(m.disk_wait_ms) AS disk_wait_ms,

    sum(m.network_received_bytes) AS network_received_bytes,
    max(m.network_received_peak) AS network_received_peak,
    sum(m.network_sent_bytes) AS network_sent_bytes,
    max(m.network_sent_peak) AS network_sent_peak,
    sum(m.network_faults) AS network_faults
FROM server_minutes AS m
GROUP BY site_id, server_id, hour;

-- The tightest moment of each hour, enough to see when a disk will be full.
CREATE TABLE IF NOT EXISTS server_filesystems_hourly
(
    site_id          UInt32,
    server_id        UInt32,
    path             LowCardinality(String),
    hour             DateTime('UTC'),
    total            SimpleAggregateFunction(max, UInt64),
    available_min    SimpleAggregateFunction(min, UInt64),
    inodes           SimpleAggregateFunction(max, UInt64),
    inodes_free_min  SimpleAggregateFunction(min, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, server_id, path, hour)
SETTINGS non_replicated_deduplication_window = 10000;

CREATE MATERIALIZED VIEW IF NOT EXISTS server_filesystems_hourly_mv TO server_filesystems_hourly AS
SELECT
    site_id,
    server_id,
    path,
    toStartOfHour(f.ended_at) AS hour,
    max(f.total) AS total,
    min(f.available) AS available_min,
    max(f.inodes) AS inodes,
    min(f.inodes_free) AS inodes_free_min
FROM server_filesystems AS f
GROUP BY site_id, server_id, path, hour;

-- Containers come and go by the hundred on a build server, so their hours
-- are kept for a year rather than forever.
CREATE TABLE IF NOT EXISTS server_containers_hourly
(
    site_id       UInt32,
    server_id     UInt32,
    name          LowCardinality(String),
    hour          DateTime('UTC'),
    measured_ms   SimpleAggregateFunction(sum, UInt64),
    cpu_weighted  SimpleAggregateFunction(sum, UInt64),
    cpu_max       SimpleAggregateFunction(max, UInt16),
    memory_max    SimpleAggregateFunction(max, UInt64),
    memory_limit  SimpleAggregateFunction(max, UInt64),
    oom_kills     SimpleAggregateFunction(sum, UInt64),
    restarts      SimpleAggregateFunction(sum, UInt64)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (site_id, server_id, name, hour)
TTL hour + INTERVAL 1 YEAR DELETE
SETTINGS ttl_only_drop_parts = 1, non_replicated_deduplication_window = 10000;

CREATE MATERIALIZED VIEW IF NOT EXISTS server_containers_hourly_mv TO server_containers_hourly AS
SELECT
    site_id,
    server_id,
    name,
    toStartOfHour(c.ended_at) AS hour,
    sum(toUInt64(c.duration_ms)) AS measured_ms,
    sum(toUInt64(c.cpu) * c.duration_ms) AS cpu_weighted,
    max(c.cpu) AS cpu_max,
    max(c.memory) AS memory_max,
    max(c.memory_limit) AS memory_limit,
    sum(toUInt64(c.oom_kills)) AS oom_kills,
    sum(toUInt64(c.restarts)) AS restarts
FROM server_containers AS c
GROUP BY site_id, server_id, name, hour;
