package actions

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/notification"

	"app/models"
	"app/notifications"
	"app/services"
)

// A shop counts as missing orders once the hours that usually bring at
// least ordersExpected of them brought none; fewer would be ordinary luck.
// A conversion drop needs a day of conversionVisits visits that the usual
// rate would have turned into conversionBuys purchases or more.
const (
	ordersWindow     = 3
	ordersExpected   = 5.0
	conversionVisits = 200
	conversionBuys   = 10.0
	conversionDrop   = 0.3
	tlsWarning       = 14 * 24 * time.Hour
	tlsCritical      = 3 * 24 * time.Hour
)

// condition is a subject in trouble right now, at a level and with the
// facts its messages are written from.
type condition struct {
	level models.AlertLevel
	facts map[string]string
}

// rule watches one kind of trouble. It runs every minute unless every
// says otherwise; a condition must stay gone for settle before its
// recovery is announced, so a page that flaps is one alert, not ten. A rule
// that catchesUp goes by who hasn't called, so it waits after Spur itself
// was away until everyone had the time to.
type rule struct {
	name      string
	every     time.Duration
	settle    time.Duration
	catchesUp bool
	screen    string
	firing    func(ctx context.Context, site alertSite, now time.Time) (map[string]condition, error)
	describe  func(alert models.Alert, site alertSite) (headline, detail string)
	recovery  func(alert models.Alert, site alertSite) (headline, detail string)
}

const catchUp = 10 * time.Minute

func (r rule) due(now, startedAt time.Time) bool {
	if r.catchesUp && now.Sub(startedAt) < catchUp {
		return false
	}

	return r.every == 0 || now.Truncate(time.Minute).Equal(now.Truncate(r.every))
}

var rules = []rule{
	monitorDown, certificateExpiring, missingOrders, conversionDropped,
	serverSilent, serverDiskFull, serverOutOfMemory, serverStrained, serviceFailed, containerRestarting, unusualOutbound,
	jobMissed, jobFailed, jobOutside,
}

type alertSite struct {
	ID       int64  `db:"id"`
	Name     string `db:"name"`
	Timezone string `db:"timezone"`
	zone     *time.Location
}

func (s alertSite) local(at time.Time) time.Time {
	return at.In(s.zone)
}

// EvaluateAlerts reads every rule for every site that has somewhere to
// send alerts, and announces what changed: an alert that opened or grew
// more urgent, and one that is over. A rule whose read fails leaves its
// alerts as they are; a failed read never looks like a recovery.
func EvaluateAlerts(ctx context.Context) error {
	now := date.Now(ctx)
	sites, err := alertingSites(ctx)
	if err != nil {
		return err
	}

	var failed []error
	for _, site := range sites {
		channels, err := model.Query[models.AlertChannel]().WhereEq("site_id", site.ID).OrderBy("id").Get(ctx)
		if err != nil {
			return err
		}
		for _, rule := range rules {
			if !rule.due(now, services.From(ctx).StartedAt) {
				continue
			}
			firing, err := rule.firing(ctx, site, now)
			if err != nil {
				failed = append(failed, fmt.Errorf("alerts: %s of site %d: %w", rule.name, site.ID, err))
				continue
			}
			if err := reconcile(ctx, rule, site, channels, firing, now); err != nil {
				return err
			}
		}
	}

	return errors.Join(failed...)
}

func alertingSites(ctx context.Context) ([]alertSite, error) {
	sites, err := db.Table("sites").
		WhereIn("id", db.Table("alert_channels").Select("site_id")).
		Select("id", "name", "timezone").
		OrderBy("id").
		Get[alertSite](ctx)
	if err != nil {
		return nil, err
	}
	for i := range sites {
		if sites[i].zone, err = time.LoadLocation(sites[i].Timezone); err != nil {
			return nil, err
		}
	}

	return sites, nil
}

