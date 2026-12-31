package analytics_test

import (
	"testing"
	"time"

	"app/analytics"
	"app/servers"
)

func TestServerReadingsRollUpToHoursOnce(t *testing.T) {
	clickhouse, conn := open(t)
	nine := time.Now().UTC().Truncate(24 * time.Hour).Add(-15 * time.Hour)
	reading := func(server uint32, endedAt time.Time, seconds uint32, busy, peak uint16, free uint64) servers.Reading {
		return servers.Reading{SiteID: 7, ServerID: server, EndedAt: endedAt, Window: servers.Window{
			Duration:    seconds * 1000,
			CPU:         servers.CPU{Cores: 4, Busy: servers.Level{Avg: busy, Max: peak}},
			Memory:      servers.Memory{Total: 8 << 30, AvailableAvg: free, AvailableMin: free, OOMKills: 1},
			Filesystems: []servers.Filesystem{{Path: "/", Total: 100, Available: free, Inodes: new(uint64(50)), InodesFree: new(free)}},
		}}
	}

	full := reading(1, nine.Add(time.Minute), 60, 1000, 3000, 40)
	full.Window.Pressure = &servers.Pressure{Memory: servers.Level{Avg: 500, Max: 900}}
	full.Window.Disk = &servers.Disk{Read: servers.Flow{Bytes: 4096, Peak: 512}}
	readings := []servers.Reading{
		full,
		reading(1, nine.Add(90*time.Second), 30, 4000, 9000, 20),
		reading(2, nine.Add(time.Minute), 60, 10000, 10000, 5),
	}
	must(t, clickhouse.RecordServerReadings(t.Context(), "batch-1", readings))
	// The batch is sent again after its acknowledgement got lost.
	must(t, clickhouse.RecordServerReadings(t.Context(), "batch-1", readings))

	var hour struct {
		Measured uint64  `ch:"measured"`
		Busy     float64 `ch:"busy"`
		Peak     uint16  `ch:"peak"`
		Kills    uint64  `ch:"kills"`
		Pressure float64 `ch:"pressure"`
		Read     uint64  `ch:"read"`
	}
	must(t, conn.QueryRow(t.Context(), `SELECT sum(measured_ms) AS measured, sum(cpu_busy_weighted) / sum(measured_ms) AS busy,
		max(cpu_busy_max) AS peak, sum(oom_kills) AS kills, sum(pressure_memory_weighted) / sum(pressure_ms) AS pressure,
		sum(disk_read_bytes) AS read
		FROM server_hourly WHERE site_id = 7 AND server_id = 1 AND hour = ?`, nine).ScanStruct(&hour))
	equal(t, "measured", hour.Measured, uint64(90_000))
	equal(t, "busy, by how long each window lasted", hour.Busy, 2000.0)
	equal(t, "busiest sample", hour.Peak, uint16(9000))
	equal(t, "kills", hour.Kills, uint64(2))
	equal(t, "pressure, over the windows that have it", hour.Pressure, 500.0)
	equal(t, "bytes read", hour.Read, uint64(4096))

	var flags []uint8
	must(t, conn.QueryRow(t.Context(), "SELECT groupArray(has_pressure) FROM (SELECT * FROM server_minutes WHERE server_id = 1 ORDER BY ended_at)").Scan(&flags))
	equal(t, "windows with pressure", flags, []uint8{1, 0})

	var available, inodesFree uint64
	must(t, conn.QueryRow(t.Context(), "SELECT min(available_min), min(inodes_free_min) FROM server_filesystems_hourly WHERE server_id = 1 AND path = '/'").Scan(&available, &inodesFree))
	equal(t, "tightest disk", available, uint64(20))
	equal(t, "tightest inodes", inodesFree, uint64(20))
}

