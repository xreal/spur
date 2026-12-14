package actions

import (
	"context"
	"errors"
	"sync"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/analytics"
	"app/models"
	"app/services"
	"app/uptime"
)

// A run checks at most monitorsPerRun monitors, probesAtOnce at a time;
// the rest are due again a minute later. A confirmed failure takes up to
// half a minute (a timeout, the 12-second wait, a second timeout), so when
// many shops fail at once a run starts new probes only within
// launchWindow and still ends well before the scheduler's 5-minute lock.
const (
	monitorsPerRun = 500
	probesAtOnce   = 16
	launchWindow   = 3 * time.Minute
)

// CheckMonitors probes every enabled monitor whose check is due and keeps
// what it found: the monitor's state and its incidents in the app
// database, every probe in ClickHouse. A failure counts only once a second
// probe confirms it; a monitor already down is probed once, and the first
// passing probe ends its incident.
func CheckMonitors(ctx context.Context) error {
	now := date.Now(ctx)
	due, err := model.Query[models.Monitor]().
		WhereEq("enabled", true).
		WhereLe("next_check_at", now).
		OrderBy("next_check_at").OrderBy("id").
		Limit(monitorsPerRun).
		Get(ctx)
	if err != nil || len(due) == 0 {
		return err
	}
	if err := claim(ctx, due, now); err != nil {
		return err
	}

	// Each monitor is settled as soon as its probes are done, so one slow
	// shop never holds back the others' state.
	var checks []analytics.UptimeCheck
	for outcome := range probeAll(ctx, services.From(ctx).Uptime, due) {
		monitor := &due[outcome.index]
		var err error
		if outcome.probes == nil {
			err = model.Update(ctx, monitor, db.Values{"next_check_at": now})
		} else if err = settle(ctx, monitor, outcome.probes, now); err == nil {
			checks = append(checks, uptimeChecks(*monitor, outcome.probes)...)
		}
		// A monitor deleted while it was probed has nothing left to keep.
		if _, deleted := errors.AsType[*db.NotFoundError](err); err != nil && !deleted {
			return err
		}
	}

	// The monitors' state is already saved: a ClickHouse outage costs this
	// run's history, never an incident.
	return services.From(ctx).Analytics.RecordUptimeChecks(ctx, "uptime-"+uuid.New().String(), checks)
}

// claim moves every due monitor's next check ahead before probing, so a
// run that outlasts its lock never probes a monitor a second time. Checks
// fall on whole minutes: a run that starts a few seconds late never pushes
// the next one a minute further.
func claim(ctx context.Context, monitors []models.Monitor, now time.Time) error {
	byInterval := map[int][]int64{}
	for _, monitor := range monitors {
		byInterval[monitor.IntervalSeconds] = append(byInterval[monitor.IntervalSeconds], monitor.ID)
	}
	for interval, ids := range byInterval {
		next := now.Truncate(time.Minute).Add(time.Duration(interval) * time.Second)
		if _, err := model.Query[models.Monitor]().WhereIn("id", ids).Update(ctx, db.Values{"next_check_at": next}); err != nil {
			return err
		}
	}

	return nil
}

// outcome is one monitor's probes, or none when the run ran out of time
// before probing it; such a monitor is due again right away.
type outcome struct {
	index  int
	probes []uptime.Probe
}

func probeAll(ctx context.Context, prober *uptime.Prober, monitors []models.Monitor) <-chan outcome {
	outcomes := make(chan outcome, len(monitors))
	go func() {
		defer close(outcomes)
		closing := time.Now().Add(launchWindow)
		slots := make(chan struct{}, probesAtOnce)

		var wg sync.WaitGroup
		for i, monitor := range monitors {
			slots <- struct{}{}
			if time.Now().After(closing) {
				<-slots
				outcomes <- outcome{index: i}
				continue
			}
			wg.Go(func() {
				defer func() { <-slots }()
				outcomes <- outcome{index: i, probes: probe(ctx, prober, monitor)}
			})
		}
		wg.Wait()
	}()

	return outcomes
}

func probe(ctx context.Context, prober *uptime.Prober, monitor models.Monitor) []uptime.Probe {
	if monitor.Status == models.MonitorDown {
		return []uptime.Probe{prober.Probe(ctx, targetOf(monitor))}
	}

	return prober.Verify(ctx, targetOf(monitor))
}

func targetOf(monitor models.Monitor) uptime.Target {
	return uptime.Target{
		URL:            monitor.URL,
		Method:         monitor.Method,
		ExpectedStatus: monitor.ExpectedStatus,
		Keyword:        monitor.Keyword,
		Timeout:        time.Duration(monitor.TimeoutMS) * time.Millisecond,
	}
}

// settle saves what a monitor's probes decided, the last one deciding. A
// page that passed without TLS has no certificate left to expire.
func settle(ctx context.Context, monitor *models.Monitor, probes []uptime.Probe, now time.Time) error {
	decided := probes[len(probes)-1]
	values := db.Values{
		"status":               models.MonitorUp,
		"consecutive_failures": 0,
		"last_checked_at":      now,
		"last_status_code":     nonZero(decided.StatusCode),
		"last_latency_ms":      nil,
	}
	if decided.OK {
		values["last_latency_ms"] = int(decided.Total.Milliseconds())
	} else {
		values["status"] = models.MonitorDown
		values["consecutive_failures"] = monitor.ConsecutiveFailures + len(probes)
	}
	if !decided.CertificateExpires.IsZero() {
		values["tls_expires_at"] = decided.CertificateExpires
	} else if decided.OK {
		values["tls_expires_at"] = nil
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, monitor, values); err != nil {
			return err
		}
		if decided.OK {
			return resolveIncident(ctx, monitor, now)
		}

		return openIncident(ctx, monitor, decided, now)
	})
}

func openIncidents(monitor *models.Monitor) *model.Builder[models.MonitorIncident] {
	return model.Query[models.MonitorIncident]().WhereEq("monitor_id", monitor.ID).WhereNull("resolved_at")
}

func openIncident(ctx context.Context, monitor *models.Monitor, failure uptime.Probe, now time.Time) error {
	open, err := openIncidents(monitor).Exists(ctx)
	if err != nil || open {
		return err
	}

	return model.Create(ctx, &models.MonitorIncident{
		SiteID:     monitor.SiteID,
		MonitorID:  monitor.ID,
		StartedAt:  now,
		Cause:      string(failure.Failure),
		StatusCode: nonZero(failure.StatusCode),
		Detail:     failure.Detail,
	})
}

func resolveIncident(ctx context.Context, monitor *models.Monitor, now time.Time) error {
	_, err := openIncidents(monitor).Update(ctx, db.Values{"resolved_at": now})

	return err
}

func uptimeChecks(monitor models.Monitor, probes []uptime.Probe) []analytics.UptimeCheck {
	checks := make([]analytics.UptimeCheck, len(probes))
	for i, probe := range probes {
		checks[i] = analytics.UptimeCheck{
			SiteID:     uint32(monitor.SiteID),
			MonitorID:  uint32(monitor.ID),
			CheckedAt:  probe.At,
			OK:         probe.OK,
			Retried:    i < len(probes)-1,
			StatusCode: uint16(probe.StatusCode),
			ErrorKind:  string(probe.Failure),
			DNS:        probe.DNS,
			TLS:        probe.TLS,
			TTFB:       probe.TTFB,
			Total:      probe.Total,
		}
	}

	return checks
}

func nonZero(status int) *int {
	if status == 0 {
		return nil
	}

	return new(status)
}
