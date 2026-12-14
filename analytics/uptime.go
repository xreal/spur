package analytics

import (
	"context"
	"math"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"go.laravel.com/date"
)

// UptimeCheck is one probe of a monitor. Retried marks a failed probe that
// a confirming probe followed and decided; the rollup leaves it out.
type UptimeCheck struct {
	SiteID     uint32
	MonitorID  uint32
	CheckedAt  time.Time
	OK         bool
	Retried    bool
	StatusCode uint16
	ErrorKind  string
	DNS        time.Duration
	TLS        time.Duration
	TTFB       time.Duration
	Total      time.Duration
}

// RecordUptimeChecks appends one run of probes as a single block. Resending
// a block under the same token counts it once.
func (c *ClickHouse) RecordUptimeChecks(ctx context.Context, token string, checks []UptimeCheck) error {
	if len(checks) == 0 {
		return nil
	}
	ctx = clickhouse.Context(ctx, clickhouse.WithSettings(clickhouse.Settings{
		"insert_deduplication_token": token,
		"async_insert":               0,
	}))

	batch, err := c.conn.PrepareBatch(ctx, `INSERT INTO uptime_checks (
		site_id, monitor_id, checked_at, ok, retried, status_code, error_kind, dns_ms, tls_ms, ttfb_ms, total_ms)`)
	if err != nil {
		return err
	}
	defer batch.Close()

	for _, check := range checks {
		err := batch.Append(
			check.SiteID, check.MonitorID, check.CheckedAt, flag(check.OK), flag(check.Retried), check.StatusCode, check.ErrorKind,
			millis(check.DNS), millis(check.TLS), millis(check.TTFB), millis(check.Total),
		)
		if err != nil {
			return err
		}
	}

	return batch.Send()
}

func flag(b bool) uint8 {
	if b {
		return 1
	}

	return 0
}

func millis(d time.Duration) uint16 {
	return uint16(min(max(d.Milliseconds(), 0), math.MaxUint16))
}

// Availability counts a monitor's deciding checks and the ones that failed;
// without checks there is no availability to show, which is not 100%.
type Availability struct {
	Checks uint64 `json:"checks"`
	Failed uint64 `json:"failed"`
}

func (a Availability) plus(other Availability) Availability {
	return Availability{Checks: a.Checks + other.Checks, Failed: a.Failed + other.Failed}
}

// UptimeDay is one of a site's days of a monitor.
type UptimeDay struct {
	Date   date.Date `json:"date"`
	Checks uint64    `json:"checks"`
	Failed uint64    `json:"failed"`
}

// MonitorUptime is a monitor's availability over the last 24 hours, 30 and
// all days of its history, and each of those days.
type MonitorUptime struct {
	MonitorID uint32       `json:"monitorId"`
	Day       Availability `json:"day"`
	Month     Availability `json:"month"`
	Quarter   Availability `json:"quarter"`
	Days      []UptimeDay  `json:"days"`
}

// MonthDays is how far back the middle availability reaches.
const MonthDays = 30

// UptimeHistory reads the availability of each of a site's monitors in
// days, a period that reaches up to now: its last 24 hours, its last
// MonthDays and all of it, and each day in the site's time zone. Monitors
// without a check in days are left out.
func (c *ClickHouse) UptimeHistory(ctx context.Context, siteID uint32, days Period) ([]MonitorUptime, error) {
	end := days.end()
	recent := startOfHourAtOrAfter(end.Add(-24 * time.Hour))
	month := days.To.AddDays(1 - MonthDays)

	var rows []struct {
		MonitorID    uint32    `ch:"monitor_id"`
		Day          time.Time `ch:"day"`
		Checks       uint64    `ch:"day_checks"`
		Failed       uint64    `ch:"day_failed"`
		RecentChecks uint64    `ch:"recent_checks"`
		RecentFailed uint64    `ch:"recent_failed"`
	}
	err := c.conn.Select(ctx, &rows, `
		SELECT
			monitor_id,
			toDate(hour, ?) AS day,
			sum(checks) AS day_checks,
			sum(failed) AS day_failed,
			sumIf(checks, hour >= ?) AS recent_checks,
			sumIf(failed, hour >= ?) AS recent_failed
		FROM uptime_hourly
		WHERE site_id = ? AND hour >= ? AND hour < ?
		GROUP BY monitor_id, day
		ORDER BY monitor_id, day`, days.timezone(), recent, recent, siteID, days.start(), end)
	if err != nil {
		return nil, err
	}

	var monitors []MonitorUptime
	for _, row := range rows {
		if len(monitors) == 0 || monitors[len(monitors)-1].MonitorID != row.MonitorID {
			monitors = append(monitors, MonitorUptime{MonitorID: row.MonitorID, Days: daysOf(days)})
		}
		monitor := &monitors[len(monitors)-1]
		day, counted := date.Of(row.Day), Availability{Checks: row.Checks, Failed: row.Failed}

		monitor.Days[days.From.DaysUntil(day)] = UptimeDay{Date: day, Checks: row.Checks, Failed: row.Failed}
		monitor.Quarter = monitor.Quarter.plus(counted)
		if !day.Before(month) {
			monitor.Month = monitor.Month.plus(counted)
		}
		monitor.Day = monitor.Day.plus(Availability{Checks: row.RecentChecks, Failed: row.RecentFailed})
	}

	return monitors, nil
}

