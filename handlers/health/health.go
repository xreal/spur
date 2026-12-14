// Package health renders whether a site is up, fast enough and fully
// connected: its uptime monitors, the web vitals its visitors measured and
// the state of its tracking and order webhooks.
package health

import (
	"context"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/analytics"
	"app/handlers/admin"
	"app/models"
	"app/services"
)

// Uptime looks back over its own 90 days whatever the period, like the
// status pages merchants know. A page counts among the slowest from 100
// measured loads, so a few unlucky ones never rank it.
const (
	historyDays  = 90
	MaxMonitors  = 5
	pageSamples  = 100
	slowestPages = 10
	incidentsMax = 50
)

type healthQuery struct {
	Device string `json:"device"`
}

// Uptime is each monitor's availability over the last 90 days, and its
// response times in the period the page asks for.
type Uptime struct {
	Period  analytics.Period           `json:"period"`
	History []analytics.MonitorUptime  `json:"history"`
	Latency []analytics.MonitorLatency `json:"latency"`
}

// Index renders Health. The monitors and their incidents come from the app
// database with the page; each ClickHouse report loads in its own deferred
// group, so the device filter reloads the vitals alone and the slow speed
// report never holds up the rest.
func Index(r *web.Request) *web.Response {
	query, err := r.Query[healthQuery]()
	if err != nil {
		return web.Fail(err)
	}

	scope := admin.From(r)
	site, period := scope.Site, scope.Period
	filter := analytics.VitalsFilter{Device: analytics.Device(query.Device)}.Normalized()
	history := scope.LastDays(historyDays)
	clickhouse := services.From(r).Analytics

	monitors, err := model.Query[models.Monitor]().WhereEq("site_id", site.ID).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	incidents, err := model.Query[models.MonitorIncident]().
		WhereEq("site_id", site.ID).
		WhereGroup(func(q *model.Builder[models.MonitorIncident]) *model.Builder[models.MonitorIncident] {
			return q.WhereNull("resolved_at").OrWhereGe("started_at", scope.Now.AddDate(0, 0, -historyDays))
		}).
		OrderByDesc("started_at").OrderByDesc("id").
		Limit(incidentsMax).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Health", inertia.Props{
		"monitors":    monitors,
		"incidents":   inZone(incidents, scope.Now.Location()),
		"maxMonitors": MaxMonitors,
		"device":      filter.Device,
		"uptime": inertia.Defer(func(ctx context.Context) (Uptime, error) {
			return readUptime(ctx, clickhouse, site.ID, history, period)
		}, "uptime").Rescue(),
		"vitals": inertia.Defer(func(ctx context.Context) (analytics.VitalsSummary, error) {
			return clickhouse.VitalsSummary(ctx, site.ID, period, filter)
		}, "vitals").Rescue(),
		"pages": inertia.Defer(func(ctx context.Context) (SlowPages, error) {
			pages, err := clickhouse.SlowestPages(ctx, site.ID, period, filter, pageSamples, slowestPages)
			return SlowPages{Period: period, Filter: filter, MinSamples: pageSamples, Pages: pages}, err
		}, "vitals").Rescue(),
		"speed": inertia.Defer(func(ctx context.Context) (analytics.SpeedConversion, error) {
			return clickhouse.SpeedConversion(ctx, site.ID, period, filter)
		}, "speed").Rescue(),
		"tracking": inertia.Defer(func(ctx context.Context) (Tracking, error) {
			return readTracking(ctx, clickhouse, site.ID, period)
		}, "tracking").Rescue(),
	})
}

// Incident is an incident with the site's day it began on, the day its
// Overview link opens.
type Incident struct {
	models.MonitorIncident
	Day date.Date `json:"day"`
}

func inZone(incidents []models.MonitorIncident, zone *time.Location) []Incident {
	days := make([]Incident, len(incidents))
	for i, incident := range incidents {
		days[i] = Incident{MonitorIncident: incident, Day: date.Of(incident.StartedAt.In(zone))}
	}

	return days
}

func readUptime(ctx context.Context, clickhouse services.Analytics, siteID uint32, history, period analytics.Period) (Uptime, error) {
	var (
		days       []analytics.MonitorUptime
		latency    analytics.UptimeLatency
		errHistory error
		errLatency error
		wg         sync.WaitGroup
	)
	wg.Go(func() {
		days, errHistory = clickhouse.UptimeHistory(ctx, siteID, history)
	})
	wg.Go(func() {
		latency, errLatency = clickhouse.UptimeLatency(ctx, siteID, period)
	})
	wg.Wait()
	if errHistory != nil {
		return Uptime{}, errHistory
	}
	if errLatency != nil {
		return Uptime{}, errLatency
	}

	return Uptime{Period: period, History: days, Latency: latency.Monitors}, nil
}

// SlowPages are the slowest pages with the filter and the period they were
// read for, and how many loads a page needs to be ranked.
type SlowPages struct {
	Period     analytics.Period       `json:"period"`
	Filter     analytics.VitalsFilter `json:"filter"`
	MinSamples uint64                 `json:"minSamples"`
	Pages      []analytics.PageVitals `json:"pages"`
}

// Tracking is whether events and orders reach Spur: the tracker's visitors
// and consent from ClickHouse, and the order webhooks from the app
// database. Orders booked but not yet in ClickHouse are Pending; Retrying
// counts those whose flush already failed.
type Tracking struct {
	analytics.Tracking
	Webhooks Webhooks `json:"webhooks"`
}

type Webhooks struct {
	Providers    []string   `json:"providers"`
	LastDelivery *time.Time `json:"lastDelivery"`
	Pending      int        `json:"pending"`
	Retrying     int        `json:"retrying"`
}

func readTracking(ctx context.Context, clickhouse services.Analytics, siteID uint32, period analytics.Period) (Tracking, error) {
	var (
		tracking    analytics.Tracking
		webhooks    Webhooks
		errTracking error
		errWebhooks error
		wg          sync.WaitGroup
	)
	wg.Go(func() {
		tracking, errTracking = clickhouse.Tracking(ctx, siteID, period)
	})
	wg.Go(func() {
		webhooks, errWebhooks = readWebhooks(ctx, siteID)
	})
	wg.Wait()
	if errTracking != nil {
		return Tracking{}, errTracking
	}

	return Tracking{Tracking: tracking, Webhooks: webhooks}, errWebhooks
}

// Deliveries are remembered for 35 days; an older last one reads as none.
func readWebhooks(ctx context.Context, siteID uint32) (Webhooks, error) {
	var webhooks Webhooks
	var err error

	webhooks.Providers, err = db.Table("webhook_endpoints").WhereEq("site_id", siteID).OrderBy("provider").Pluck[string](ctx, "provider")
	if err != nil {
		return Webhooks{}, err
	}
	webhooks.LastDelivery, err = db.Table("webhook_seen").WhereEq("site_id", siteID).Max[*time.Time](ctx, "seen_at")
	if err != nil {
		return Webhooks{}, err
	}
	type outboxCounts struct {
		Pending  int `db:"pending"`
		Retrying int `db:"retrying"`
	}
	outbox, err := db.Table("webhook_outbox").
		WhereEq("site_id", siteID).
		WhereNull("flushed_at").
		SelectRaw("count(*) as pending, coalesce(sum(case when attempts > 0 then 1 else 0 end), 0) as retrying").
		First[outboxCounts](ctx)
	webhooks.Pending, webhooks.Retrying = outbox.Pending, outbox.Retrying

	return webhooks, err
}
