package analytics

import (
	"context"
	"fmt"
	"time"
)

// ServerSpan is how far back a server's charts look. Servers are watched by
// the hour and the day, so they have spans of their own rather than the
// report's period. The empty span is a day.
type ServerSpan string

const (
	ServerDay   ServerSpan = "day"
	ServerWeek  ServerSpan = "week"
	ServerMonth ServerSpan = "month"
)

var ServerSpans = []ServerSpan{ServerDay, ServerWeek, ServerMonth}

func (s ServerSpan) length() time.Duration {
	switch s {
	case ServerWeek:
		return week
	case ServerMonth:
		return 30 * 24 * time.Hour
	default:
		return 24 * time.Hour
	}
}

// step keeps every span near 150 points, enough for a chart's width.
func (s ServerSpan) step() time.Duration {
	switch s {
	case ServerWeek:
		return time.Hour
	case ServerMonth:
		return 6 * time.Hour
	default:
		return 10 * time.Minute
	}
}

// ServerUsage is what one server and its containers used over a span, and
// how fast its disks fill.
type ServerUsage struct {
	ServerID   uint32           `json:"serverId"`
	Span       ServerSpan       `json:"span"`
	Points     []ServerPoint    `json:"points"`
	Containers []ContainerUsage `json:"containers"`
	Disks      []DiskGrowth     `json:"disks"`
}

// ServerPoint is one step of a span. Shares are basis points, memory bytes
// in use and traffic bytes a second. Without Measured nothing reported, so
// its zeros mean nothing; IOPressure is null where the kernel has none.
type ServerPoint struct {
	At         time.Time `json:"at"`
	Measured   bool      `json:"measured"`
	CPU        float64   `json:"cpu"`
	CPUMax     uint16    `json:"cpuMax"`
	Iowait     float64   `json:"iowait"`
	Memory     float64   `json:"memory"`
	Sent       float64   `json:"sent"`
	Received   float64   `json:"received"`
	Written    float64   `json:"written"`
	IOPressure *float64  `json:"ioPressure"`
}

// ContainerUsage is one container's share of the server's CPU over the span,
// its busiest minute and the most memory it held.
type ContainerUsage struct {
	Name        string  `ch:"name" json:"name"`
	CPU         float64 `ch:"cpu" json:"cpu"`
	CPUMax      uint16  `ch:"cpu_max" json:"cpuMax"`
	MemoryMax   uint64  `ch:"memory_max" json:"memoryMax"`
	MemoryLimit uint64  `ch:"memory_limit" json:"memoryLimit"`
	OOMKills    uint64  `ch:"oom_kills" json:"oomKills"`
	Restarts    uint64  `ch:"restarts" json:"restarts"`
}

// DiskGrowth is how many bytes a filesystem gained each day of the last two
// weeks, on a straight line through them; negative while it empties.
type DiskGrowth struct {
	Path   string  `ch:"path" json:"path"`
	PerDay float64 `ch:"per_day" json:"perDay"`
}

// A line through fewer days than this is a guess.
const growthDays = 3

// The minutes read as if they were rolled up, so one query serves both.
const minutesAsHours = `(
	SELECT
		ended_at AS hour, toUInt64(duration_ms) AS measured_ms,
		toUInt64(cpu_busy_avg) * duration_ms AS cpu_busy_weighted, cpu_busy_max,
		toUInt64(cpu_iowait_avg) * duration_ms AS cpu_iowait_weighted,
		memory_total, toFloat64(memory_available_avg) * duration_ms AS memory_available_weighted,
		network_sent_bytes, network_received_bytes, disk_written_bytes,
		if(has_pressure = 1, toUInt64(duration_ms), 0) AS pressure_ms, toUInt64(pressure_io_avg) * duration_ms AS pressure_io_weighted
	FROM server_minutes
	WHERE site_id = ? AND server_id = ? AND ended_at > ? AND ended_at <= ?)`

const hours = `(SELECT * FROM server_hourly WHERE site_id = ? AND server_id = ? AND hour > ? AND hour <= ?)`

// ServerUsage reads a day from the minutes and anything longer from the
// hourly rollups.
func (c *ClickHouse) ServerUsage(ctx context.Context, siteID, serverID uint32, span ServerSpan, now time.Time) (ServerUsage, error) {
	usage := ServerUsage{ServerID: serverID, Span: span}
	var err error

	if usage.Points, err = c.serverPoints(ctx, siteID, serverID, span, now); err != nil {
		return ServerUsage{}, err
	}
	if usage.Containers, err = c.containerUsage(ctx, siteID, serverID, now.Add(-span.length())); err != nil {
		return ServerUsage{}, err
	}
	usage.Disks, err = c.diskGrowth(ctx, siteID, serverID, now)

	return usage, err
}

