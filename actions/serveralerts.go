package actions

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/servers"
	"app/services"
)

// What makes a server's figures worth a message. High CPU, load and used
// swap are none: a busy server is doing its job. Tasks that stand still, a
// disk about to fill and killed processes are what a shop's visitors feel.
const (
	silentCritical = 15 * time.Minute

	// A tenth of a large disk is still plenty of room.
	diskWarning  = 0.10
	diskCritical = 0.03
	diskPlenty   = 50 << 30

	killedWithin  = 15 * time.Minute
	restartsLoop  = 3
	strainWindow  = 10 * time.Minute
	strainMinutes = 8

	// Shares of the time in basis points.
	memoryStalled = 1000
	diskStalled   = 3000
	cpuStalled    = 6000
	memoryLeft    = 0.05

	outboundFactor = 3
	outboundLeast  = 1 << 30
)

// watchedServer is a server that has reported, with its latest window and
// those of the last quarter of an hour, oldest first. They come from the
// app's own database, so its alerts keep working while ClickHouse is down.
type watchedServer struct {
	models.Server
	latest servers.Window
	recent []recentWindow
}

type recentWindow struct {
	servers.Window
	endedAt time.Time
}

func (s watchedServer) since(at time.Time) []servers.Window {
	var windows []servers.Window
	for _, window := range s.recent {
		if window.endedAt.After(at) {
			windows = append(windows, window.Window)
		}
	}

	return windows
}

// facts start every server alert, with what else its message needs.
func (s watchedServer) facts(more map[string]string) map[string]string {
	facts := map[string]string{"server": s.Name}
	for key, value := range more {
		facts[key] = value
	}

	return facts
}

// subject names one trouble of a server within the 64 characters an alert
// has for it.
func (s watchedServer) subject(what string) string {
	subject := fmt.Sprintf("server:%d", s.ID)
	if what != "" {
		subject += ":" + what
	}
	if len(subject) > 64 {
		subject = subject[:47] + ":" + models.HashAPIToken(subject)[:16]
	}

	return subject
}

func watchedServers(ctx context.Context, site alertSite, now time.Time) ([]watchedServer, error) {
	reporting, err := model.Query[models.Server]().WhereEq("site_id", site.ID).WhereNotNull("latest").OrderBy("id").Get(ctx)
	if err != nil || len(reporting) == 0 {
		return nil, err
	}

	rows, err := db.Table("server_outbox").
		WhereEq("site_id", site.ID).
		WhereGt("ended_at", now.Add(-killedWithin)).
		OrderBy("ended_at").
		Select("site_id", "server_id", "ended_at", "reading").
		Get[bookedWindow](ctx)
	if err != nil {
		return nil, err
	}
	recent := map[int64][]recentWindow{}
	for _, row := range rows {
		window, err := row.window()
		if err != nil {
			return nil, err
		}
		recent[int64(row.ServerID)] = append(recent[int64(row.ServerID)], recentWindow{Window: window, endedAt: row.EndedAt})
	}

	watched := make([]watchedServer, len(reporting))
	for i, server := range reporting {
		watched[i] = watchedServer{Server: server, latest: server.Latest.V, recent: recent[server.ID]}
	}

	return watched, nil
}

// serverRule is a rule that looks at one server at a time.
func serverRule(name string, settle time.Duration, trouble func(s watchedServer, now time.Time) map[string]condition) rule {
	return rule{
		name:   name,
		settle: settle,
		screen: "servers",
		firing: func(ctx context.Context, site alertSite, now time.Time) (map[string]condition, error) {
			watched, err := watchedServers(ctx, site, now)
			if err != nil {
				return nil, err
			}

			firing := map[string]condition{}
			for _, server := range watched {
				for what, condition := range trouble(server, now) {
					condition.facts = server.facts(condition.facts)
					firing[server.subject(what)] = condition
				}
			}

			return firing, nil
		},
	}
}

func (r rule) saying(describe, recovery func(facts map[string]string, alert models.Alert, site alertSite) (string, string)) rule {
	r.describe = func(alert models.Alert, site alertSite) (string, string) { return describe(alert.Facts.V, alert, site) }
	r.recovery = func(alert models.Alert, site alertSite) (string, string) { return recovery(alert.Facts.V, alert, site) }

	return r
}

func (r rule) afterCatchingUp() rule {
	r.catchesUp = true

	return r
}

var serverSilent = serverRule("server_silent", 2*time.Minute, func(s watchedServer, now time.Time) map[string]condition {
	if s.Status(now) != models.ServerSilent {
		return nil
	}
	level := models.Warning
	if now.Sub(*s.LastSeenAt) >= silentCritical {
		level = models.Critical
	}

	return map[string]condition{"": {level: level, facts: map[string]string{"since": s.LastSeenAt.UTC().Format(time.RFC3339)}}}
}).afterCatchingUp().saying(
	func(facts map[string]string, _ models.Alert, site alertSite) (string, string) {
		return facts["server"] + " has gone silent",
			fmt.Sprintf("Its last report came %s. The server is down, cut off from the network, or its agent stopped.", clock(site, facts["since"]))
	},
	func(facts map[string]string, alert models.Alert, _ alertSite) (string, string) {
		return facts["server"] + " reports again", fmt.Sprintf("It was silent for %s.", lasted(facts["since"], *alert.ClearedAt))
	},
)