func daysOf(period Period) []UptimeDay {
	days := make([]UptimeDay, period.Days())
	for i := range days {
		days[i].Date = period.From.AddDays(i)
	}

	return days
}

// Latency is how fast a monitor's passing checks answered: the median and
// 95th percentile of their total time, in milliseconds. Without passing
// checks it has none.
type Latency struct {
	Checks uint64  `json:"checks"`
	P50    float64 `json:"p50"`
	P95    float64 `json:"p95"`
}

// LatencyDay is one of a site's days of a monitor.
type LatencyDay struct {
	Date   date.Date `json:"date"`
	Checks uint64    `json:"checks"`
	P50    float64   `json:"p50"`
	P95    float64   `json:"p95"`
}

// MonitorLatency is a monitor's latency over a period and on each day.
type MonitorLatency struct {
	MonitorID uint32       `json:"monitorId"`
	Latency   Latency      `json:"latency"`
	Days      []LatencyDay `json:"days"`
}

// UptimeLatency names the period it was read for, so a late answer for an
// earlier choice can never pass for the current one.
type UptimeLatency struct {
	Period   Period           `json:"period"`
	Monitors []MonitorLatency `json:"monitors"`
}

// UptimeLatency reads how fast each of a site's monitors answered in
// period, and on each of its days in the site's time zone, in one scan of
// uptime_hourly.
func (c *ClickHouse) UptimeLatency(ctx context.Context, siteID uint32, period Period) (UptimeLatency, error) {
	report := UptimeLatency{Period: period, Monitors: []MonitorLatency{}}

	var rows []latencyRow
	err := c.conn.Select(ctx, &rows, `
		SELECT
			grouping(day) AS is_total,
			monitor_id,
			toDate(hour, ?) AS day,
			toUInt64(sum(checks) - sum(failed)) AS passed,
			quantilesTDigestMerge(0.5, 0.95)(latency_quantiles) AS quantiles
		FROM uptime_hourly
		WHERE site_id = ? AND hour >= ? AND hour < ?
		GROUP BY GROUPING SETS ((monitor_id), (monitor_id, day))
		ORDER BY monitor_id, is_total DESC, day`, period.timezone(), siteID, period.start(), period.end())
	if err != nil {
		return UptimeLatency{}, err
	}

	index := map[uint32]int{}
	for _, row := range rows {
		if row.IsTotal == 1 {
			index[row.MonitorID] = len(report.Monitors)
			report.Monitors = append(report.Monitors, MonitorLatency{MonitorID: row.MonitorID, Latency: row.latency(), Days: latencyDays(period)})
			continue
		}
		latency := row.latency()
		report.Monitors[index[row.MonitorID]].Days[period.From.DaysUntil(date.Of(row.Day))] = LatencyDay{
			Date: date.Of(row.Day), Checks: latency.Checks, P50: latency.P50, P95: latency.P95,
		}
	}

	return report, nil
}

func latencyDays(period Period) []LatencyDay {
	days := make([]LatencyDay, period.Days())
	for i := range days {
		days[i].Date = period.From.AddDays(i)
	}

	return days
}

type latencyRow struct {
	IsTotal   uint64    `ch:"is_total"`
	MonitorID uint32    `ch:"monitor_id"`
	Day       time.Time `ch:"day"`
	Passed    uint64    `ch:"passed"`
	Quantiles []float32 `ch:"quantiles"`
}

// A merged digest without a passing check holds no percentiles.
func (r latencyRow) latency() Latency {
	if r.Passed == 0 {
		return Latency{}
	}

	return Latency{Checks: r.Passed, P50: math.Round(float64(r.Quantiles[0])), P95: math.Round(float64(r.Quantiles[1]))}
}
