package feature_test

import (
	"strings"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/actions"
	"app/analytics"
	"app/models"
	"app/servers"
	"app/services"
)

// reportingServer is a server of site 2 whose agent reports whenever told to.
type reportingServer struct {
	alertScene
	server models.Server
	seq    uint64
}

func (s alertScene) server(name string) *reportingServer {
	server, _, err := actions.AddServer(s.Context(), 2, name)
	must(s.t, err)

	return &reportingServer{alertScene: s, server: server}
}

func healthy() servers.Window {
	return servers.Window{
		Duration: 60_000, CPU: servers.CPU{Cores: 4},
		Memory:         servers.Memory{Total: 8 << 30, AvailableAvg: 4 << 30, AvailableMin: 4 << 30},
		Pressure:       &servers.Pressure{},
		Filesystems:    []servers.Filesystem{{Path: "/", Total: 40e9, Available: 20e9}},
		Containers:     []servers.Container{{Name: "shop"}},
		FailedServices: []string{},
	}
}

// reports sends a window for each of the next minutes, evaluating after each.
func (s *reportingServer) reports(minutes int, change func(w *servers.Window)) {
	s.t.Helper()
	for range minutes {
		s.Travel(time.Minute)
		window := healthy()
		s.seq++
		window.Seq = s.seq
		if change != nil {
			change(&window)
		}
		must(s.t, actions.BookServerReport(s.Context(), s.server, servers.Report{
			V: servers.Version, Epoch: uuid.Max(), Clock: date.Now(s.Context()).UnixMilli(), Windows: []servers.Window{window},
		}, date.Now(s.Context())))
		s.evaluate()
	}
}

func TestASilentServerIsAnnouncedAndGrowsUrgent(t *testing.T) {
	scene := alerting(t)
	web := scene.server("web-1")
	scene.server("never-installed")

	web.reports(1, nil)
	scene.after(4 * time.Minute)
	expectChanges(t, scene.changes())
	scene.after(time.Minute)
	expectChanges(t, scene.changes(), "opened: web-1 has gone silent")
	scene.after(10 * time.Minute)

	web.reports(4, nil)
	expectChanges(t, scene.changes(),
		"opened: web-1 has gone silent", "escalated: web-1 has gone silent", "resolved: web-1 reports again")
}

func TestNobodyIsSilentWhileSpurItselfJustStarted(t *testing.T) {
	scene := alerting(t)
	scene.server("web-1").reports(1, nil)

	scene.Travel(time.Hour)
	services.From(scene.Context()).StartedAt = date.Now(scene.Context())
	scene.evaluate()
	scene.after(9 * time.Minute)
	expectChanges(t, scene.changes())

	scene.after(time.Minute)
	expectChanges(t, scene.changes(), "opened: web-1 has gone silent")
}

func TestADiskIsFullByItsShareUnlessPlentyIsLeft(t *testing.T) {
	scene := alerting(t)
	web := scene.server("web-1")

	web.reports(1, func(w *servers.Window) {
		w.Filesystems = []servers.Filesystem{
			{Path: "/", Total: 40e9, Available: 3e9},
			{Path: "/backup", Total: 4e12, Available: 200e9},
			{Path: "/var", Total: 40e9, Available: 20e9, Inodes: new(uint64(1000)), InodesFree: new(uint64(10))},
		}
	})

	expectChanges(t, scene.changes(), "opened: / on web-1 is almost full", "opened: /var on web-1 is almost full")
	first, second := scene.announced()[0], scene.announced()[1]
	if !strings.Contains(first.Detail, "3.0 GB of 40.0 GB") {
		t.Errorf("detail = %q", first.Detail)
	}
	if !strings.Contains(second.Detail, "10 more files") {
		t.Errorf("detail = %q", second.Detail)
	}
}