func (c *ClickHouse) serverPoints(ctx context.Context, siteID, serverID uint32, span ServerSpan, now time.Time) ([]ServerPoint, error) {
	source, step := hours, span.step()
	if step < time.Hour {
		source = minutesAsHours
	}
	to := now.UTC()
	from := to.Add(-span.length()).Truncate(step)

	var rows []struct {
		At         time.Time `ch:"at"`
		CPU        float64   `ch:"cpu"`
		CPUMax     uint16    `ch:"cpu_max"`
		Iowait     float64   `ch:"iowait"`
		Memory     float64   `ch:"memory"`
		Sent       float64   `ch:"sent"`
		Received   float64   `ch:"received"`
		Written    float64   `ch:"written"`
		IOPressure *float64  `ch:"io_pressure"`
	}
	err := c.conn.Select(ctx, &rows, fmt.Sprintf(`
		WITH sum(measured_ms) AS ms
		SELECT
			toDateTime(intDiv(toUnixTimestamp(hour), %[2]d) * %[2]d, 'UTC') AS at,
			sum(cpu_busy_weighted) / ms AS cpu,
			max(cpu_busy_max) AS cpu_max,
			sum(cpu_iowait_weighted) / ms AS iowait,
			max(memory_total) - sum(memory_available_weighted) / ms AS memory,
			sum(network_sent_bytes) * 1000 / ms AS sent,
			sum(network_received_bytes) * 1000 / ms AS received,
			sum(disk_written_bytes) * 1000 / ms AS written,
			if(sum(pressure_ms) = 0, NULL, sum(pressure_io_weighted) / sum(pressure_ms)) AS io_pressure
		FROM %[1]s
		GROUP BY at
		HAVING ms > 0
		ORDER BY at`, source, int(step.Seconds())), siteID, serverID, from, to)
	if err != nil {
		return nil, err
	}

	var points []ServerPoint
	for at := from; !at.After(to); at = at.Add(step) {
		point := ServerPoint{At: at}
		if len(rows) > 0 && rows[0].At.Equal(at) {
			row := rows[0]
			rows = rows[1:]
			point = ServerPoint{
				At: at, Measured: true, CPU: row.CPU, CPUMax: row.CPUMax, Iowait: row.Iowait, Memory: row.Memory,
				Sent: row.Sent, Received: row.Received, Written: row.Written, IOPressure: row.IOPressure,
			}
		}
		points = append(points, point)
	}

	return points, nil
}

// containerUsage lists what used the most CPU first. It reads whole hours,
// which is close enough for a ranking.
func (c *ClickHouse) containerUsage(ctx context.Context, siteID, serverID uint32, since time.Time) ([]ContainerUsage, error) {
	containers := []ContainerUsage{}
	err := c.conn.Select(ctx, &containers, `
		SELECT
			name,
			sum(h.cpu_weighted) / sum(h.measured_ms) AS cpu,
			max(h.cpu_max) AS cpu_max,
			max(h.memory_max) AS memory_max,
			max(h.memory_limit) AS memory_limit,
			sum(h.oom_kills) AS oom_kills,
			sum(h.restarts) AS restarts
		FROM server_containers_hourly AS h
		WHERE site_id = ? AND server_id = ? AND hour >= ?
		GROUP BY name
		HAVING sum(h.measured_ms) > 0
		ORDER BY cpu DESC, name
		LIMIT 100`, siteID, serverID, since.UTC().Truncate(time.Hour))

	return containers, err
}

func (c *ClickHouse) diskGrowth(ctx context.Context, siteID, serverID uint32, now time.Time) ([]DiskGrowth, error) {
	disks := []DiskGrowth{}
	err := c.conn.Select(ctx, &disks, `
		SELECT path, -tupleElement(simpleLinearRegression(toUnixTimestamp(hour) / 86400, available), 1) AS per_day
		FROM (
			SELECT path, hour, toFloat64(min(available_min)) AS available
			FROM server_filesystems_hourly
			WHERE site_id = ? AND server_id = ? AND hour >= ?
			GROUP BY path, hour
		)
		GROUP BY path
		HAVING uniqExact(toDate(hour)) >= ?
		ORDER BY path`, siteID, serverID, now.UTC().Add(-2*week).Truncate(time.Hour), growthDays)

	return disks, err
}

// Outbound compares what a server sent in the last whole hour with the most
// it sent around that time of day in the four weeks before, and the shop's
// visits then and now. Data leaving without visitors is worth a look.
type Outbound struct {
	ServerID    uint32  `ch:"server_id"`
	Sent        uint64  `ch:"sent"`
	Usual       uint64  `ch:"usual"`
	Visits      uint64  `ch:"visits"`
	UsualVisits float64 `ch:"usual_visits"`
}

// A server is known well enough to be surprised by after a week.
const outboundDays = 7

// Outbound leaves out servers it hasn't watched for a week.
func (c *ClickHouse) Outbound(ctx context.Context, siteID uint32, now time.Time) ([]Outbound, error) {
	last := now.UTC().Truncate(time.Hour).Add(-time.Hour)
	before := last.Add(-4 * week)

	var servers []Outbound
	err := c.conn.Select(ctx, &servers, `
		WITH ? AS last, toHour(last) AS clock,
			(SELECT sum(visits) FROM visit_hourly WHERE site_id = ? AND hour = last) AS visits_now,
			(SELECT sum(visits) / 28 FROM visit_hourly WHERE site_id = ? AND hour >= ? AND hour < last AND toHour(hour) = clock) AS visits_before
		SELECT
			server_id,
			maxIf(bytes, hour = last) AS sent,
			maxIf(bytes, hour < last) AS usual,
			any(visits_now) AS visits,
			any(visits_before) AS usual_visits
		FROM (
			SELECT server_id, hour, sum(network_sent_bytes) AS bytes
			FROM server_hourly
			WHERE site_id = ? AND hour >= ? AND hour <= last
			GROUP BY server_id, hour
		)
		WHERE hour = last OR least(abs(toHour(hour) - clock), 24 - abs(toHour(hour) - clock)) <= 1
		GROUP BY server_id
		HAVING uniqExactIf(toDate(hour), hour < last) >= ?
		ORDER BY server_id`, last, siteID, siteID, before, siteID, before, outboundDays)

	return servers, err
}