var serverDiskFull = serverRule("server_disk_full", 10*time.Minute, func(s watchedServer, _ time.Time) map[string]condition {
	full := map[string]condition{}
	for _, disk := range s.latest.Filesystems {
		if level := shortage(disk.Available, disk.Total); level != "" && disk.Available < diskPlenty {
			full["disk:"+disk.Path] = condition{level: level, facts: map[string]string{
				"path": disk.Path,
				"left": fmt.Sprintf("%s of %s", bytesOf(disk.Available), bytesOf(disk.Total)),
			}}
			continue
		}
		if disk.Inodes == nil || disk.InodesFree == nil {
			continue
		}
		if level := shortage(*disk.InodesFree, *disk.Inodes); level != "" {
			full["disk:"+disk.Path] = condition{level: level, facts: map[string]string{
				"path":  disk.Path,
				"files": fmt.Sprint(*disk.InodesFree),
			}}
		}
	}

	return full
}).saying(
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		headline := fmt.Sprintf("%s on %s is almost full", facts["path"], facts["server"])
		if files, ok := facts["files"]; ok {
			return headline, fmt.Sprintf("There is room for only %s more files, whatever their size. Look for a folder with countless small ones, such as sessions or caches.", files)
		}

		return headline, fmt.Sprintf("%s are left. Once it is full, databases stop writing and orders are lost.", facts["left"])
	},
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		return fmt.Sprintf("%s on %s has room again", facts["path"], facts["server"]), "At least a tenth of it is free."
	},
)

var serverOutOfMemory = serverRule("server_out_of_memory", 0, func(s watchedServer, now time.Time) map[string]condition {
	var kills uint32
	var affected []string
	for _, window := range s.since(now.Add(-killedWithin)) {
		kills += window.Memory.OOMKills
		if window.Memory.OOMKills == 0 {
			continue
		}
		for _, container := range window.Containers {
			if container.OOMKills > 0 || container.Restarts > 0 {
				affected = append(affected, container.Name)
			}
		}
	}
	if kills == 0 {
		return nil
	}
	slices.Sort(affected)

	return map[string]condition{"memory": {level: models.Critical, facts: map[string]string{
		"kills":      fmt.Sprint(kills),
		"containers": strings.Join(slices.Compact(affected), ", "),
	}}}
}).saying(
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		detail := "Memory ran out, on the server or within a container's limit, and the kernel killed " + counted(facts["kills"], "process", "processes") + "."
		if facts["containers"] != "" {
			detail += " Affected at the same time: " + facts["containers"] + "."
		}

		return facts["server"] + " ran out of memory", detail
	},
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		return facts["server"] + " has enough memory again", "Nothing was killed for 15 minutes."
	},
)

// serverStrained goes by the pressure the kernel measures: how long work
// stood still. Only memory has a stand-in for kernels that don't.
var serverStrained = serverRule("server_strained", 10*time.Minute, func(s watchedServer, now time.Time) map[string]condition {
	windows := s.since(now.Add(-strainWindow))
	if len(windows) < strainMinutes {
		return nil
	}

	var memory, disk, cpu, available, total float64
	for _, window := range windows {
		available += float64(window.Memory.AvailableAvg)
		total += float64(window.Memory.Total)
		if window.Pressure != nil {
			memory += float64(window.Pressure.MemoryFull.Avg)
			disk += float64(window.Pressure.IOFull.Avg)
			cpu += float64(window.Pressure.CPU.Avg)
		}
	}
	count := float64(len(windows))

	strained := map[string]condition{}
	strain := func(resource string, level models.AlertLevel, stalled float64) {
		strained["strain:"+resource] = condition{level: level, facts: map[string]string{"resource": resource, "share": percent(stalled / 10_000)}}
	}
	switch {
	case memory/count >= memoryStalled:
		strain("memory", models.Critical, memory/count)
	case windows[0].Pressure == nil && available < memoryLeft*total:
		strained["strain:memory"] = condition{level: models.Warning, facts: map[string]string{"resource": "memory", "left": percent(available / total)}}
	}
	if disk/count >= diskStalled {
		strain("disk", models.Warning, disk/count)
	}
	if cpu/count >= cpuStalled {
		strain("CPU", models.Warning, cpu/count)
	}

	return strained
}).saying(
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		headline := fmt.Sprintf("%s is short of %s", facts["server"], facts["resource"])
		if facts["resource"] == "disk" {
			headline = facts["server"] + " waits for its disk"
		}
		if left, ok := facts["left"]; ok {
			return headline, fmt.Sprintf("Only %s%% of its memory was available over the last 10 minutes.", left)
		}

		return headline, fmt.Sprintf("Work stood still for %s%% of the last 10 minutes, and the shop gets slower with it.", facts["share"])
	},
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		return facts["server"] + " keeps up again", "Hardly any work stood still for the last 10 minutes."
	},
)

