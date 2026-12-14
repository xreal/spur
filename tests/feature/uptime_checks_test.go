package feature_test

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
	"app/services"
	"app/tests"
	"app/uptime"
)

// shop answers 200 until told how many of the next requests fail.
type shop struct {
	*httptest.Server
	failing atomic.Int32
}

func newShop(t *testing.T) *shop {
	s := &shop{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if s.failing.Add(-1) >= 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		s.failing.Store(0)
		_, _ = w.Write([]byte("Clay & Crema"))
	}))
	t.Cleanup(s.Close)

	return s
}

func checking(t *testing.T) (*laraveltest.Client, *fakeAnalytics) {
	client := tests.New(t)
	client.FreezeSecond()
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	services.From(client.Context()).Uptime = uptime.NewProber(uptime.Options{
		Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")},
	})
	memberOfSecondSite(t, client)

	return client, fake
}

func watch(t *testing.T, client *laraveltest.Client, url string) models.Monitor {
	monitor := models.Monitor{
		SiteID: 2, Name: "Home", URL: url, Method: http.MethodGet, Keyword: "Crema",
		IntervalSeconds: 60, TimeoutMS: 2000, Enabled: true, NextCheckAt: date.Now(client.Context()),
	}
	must(t, model.Create(client.Context(), &monitor))

	return monitor
}

func check(t *testing.T, client *laraveltest.Client, monitor models.Monitor) (models.Monitor, []models.MonitorIncident) {
	t.Helper()
	must(t, actions.CheckMonitors(client.Context()))
	checked, err := model.Find[models.Monitor](client.Context(), monitor.ID)
	must(t, err)
	incidents, err := model.Query[models.MonitorIncident]().WhereEq("monitor_id", monitor.ID).OrderBy("id").Get(client.Context())
	must(t, err)

	return checked, incidents
}

func TestAConfirmedFailureOpensAnIncidentUntilThePageAnswersAgain(t *testing.T) {
	client, fake := checking(t)
	shop := newShop(t)
	monitor := watch(t, client, shop.URL)
	start := date.Now(client.Context())

	monitor, incidents := check(t, client, monitor)
	if monitor.Status != models.MonitorUp || len(incidents) != 0 || len(fake.checks) != 1 || !fake.checks[0].OK {
		t.Fatalf("healthy: %+v, %+v, %+v", monitor, incidents, fake.checks)
	}
	if !monitor.NextCheckAt.Equal(start.Truncate(time.Minute).Add(time.Minute)) || monitor.LastLatencyMS == nil {
		t.Errorf("next check at %s, latency %v", monitor.NextCheckAt, monitor.LastLatencyMS)
	}

	client.Travel(time.Minute)
	shop.failing.Store(10)
	fake.checks = nil
	monitor, incidents = check(t, client, monitor)
	if monitor.Status != models.MonitorDown || monitor.ConsecutiveFailures != 2 || len(incidents) != 1 {
		t.Fatalf("down: %+v, %+v", monitor, incidents)
	}
	if incident := incidents[0]; incident.Cause != "status" || *incident.StatusCode != 503 || incident.ResolvedAt != nil || incident.SiteID != 2 {
		t.Errorf("incident: %+v", incident)
	}
	if len(fake.checks) != 2 || !fake.checks[0].Retried || fake.checks[1].Retried || fake.checks[1].ErrorKind != "status" {
		t.Errorf("a confirmed failure records both probes, the first retried: %+v", fake.checks)
	}

	client.Travel(time.Minute)
	fake.checks = nil
	monitor, incidents = check(t, client, monitor)
	if monitor.ConsecutiveFailures != 3 || len(incidents) != 1 || len(fake.checks) != 1 {
		t.Errorf("still down is probed once and keeps its incident: %+v, %d incidents, %d probes", monitor, len(incidents), len(fake.checks))
	}

	client.Travel(time.Minute)
	shop.failing.Store(0)
	monitor, incidents = check(t, client, monitor)
	if monitor.Status != models.MonitorUp || monitor.ConsecutiveFailures != 0 {
		t.Errorf("recovered: %+v", monitor)
	}
	if len(incidents) != 1 || incidents[0].ResolvedAt == nil || !incidents[0].ResolvedAt.Equal(date.Now(client.Context())) {
		t.Errorf("the incident ends with the passing check: %+v", incidents)
	}
}

func TestASingleFailedProbeIsNoOutage(t *testing.T) {
	client, fake := checking(t)
	shop := newShop(t)
	monitor := watch(t, client, shop.URL)
	shop.failing.Store(1)

	monitor, incidents := check(t, client, monitor)

	if monitor.Status != models.MonitorUp || len(incidents) != 0 {
		t.Errorf("a blip: %+v, %+v", monitor, incidents)
	}
	if len(fake.checks) != 2 || fake.checks[0].OK || !fake.checks[1].OK {
		t.Errorf("probes: %+v", fake.checks)
	}
}

func TestOnlyDueAndRunningMonitorsAreChecked(t *testing.T) {
	client, fake := checking(t)
	shop := newShop(t)
	due := watch(t, client, shop.URL)
	later := watch(t, client, shop.URL)
	paused := watch(t, client, shop.URL)
	must(t, model.Update(client.Context(), &later, map[string]any{"next_check_at": date.Now(client.Context()).Add(time.Minute)}))
	must(t, model.Update(client.Context(), &paused, map[string]any{"enabled": false}))

	check(t, client, due)

	if len(fake.checks) != 1 || fake.checks[0].MonitorID != uint32(due.ID) {
		t.Errorf("checked %+v, want only monitor %d", fake.checks, due.ID)
	}
}

func TestAMonitorPointedAtThePrivateNetworkFailsAsBlocked(t *testing.T) {
	client, _ := checking(t)
	services.From(client.Context()).Uptime = uptime.NewProber(uptime.Options{})
	monitor := watch(t, client, newShop(t).URL)

	monitor, incidents := check(t, client, monitor)

	if monitor.Status != models.MonitorDown || len(incidents) != 1 || incidents[0].Cause != "blocked" {
		t.Errorf("blocked: %+v, %+v", monitor, incidents)
	}
}