// reconcile moves the rule's open alerts of a site to what is firing now.
// Every change commits together with its announcement: one that cannot be
// queued leaves the alert as it was, to be tried again next minute.
func reconcile(ctx context.Context, rule rule, site alertSite, channels []models.AlertChannel, firing map[string]condition, now time.Time) error {
	open, err := model.Query[models.Alert]().
		WhereEq("site_id", site.ID).
		WhereEq("rule", rule.name).
		WhereNull("resolved_at").
		Get(ctx)
	if err != nil {
		return err
	}

	run := alertRun{rule: rule, site: site, channels: channels, now: now}
	bySubject := make(map[string]models.Alert, len(open))
	for _, alert := range open {
		bySubject[alert.Subject] = alert
		if _, still := firing[alert.Subject]; !still {
			if err := db.Transaction(ctx, func(ctx context.Context) error { return run.clear(ctx, alert) }); err != nil {
				return err
			}
		}
	}
	for _, subject := range slices.Sorted(maps.Keys(firing)) {
		alert, isOpen := bySubject[subject]
		err := db.Transaction(ctx, func(ctx context.Context) error {
			if !isOpen {
				return run.open(ctx, subject, firing[subject])
			}

			return run.keep(ctx, alert, firing[subject])
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// alertRun is one rule's pass over one site's alerts.
type alertRun struct {
	rule     rule
	site     alertSite
	channels []models.AlertChannel
	now      time.Time
}

func (run alertRun) open(ctx context.Context, subject string, condition condition) error {
	alert := models.Alert{
		SiteID:   run.site.ID,
		Rule:     run.rule.name,
		Subject:  subject,
		Level:    condition.level,
		Facts:    db.NewJSON(condition.facts),
		OpenedAt: run.now,
	}
	if err := model.Create(ctx, &alert); err != nil {
		return err
	}

	return run.announce(ctx, alert, notifications.Opened)
}

// keep continues an open alert. A level above the announced one is
// announced again; a condition that came back before its recovery was
// announced continues silently, as nobody heard it was over. A silenced
// alert takes on a new level quietly and, once its silence ends while it
// goes on, is announced once more.
func (run alertRun) keep(ctx context.Context, alert models.Alert, condition condition) error {
	changes := db.Values{}
	if alert.ClearedAt != nil {
		changes["cleared_at"] = nil
	}
	escalated := condition.level.Above(alert.Level)
	if escalated {
		changes["level"] = condition.level
		changes["facts"] = db.NewJSON(condition.facts)
	}

	var change notifications.Change
	switch {
	case alert.Silenced(run.now):
	case alert.SilencedUntil != nil:
		changes["silenced_until"] = nil
		change = notifications.Reminded
	case escalated:
		change = notifications.Escalated
	}
	if len(changes) == 0 {
		return nil
	}
	if err := model.Update(ctx, &alert, changes); err != nil {
		return err
	}
	if change == "" {
		return nil
	}

	return run.announce(ctx, alert, change)
}

// clear notes when an alert's condition went away and announces its
// recovery once it stayed away for the rule's settle time. A silence holds
// the recovery back, so a page that goes up and down during maintenance
// stays one alert and ends with one message.
func (run alertRun) clear(ctx context.Context, alert models.Alert) error {
	if alert.ClearedAt == nil {
		if err := model.Update(ctx, &alert, db.Values{"cleared_at": run.now}); err != nil {
			return err
		}
	}
	if run.now.Sub(*alert.ClearedAt) < run.rule.settle || alert.Silenced(run.now) {
		return nil
	}
	if err := model.Update(ctx, &alert, db.Values{"resolved_at": run.now}); err != nil {
		return err
	}

	return run.announce(ctx, alert, notifications.Resolved)
}

func (run alertRun) announce(ctx context.Context, alert models.Alert, change notifications.Change) error {
	announcement, err := run.rule.announcement(ctx, alert, run.site, change, run.now)
	if err != nil {
		return err
	}

	return notification.QueueAll(ctx, announcement, run.channels)
}

// DescribeAlert puts an alert into the words its first message used, in
// the site's own zone.
func DescribeAlert(alert models.Alert, site string, zone *time.Location) (headline, detail string) {
	for _, rule := range rules {
		if rule.name == alert.Rule {
			return rule.describe(alert, alertSite{Name: site, zone: zone})
		}
	}

	return alert.Rule, ""
}

func (r rule) announcement(ctx context.Context, alert models.Alert, site alertSite, change notifications.Change, now time.Time) (notifications.Alert, error) {
	describe := r.describe
	if change == notifications.Resolved {
		describe = r.recovery
	}
	headline, detail := describe(alert, site)
	if change == notifications.Reminded {
		detail = "The silence is over, the alert is not. " + detail
	}

	announcement := notifications.Alert{
		Site:     site.Name,
		SiteID:   site.ID,
		Alert:    alert,
		Change:   change,
		Headline: headline,
		Detail:   detail,
		URL:      ScreenURL(ctx, site.ID, r.screen),
		At:       site.local(now),
	}
	if change == notifications.Resolved {
		return announcement, nil
	}
	links, err := silenceLinks(ctx, alert)
	announcement.Silence = links

	return announcement, err
}

// ScreenURL links an admin screen of a site from outside the app, such as
// from an email.
func ScreenURL(ctx context.Context, siteID int64, screen string) string {
	url := fmt.Sprintf("%s/admin/%d", config.From(ctx).App.URL, siteID)
	if screen != "" {
		url += "/" + screen
	}

	return url
}

var monitorDown = rule{
	name:   "monitor_down",
	settle: 5 * time.Minute,
	screen: "health",
	firing: func(ctx context.Context, site alertSite, now time.Time) (map[string]condition, error) {
		monitors, err := enabledMonitors(ctx, site)
		if err != nil {
			return nil, err
		}
		incidents, err := model.Query[models.MonitorIncident]().
			WhereEq("site_id", site.ID).
			WhereNull("resolved_at").
			Get(ctx)
		if err != nil {
			return nil, err
		}

		firing := map[string]condition{}
		for _, incident := range incidents {
			monitor, watched := monitors[incident.MonitorID]
			if !watched {
				continue
			}
			firing[monitorSubject(monitor)] = condition{level: models.Critical, facts: map[string]string{
				"monitor": monitor.Name,
				"url":     monitor.URL,
				"cause":   incident.Cause,
				"detail":  incident.Detail,
				"since":   incident.StartedAt.UTC().Format(time.RFC3339),
			}}
		}

		return firing, nil
	},
	describe: func(alert models.Alert, site alertSite) (string, string) {
		facts := alert.Facts.V
		return facts["monitor"] + " is down",
			fmt.Sprintf("%s Down since %s.", facts["detail"], clock(site, facts["since"]))
	},
	recovery: func(alert models.Alert, site alertSite) (string, string) {
		facts := alert.Facts.V
		return facts["monitor"] + " is no longer down",
			fmt.Sprintf("It was down for %s.", lasted(facts["since"], *alert.ClearedAt))
	},
}

var certificateExpiring = rule{
	name:   "certificate_expiring",
	screen: "health",
	firing: func(ctx context.Context, site alertSite, now time.Time) (map[string]condition, error) {
		monitors, err := enabledMonitors(ctx, site)
		if err != nil {
			return nil, err
		}

		firing := map[string]condition{}
		for _, monitor := range monitors {
			if monitor.TLSExpiresAt == nil || monitor.TLSExpiresAt.Sub(now) >= tlsWarning {
				continue
			}
			level := models.Warning
			if monitor.TLSExpiresAt.Sub(now) < tlsCritical {
				level = models.Critical
			}
			firing[monitorSubject(monitor)] = condition{level: level, facts: map[string]string{
				"monitor": monitor.Name,
				"url":     monitor.URL,
				"expires": monitor.TLSExpiresAt.UTC().Format(time.RFC3339),
				"left":    inDays(monitor.TLSExpiresAt.Sub(now)),
			}}
		}

		return firing, nil
	},
	describe: func(alert models.Alert, site alertSite) (string, string) {
		facts := alert.Facts.V
		return fmt.Sprintf("The certificate of %s expires %s", facts["monitor"], facts["left"]),
			fmt.Sprintf("It is valid until %s. Renew it before visitors see a security warning.", clock(site, facts["expires"]))
	},
	recovery: func(alert models.Alert, site alertSite) (string, string) {
		return "The certificate of " + alert.Facts.V["monitor"] + " no longer expires soon",
			"Its next check found a certificate valid for at least two more weeks, or the page is no longer watched."
	},
}

var missingOrders = rule{
	name:   "no_orders",
	every:  15 * time.Minute,
	screen: "sales",
	firing: func(ctx context.Context, site alertSite, now time.Time) (map[string]condition, error) {
		gap, err := services.From(ctx).Analytics.OrderGap(ctx, uint32(site.ID), now, ordersWindow)
		if err != nil || gap.Orders > 0 || gap.Expected < ordersExpected {
			return nil, err
		}

		facts := map[string]string{"expected": fmt.Sprint(math.Round(gap.Expected))}
		if !gap.LastOrder.IsZero() {
			facts["last_order"] = gap.LastOrder.UTC().Format(time.RFC3339)
		}

		return map[string]condition{"": {level: models.Critical, facts: facts}}, nil
	},
	describe: func(alert models.Alert, site alertSite) (string, string) {
		facts := alert.Facts.V
		detail := fmt.Sprintf("These hours usually bring about %s orders. Check the checkout, payments and the shop's webhooks.", facts["expected"])
		if last, ok := facts["last_order"]; ok {
			detail = fmt.Sprintf("The last order came in around %s. %s", clock(site, last), detail)
		}

		return fmt.Sprintf("No orders in %d hours", ordersWindow), detail
	},
	recovery: func(models.Alert, alertSite) (string, string) {
		return "Orders are coming in again", "The first order since the gap has arrived."
	},
}

var conversionDropped = rule{
	name:   "conversion_drop",
	every:  time.Hour,
	settle: 3 * time.Hour,
	firing: func(ctx context.Context, site alertSite, now time.Time) (map[string]condition, error) {
		shift, err := services.From(ctx).Analytics.ConversionShift(ctx, uint32(site.ID), now)
		if err != nil || shift.Visits < conversionVisits || float64(shift.Visits)*shift.BaselineRate() < conversionBuys {
			return nil, err
		}
		if shift.Rate() >= (1-conversionDrop)*shift.BaselineRate() {
			return nil, nil
		}

		return map[string]condition{"": {level: models.Warning, facts: map[string]string{
			"rate":     percent(shift.Rate()),
			"baseline": percent(shift.BaselineRate()),
			"drop":     fmt.Sprint(math.Round(100 * (1 - shift.Rate()/shift.BaselineRate()))),
		}}}, nil
	},
	describe: func(alert models.Alert, _ alertSite) (string, string) {
		facts := alert.Facts.V
		return fmt.Sprintf("Conversion fell by %s%%", facts["drop"]),
			fmt.Sprintf("%s%% of the last day's visits bought, against %s%% in the four weeks before.", facts["rate"], facts["baseline"])
	},
	recovery: func(models.Alert, alertSite) (string, string) {
		return "Conversion is back to normal", "The last day converted within 30% of the four weeks before, for three hours in a row."
	},
}

func enabledMonitors(ctx context.Context, site alertSite) (map[int64]models.Monitor, error) {
	monitors, err := model.Query[models.Monitor]().WhereEq("site_id", site.ID).WhereEq("enabled", true).Get(ctx)
	if err != nil {
		return nil, err
	}

	byID := make(map[int64]models.Monitor, len(monitors))
	for _, monitor := range monitors {
		byID[monitor.ID] = monitor
	}

	return byID, nil
}

func monitorSubject(monitor models.Monitor) string {
	return fmt.Sprintf("monitor:%d", monitor.ID)
}

func clock(site alertSite, at string) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return at
	}

	return site.local(t).Format("Mon, 2 Jan 15:04 MST")
}

func lasted(since string, until time.Time) string {
	start, err := time.Parse(time.RFC3339, since)
	if err != nil {
		return "a while"
	}
	minutes := max(1, int(math.Round(until.Sub(start).Minutes())))
	if minutes < 60 {
		return fmt.Sprintf("%d min", minutes)
	}

	return fmt.Sprintf("%d h %d min", minutes/60, minutes%60)
}

func inDays(left time.Duration) string {
	switch days := int(left.Hours() / 24); {
	case left <= 0:
		return "today"
	case days == 0:
		return "within a day"
	case days == 1:
		return "in 1 day"
	default:
		return fmt.Sprintf("in %d days", days)
	}
}

func percent(rate float64) string {
	return fmt.Sprintf("%.1f", 100*rate)
}