// serviceFailed waits for a second report, so a service that systemd just
// restarts is no alert.
var serviceFailed = serverRule("service_failed", 2*time.Minute, func(s watchedServer, _ time.Time) map[string]condition {
	if len(s.recent) < 2 {
		return nil
	}

	failed := map[string]condition{}
	before := s.recent[len(s.recent)-2].FailedServices
	for _, service := range s.latest.FailedServices {
		if slices.Contains(before, service) {
			failed["service:"+service] = condition{level: models.Warning, facts: map[string]string{"service": service}}
		}
	}

	return failed
}).saying(
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		return fmt.Sprintf("%s failed on %s", facts["service"], facts["server"]),
			fmt.Sprintf("systemd gave up on it. See why on the server: journalctl -u %s", facts["service"])
	},
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		return fmt.Sprintf("%s on %s is no longer failed", facts["service"], facts["server"]), "It runs again, or its failure was reset."
	},
)

var containerRestarting = serverRule("container_restarting", 5*time.Minute, func(s watchedServer, now time.Time) map[string]condition {
	restarts := map[string]uint32{}
	for _, window := range s.since(now.Add(-killedWithin)) {
		for _, container := range window.Containers {
			restarts[container.Name] += container.Restarts
		}
	}

	looping := map[string]condition{}
	for name, count := range restarts {
		if count >= restartsLoop {
			looping["container:"+name] = condition{level: models.Critical, facts: map[string]string{"container": name, "restarts": fmt.Sprint(count)}}
		}
	}

	return looping
}).saying(
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		return fmt.Sprintf("%s keeps restarting on %s", facts["container"], facts["server"]),
			fmt.Sprintf("Docker restarted it %s times within 15 minutes. See why on the server: docker logs %s", facts["restarts"], facts["container"])
	},
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		return facts["container"] + " stays up again", fmt.Sprintf("It restarted fewer than %d times in the last 15 minutes.", restartsLoop)
	},
)

// unusualOutbound is a hint, not an intrusion detector: it sees volume, not
// where the data went, and a new backup looks just the same.
var unusualOutbound = rule{
	name:   "unusual_outbound",
	every:  time.Hour,
	screen: "servers",
	firing: func(ctx context.Context, site alertSite, now time.Time) (map[string]condition, error) {
		watched, err := watchedServers(ctx, site, now)
		if err != nil || len(watched) == 0 {
			return nil, err
		}
		outbound, err := services.From(ctx).Analytics.Outbound(ctx, uint32(site.ID), now)
		if err != nil {
			return nil, err
		}

		firing := map[string]condition{}
		for _, traffic := range outbound {
			i := slices.IndexFunc(watched, func(s watchedServer) bool { return s.ID == int64(traffic.ServerID) })
			if i < 0 || !unusual(traffic.Sent, traffic.Usual, traffic.Visits, traffic.UsualVisits) {
				continue
			}
			firing[watched[i].subject("outbound")] = condition{level: models.Warning, facts: watched[i].facts(map[string]string{
				"sent":  bytesOf(traffic.Sent),
				"usual": bytesOf(traffic.Usual),
			})}
		}

		return firing, nil
	},
}.saying(
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		return facts["server"] + " sends unusually much data",
			fmt.Sprintf("%s left it within an hour, against %s at most around this time of day in the last four weeks, and the shop had no rush of visitors. A new backup or export explains it; if there is none, find out what is leaving.", facts["sent"], facts["usual"])
	},
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		return facts["server"] + " sends as much as usual again", "The last hour was back within what is normal for this time of day."
	},
)

func unusual(sent, usual, visits uint64, usualVisits float64) bool {
	rush := float64(visits) >= 2*max(usualVisits, 1)

	return sent >= outboundLeast && sent >= outboundFactor*usual && !rush
}

func shortage(left, total uint64) models.AlertLevel {
	switch share := float64(left) / float64(max(total, 1)); {
	case total == 0 || share >= diskWarning:
		return ""
	case share >= diskCritical:
		return models.Warning
	default:
		return models.Critical
	}
}

func counted(count, one, many string) string {
	return count + " " + cmp.Or(map[string]string{"1": one}[count], many)
}

var byteUnits = []string{"B", "KB", "MB", "GB", "TB", "PB"}

// bytesOf writes a size the way disks are sold and dashboards show them, in
// steps of 1000.
func bytesOf(size uint64) string {
	value, unit := float64(size), 0
	for value >= 1000 && unit < len(byteUnits)-1 {
		value, unit = value/1000, unit+1
	}
	if unit == 0 || value >= 100 {
		return strconv.FormatFloat(math.Round(value), 'f', 0, 64) + " " + byteUnits[unit]
	}

	return strconv.FormatFloat(value, 'f', 1, 64) + " " + byteUnits[unit]
}