func TestAServersUsageByStepWithItsGaps(t *testing.T) {
	clickhouse, _ := open(t)
	now := time.Now().UTC().Truncate(time.Hour).Add(-24*time.Hour + 30*time.Minute)
	window := func(server uint32, ago time.Duration, busy uint16, free uint64) servers.Reading {
		return servers.Reading{SiteID: 7, ServerID: server, EndedAt: now.Add(-ago), Window: servers.Window{
			Duration:    60_000,
			CPU:         servers.CPU{Cores: 4, Busy: servers.Level{Avg: busy, Max: busy + 100}},
			Memory:      servers.Memory{Total: 1000, AvailableAvg: 600},
			Network:     &servers.Network{Sent: servers.Flow{Bytes: 120_000}},
			Filesystems: []servers.Filesystem{{Path: "/", Total: 10_000, Available: free}},
			Containers:  []servers.Container{{Name: "shop", CPU: busy / 2, Memory: 300, Restarts: 1}, {Name: "db", CPU: busy / 4, Memory: 50, Limit: new(uint64(500))}},
		}}
	}
	day := 24 * time.Hour
	readings := []servers.Reading{
		window(1, 4*time.Minute, 1000, 700), window(1, 3*time.Minute, 3000, 700),
		window(1, day+45*time.Minute, 500, 800), window(1, 2*day+45*time.Minute, 500, 900), window(1, 3*day+45*time.Minute, 500, 1000),
		window(2, 3*time.Minute, 9000, 5),
	}
	readings[0].Window.Pressure = &servers.Pressure{IO: servers.Level{Avg: 40}}
	must(t, clickhouse.RecordServerReadings(t.Context(), "batch-1", readings))

	for span, points := range map[analytics.ServerSpan]int{analytics.ServerDay: 145, analytics.ServerWeek: 169, analytics.ServerMonth: 121} {
		usage, err := clickhouse.ServerUsage(t.Context(), 7, 1, span, now)
		must(t, err)
		if got := len(usage.Points); got < points-1 || got > points {
			t.Errorf("%s has %d points, want %d", span, got, points)
		}
		var last analytics.ServerPoint
		for _, point := range usage.Points {
			if point.Measured {
				last = point
			}
		}
		equal(t, string(span)+": peak", last.CPUMax, uint16(3100))
		equal(t, string(span)+": memory in use", last.Memory, 400.0)
		equal(t, string(span)+": bytes sent a second", last.Sent, 2000.0)
	}

	usage, err := clickhouse.ServerUsage(t.Context(), 7, 1, analytics.ServerDay, now)
	must(t, err)
	var measured []analytics.ServerPoint
	for _, point := range usage.Points {
		if point.Measured {
			measured = append(measured, point)
		}
	}
	equal(t, "steps with figures", len(measured), 1)
	equal(t, "busy", measured[0].CPU, 2000.0)
	equal(t, "pressure, over the minute that has it", *measured[0].IOPressure, 40.0)
	equal(t, "containers", usage.Containers, []analytics.ContainerUsage{
		{Name: "shop", CPU: 1000, CPUMax: 1500, MemoryMax: 300, Restarts: 2},
		{Name: "db", CPU: 500, CPUMax: 750, MemoryMax: 50, MemoryLimit: 500},
	})
	if len(usage.Disks) != 1 || usage.Disks[0].PerDay < 95 || usage.Disks[0].PerDay > 105 {
		t.Errorf("disks = %+v, want / to gain about 100 bytes a day", usage.Disks)
	}

	none, err := clickhouse.ServerUsage(t.Context(), 8, 1, analytics.ServerDay, now)
	must(t, err)
	equal(t, "another site's containers", none.Containers, []analytics.ContainerUsage{})
}

func TestOutboundTrafficAgainstTheSameTimeOfDay(t *testing.T) {
	clickhouse, _ := open(t)
	now := time.Now().UTC().Truncate(time.Hour).Add(5 * time.Minute)
	last := now.Truncate(time.Hour).Add(-30 * time.Minute)
	sent := func(server uint32, at time.Time, bytes uint64) servers.Reading {
		return servers.Reading{SiteID: 7, ServerID: server, EndedAt: at, Window: servers.Window{
			Duration: 60_000, CPU: servers.CPU{Cores: 1}, Network: &servers.Network{Sent: servers.Flow{Bytes: bytes}},
		}}
	}
	readings := []servers.Reading{sent(1, last, 500), sent(1, last.Add(time.Minute), 400), sent(2, last, 900)}
	for day := range 7 {
		before := last.AddDate(0, 0, -day-1)
		// The nightly backup half a day away is no yardstick for this hour.
		readings = append(readings, sent(1, before, 100), sent(1, before.Add(-time.Hour), 200), sent(1, before.Add(-12*time.Hour), 8000))
	}
	must(t, clickhouse.RecordServerReadings(t.Context(), "batch-1", readings))

	outbound, err := clickhouse.Outbound(t.Context(), 7, now)
	must(t, err)
	equal(t, "servers known for a week", outbound, []analytics.Outbound{{ServerID: 1, Sent: 900, Usual: 200}})
}