func TestKilledProcessesNameTheContainersHitWithThem(t *testing.T) {
	scene := alerting(t)
	web := scene.server("web-1")

	web.reports(1, func(w *servers.Window) {
		w.Memory.OOMKills = 1
		w.Containers = []servers.Container{{Name: "shop-php", Restarts: 1}, {Name: "shop-db"}}
	})
	web.reports(14, nil)
	expectChanges(t, scene.changes(), "opened: web-1 ran out of memory")
	if detail := scene.announced()[0].Detail; !strings.Contains(detail, "killed 1 process.") || !strings.Contains(detail, "shop-php") || strings.Contains(detail, "shop-db") {
		t.Errorf("detail = %q", detail)
	}

	web.reports(1, nil)
	expectChanges(t, scene.changes(), "opened: web-1 ran out of memory", "resolved: web-1 has enough memory again")
}

func TestOnlyWorkThatStandsStillIsStrain(t *testing.T) {
	scene := alerting(t)
	busy, stalled, old := scene.server("busy"), scene.server("stalled"), scene.server("old-kernel")

	for range 10 {
		busy.reports(1, func(w *servers.Window) { w.CPU.Busy.Avg, w.CPU.Load = 9900, 1600 })
		stalled.Travel(-time.Minute)
		stalled.reports(1, func(w *servers.Window) { w.Pressure.MemoryFull.Avg = 1500 })
		old.Travel(-time.Minute)
		old.reports(1, func(w *servers.Window) { w.Pressure, w.Memory.AvailableAvg = nil, 200<<20 })
	}

	expectChanges(t, scene.changes(), "opened: stalled is short of memory", "opened: old-kernel is short of memory")
}

func TestAServiceHasFailedOnceItStaysDown(t *testing.T) {
	scene := alerting(t)
	web := scene.server("web-1")
	down := func(w *servers.Window) { w.FailedServices = []string{"mariadb.service"} }

	web.reports(1, down)
	web.reports(1, nil)
	expectChanges(t, scene.changes())

	web.reports(2, down)
	web.reports(3, nil)
	expectChanges(t, scene.changes(),
		"opened: mariadb.service failed on web-1", "resolved: mariadb.service on web-1 is no longer failed")
}

func TestAContainerThatKeepsRestartingIsAnnounced(t *testing.T) {
	scene := alerting(t)
	web := scene.server("web-1")
	long := strings.Repeat("worker-", 12)

	web.reports(1, nil)
	web.reports(3, func(w *servers.Window) { w.Containers = []servers.Container{{Name: long, Restarts: 1}, {Name: "shop"}} })

	expectChanges(t, scene.changes(), "opened: "+long+" keeps restarting on web-1")
}

func TestDataLeavingWithoutVisitorsIsAnnounced(t *testing.T) {
	const gigabyte = 1 << 30
	for name, c := range map[string]struct {
		traffic analytics.Outbound
		alerts  int
	}{
		"far more than ever":    {analytics.Outbound{Sent: 5 * gigabyte, Usual: gigabyte, Visits: 100, UsualVisits: 90}, 1},
		"a rush of visitors":    {analytics.Outbound{Sent: 5 * gigabyte, Usual: gigabyte, Visits: 400, UsualVisits: 90}, 0},
		"much, but as always":   {analytics.Outbound{Sent: 5 * gigabyte, Usual: 4 * gigabyte, Visits: 100, UsualVisits: 90}, 0},
		"little, but new to it": {analytics.Outbound{Sent: gigabyte / 2, Usual: 1, Visits: 100, UsualVisits: 90}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			scene := alerting(t)
			web := scene.server("web-1")
			web.reports(1, nil)
			c.traffic.ServerID = uint32(web.server.ID)
			scene.analytics.traffic = []analytics.Outbound{c.traffic}

			scene.TravelTo(monday9.Add(time.Hour))
			web.reports(0, nil)
			must(t, model.Update(scene.Context(), &web.server, map[string]any{"last_seen_at": date.Now(scene.Context())}))
			scene.evaluate()

			if len(scene.announced()) != c.alerts {
				t.Errorf("announced %q, want %d", scene.changes(), c.alerts)
			}
		})
	}
}
