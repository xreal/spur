package analytics

import (
	"context"

	"github.com/ClickHouse/clickhouse-go/v2"

	"app/servers"
)

// RecordServerReadings appends what server agents measured, each table as
// a single block. Resending them under the same token counts them once, also
// when only some of the tables got them the first time.
func (c *ClickHouse) RecordServerReadings(ctx context.Context, token string, readings []servers.Reading) error {
	if len(readings) == 0 {
		return nil
	}
	if err := c.recordServerMinutes(ctx, token, readings); err != nil {
		return err
	}

	if err := c.recordServerFilesystems(ctx, token, readings); err != nil {
		return err
	}

	return c.recordServerContainers(ctx, token, readings)
}

func (c *ClickHouse) recordServerMinutes(ctx context.Context, token string, readings []servers.Reading) error {
	batch, err := c.conn.PrepareBatch(once(ctx, token+"-minutes"), `INSERT INTO server_minutes (
		site_id, server_id, ended_at, duration_ms, samples, uptime_s,
		cpu_cores, load_hundredths, cpu_busy_avg, cpu_busy_max, cpu_iowait_avg, cpu_iowait_max, cpu_steal_avg, cpu_steal_max,
		memory_total, memory_available_avg, memory_available_min,
		swap_total, swap_used, swapped_in, swapped_out, oom_kills,
		has_pressure, pressure_cpu_avg, pressure_cpu_max,
		pressure_memory_avg, pressure_memory_max, pressure_memory_full_avg, pressure_memory_full_max,
		pressure_io_avg, pressure_io_max, pressure_io_full_avg, pressure_io_full_max,
		has_disk, disk_read_bytes, disk_read_peak, disk_written_bytes, disk_written_peak, disk_operations, disk_wait_ms,
		has_network, network_received_bytes, network_received_peak, network_sent_bytes, network_sent_peak, network_faults)`)
	if err != nil {
		return err
	}
	defer batch.Close()

	for _, r := range readings {
		w, cpu, memory := r.Window, r.Window.CPU, r.Window.Memory
		pressure, hasPressure := measured(w.Pressure)
		disk, hasDisk := measured(w.Disk)
		network, hasNetwork := measured(w.Network)

		err := batch.Append(
			r.SiteID, r.ServerID, r.EndedAt, w.Duration, w.Samples, w.Uptime,
			cpu.Cores, cpu.Load, cpu.Busy.Avg, cpu.Busy.Max, cpu.Iowait.Avg, cpu.Iowait.Max, cpu.Steal.Avg, cpu.Steal.Max,
			memory.Total, memory.AvailableAvg, memory.AvailableMin,
			memory.SwapTotal, memory.SwapUsed, memory.SwappedIn, memory.SwappedOut, memory.OOMKills,
			hasPressure, pressure.CPU.Avg, pressure.CPU.Max,
			pressure.Memory.Avg, pressure.Memory.Max, pressure.MemoryFull.Avg, pressure.MemoryFull.Max,
			pressure.IO.Avg, pressure.IO.Max, pressure.IOFull.Avg, pressure.IOFull.Max,
			hasDisk, disk.Read.Bytes, disk.Read.Peak, disk.Written.Bytes, disk.Written.Peak, disk.Operations, disk.Wait,
			hasNetwork, network.Received.Bytes, network.Received.Peak, network.Sent.Bytes, network.Sent.Peak, network.Faults,
		)
		if err != nil {
			return err
		}
	}

	return batch.Send()
}

func (c *ClickHouse) recordServerFilesystems(ctx context.Context, token string, readings []servers.Reading) error {
	batch, err := c.conn.PrepareBatch(once(ctx, token+"-filesystems"), `INSERT INTO server_filesystems (
		site_id, server_id, path, ended_at, total, available, inodes, inodes_free)`)
	if err != nil {
		return err
	}
	defer batch.Close()

	for _, r := range readings {
		for _, f := range r.Window.Filesystems {
			inodes, _ := measured(f.Inodes)
			free, _ := measured(f.InodesFree)
			if err := batch.Append(r.SiteID, r.ServerID, f.Path, r.EndedAt, f.Total, f.Available, inodes, free); err != nil {
				return err
			}
		}
	}

	return batch.Send()
}

func (c *ClickHouse) recordServerContainers(ctx context.Context, token string, readings []servers.Reading) error {
	batch, err := c.conn.PrepareBatch(once(ctx, token+"-containers"), `INSERT INTO server_containers (
		site_id, server_id, name, ended_at, duration_ms, cpu, memory, memory_limit, oom_kills, restarts)`)
	if err != nil {
		return err
	}
	defer batch.Close()

	for _, r := range readings {
		for _, container := range r.Window.Containers {
			limit, _ := measured(container.Limit)
			err := batch.Append(
				r.SiteID, r.ServerID, container.Name, r.EndedAt, r.Window.Duration,
				container.CPU, container.Memory, limit, container.OOMKills, container.Restarts,
			)
			if err != nil {
				return err
			}
		}
	}

	return batch.Send()
}

// once has ClickHouse skip a block it already took under this token.
func once(ctx context.Context, token string) context.Context {
	return clickhouse.Context(ctx, clickhouse.WithSettings(clickhouse.Settings{
		"insert_deduplication_token": token,
		"async_insert":               0,
	}))
}

// measured is a group of figures with the flag that says whether the server
// has them at all.
func measured[T any](group *T) (T, uint8) {
	if group == nil {
		var none T
		return none, 0
	}

	return *group, 1
}
