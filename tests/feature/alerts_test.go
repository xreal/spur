package feature_test

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/notificationtest"

	"app/actions"
	"app/analytics"
	"app/models"
	"app/notifications"
	"app/services"
	"app/tests"
)

// Monday 9:00 UTC, 10:00 in Zurich: every rule is due.
var monday9 = time.Date(2026, time.December, 14, 9, 0, 0, 0, time.UTC)

type alertScene struct {
	*laraveltest.Client
	admin     *laraveltest.Client
	t         *testing.T
	analytics *fakeAnalytics
	sent      *notificationtest.Fake
}

// alerting sets up site 2 with one email channel and a notification fake.
func alerting(t *testing.T) alertScene {
	client := tests.New(t)
	client.TravelTo(monday9)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	services.From(client.Context()).StartedAt = monday9.Add(-time.Hour)
	admin, _ := memberOfSecondSite(t, client)
	scene := alertScene{Client: client, admin: admin, t: t, analytics: fake, sent: notificationtest.New(client)}
	scene.channel(models.EmailChannel, "ops@mine.test", true)

	return scene
}

func (s alertScene) channel(kind models.AlertChannelKind, target string, digest bool) models.AlertChannel {
	channel := models.AlertChannel{SiteID: 2, Kind: kind, Name: string(kind), Target: crypt.NewEncrypted(target), Digest: digest}
	if kind == models.WebhookChannel {
		secret := crypt.NewEncrypted("whsec_" + "MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw")
		channel.Secret = &secret
	}
	must(s.t, model.Create(s.Context(), &channel))

	return channel
}

func (s alertScene) evaluate() {
	s.t.Helper()
	must(s.t, actions.EvaluateAlerts(s.Context()))
}

// after moves the clock on and evaluates, as the scheduler does each minute.
func (s alertScene) after(d time.Duration) {
	s.t.Helper()
	s.Travel(d)
	s.evaluate()
}

func (s alertScene) announced() []notifications.Alert {
	var alerts []notifications.Alert
	for _, sent := range s.sent.Sent[notifications.Alert]() {
		alerts = append(alerts, sent.Notification)
	}

	return alerts
}

func (s alertScene) changes() []string {
	var changes []string
	for _, alert := range s.announced() {
		changes = append(changes, string(alert.Change)+": "+alert.Headline)
	}

	return changes
}

func (s alertScene) monitor(name string) models.Monitor {
	monitor := models.Monitor{
		SiteID: 2, Name: name, URL: "https://mine.test/", Method: http.MethodGet,
		IntervalSeconds: 60, TimeoutMS: 2000, Enabled: true, Status: models.MonitorUp, NextCheckAt: date.Now(s.Context()),
	}
	must(s.t, model.Create(s.Context(), &monitor))

	return monitor
}

func (s alertScene) goDown(monitor models.Monitor) {
	must(s.t, model.Update(s.Context(), &monitor, db.Values{"status": models.MonitorDown}))
	must(s.t, model.Create(s.Context(), &models.MonitorIncident{
		SiteID: 2, MonitorID: monitor.ID, StartedAt: date.Now(s.Context()), Cause: "status", Detail: "The page answered 503.",
	}))
}

func (s alertScene) comeBack(monitor models.Monitor) {
	must(s.t, model.Update(s.Context(), &monitor, db.Values{"status": models.MonitorUp}))
	_, err := model.Query[models.MonitorIncident]().WhereEq("monitor_id", monitor.ID).WhereNull("resolved_at").
		Update(s.Context(), db.Values{"resolved_at": date.Now(s.Context())})
	must(s.t, err)
}

func expectChanges(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("announced %q, want %q", got, want)
	}
}

func TestAnOutageIsAnnouncedOnceAndItsRecoveryOnce(t *testing.T) {
	scene := alerting(t)
	home := scene.monitor("Home")

	scene.goDown(home)
	scene.evaluate()
	scene.after(time.Minute)
	scene.after(10 * time.Minute)
	expectChanges(t, scene.changes(), "opened: Home is down")

	scene.comeBack(home)
	scene.after(time.Minute)
	scene.after(4 * time.Minute)
	expectChanges(t, scene.changes(), "opened: Home is down")

	scene.after(time.Minute)
	scene.after(time.Minute)
	expectChanges(t, scene.changes(), "opened: Home is down", "resolved: Home is no longer down")

	opened, resolved := scene.announced()[0], scene.announced()[1]
	if opened.Detail != "The page answered 503. Down since Mon, 14 Dec 10:00 CET." || resolved.Detail != "It was down for 12 min." {
		t.Errorf("details: %q / %q", opened.Detail, resolved.Detail)
	}
	if !strings.HasSuffix(opened.URL, "/admin/2/health") {
		t.Errorf("url = %q", opened.URL)
	}
}

func TestAFlappingPageIsOneAlert(t *testing.T) {
	scene := alerting(t)
	home := scene.monitor("Home")

	scene.goDown(home)
	scene.evaluate()
	scene.comeBack(home)
	scene.after(time.Minute)
	scene.goDown(home)
	scene.after(2 * time.Minute)
	scene.comeBack(home)
	scene.after(time.Minute)
	scene.after(5 * time.Minute)

	expectChanges(t, scene.changes(), "opened: Home is down", "resolved: Home is no longer down")
	scene.AssertDatabaseCount("alerts", 1)
}

func TestAPausedPageIsNoLongerDown(t *testing.T) {
	scene := alerting(t)
	home := scene.monitor("Home")
	scene.goDown(home)
	scene.evaluate()

	must(t, model.Update(scene.Context(), &home, db.Values{"enabled": false}))
	scene.after(time.Minute)
	scene.after(5 * time.Minute)

	expectChanges(t, scene.changes(), "opened: Home is down", "resolved: Home is no longer down")
}

func TestAnExpiringCertificateWarnsThenEscalates(t *testing.T) {
	scene := alerting(t)
	shop := scene.monitor("Shop")
	expires := monday9.Add(10 * 24 * time.Hour)
	must(t, model.Update(scene.Context(), &shop, db.Values{"tls_expires_at": expires}))

	scene.evaluate()
	scene.after(24 * time.Hour)
	scene.after(6 * 24 * time.Hour)
	scene.after(time.Hour)
	must(t, model.Update(scene.Context(), &shop, db.Values{"tls_expires_at": expires.AddDate(0, 3, 0)}))
	scene.after(time.Minute)

	expectChanges(t, scene.changes(),
		"opened: The certificate of Shop expires in 10 days",
		"escalated: The certificate of Shop expires in 2 days",
		"resolved: The certificate of Shop no longer expires soon")
	if level := scene.announced()[1].Alert.Level; level != models.Critical {
		t.Errorf("escalated to %s", level)
	}
}

func TestMissingOrdersAreAnnouncedWhenTheseHoursUsuallySell(t *testing.T) {
	scene := alerting(t)
	scene.analytics.gap = analytics.OrderGap{Expected: 8, LastOrder: monday9.Add(-4 * time.Hour)}

	scene.evaluate()
	scene.analytics.gap = analytics.OrderGap{Orders: 1, Expected: 8}
	scene.after(time.Minute)
	expectChanges(t, scene.changes(), "opened: No orders in 3 hours")

	scene.after(14 * time.Minute)
	expectChanges(t, scene.changes(), "opened: No orders in 3 hours", "resolved: Orders are coming in again")
	if detail := scene.announced()[0].Detail; !strings.HasPrefix(detail, "The last order came in around Mon, 14 Dec 06:00 CET. These hours usually bring about 8 orders.") {
		t.Errorf("detail = %q", detail)
	}
}

func TestQuietHoursNeverLookLikeMissingOrders(t *testing.T) {
	scene := alerting(t)
	scene.analytics.gap = analytics.OrderGap{Expected: 2}

	scene.evaluate()

	scene.sent.AssertNothingSent()
}

func TestAFailedReadNeverLooksLikeARecovery(t *testing.T) {
	scene := alerting(t)
	scene.analytics.gap = analytics.OrderGap{Expected: 8}
	scene.evaluate()

	scene.analytics.failing = errors.New("clickhouse is down")
	scene.Travel(15 * time.Minute)
	if err := actions.EvaluateAlerts(scene.Context()); err == nil {
		t.Fatal("a failed read went unreported")
	}

	expectChanges(t, scene.changes(), "opened: No orders in 3 hours")
	scene.AssertDatabaseHas("alerts", db.Values{"rule": "no_orders", "resolved_at": nil, "cleared_at": nil})
}

func TestAConversionDropNeedsEnoughVisitsToCount(t *testing.T) {
	scene := alerting(t)
	scene.analytics.shift = analytics.ConversionShift{Visits: 150, Purchases: 0, BaselineVisits: 28000, BaselinePurchases: 840}
	scene.evaluate()
	scene.sent.AssertNothingSent()

	scene.analytics.shift = analytics.ConversionShift{Visits: 1000, Purchases: 10, BaselineVisits: 28000, BaselinePurchases: 840}
	scene.after(time.Hour)

	expectChanges(t, scene.changes(), "opened: Conversion fell by 67%")
	if detail := scene.announced()[0].Detail; detail != "1.0% of the last day's visits bought, against 3.0% in the four weeks before." {
		t.Errorf("detail = %q", detail)
	}
}

func TestEveryChannelOfTheSiteHearsAnAlert(t *testing.T) {
	scene := alerting(t)
	scene.channel(models.SlackChannel, "https://hooks.slack.com/services/T000/B000/XXXX", false)
	scene.channel(models.WebhookChannel, "https://hooks.mine.test/spur", false)

	scene.goDown(scene.monitor("Home"))
	scene.evaluate()

	scene.sent.AssertSentTimes[notifications.Alert](3)
}

func TestASiteWithoutChannelsIsNotRead(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(monday9)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	memberOfSecondSite(t, client)

	must(t, actions.EvaluateAlerts(client.Context()))

	if len(fake.sites) != 0 {
		t.Errorf("read sites %v", fake.sites)
	}
}
