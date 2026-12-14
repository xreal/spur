package feature_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/notifications"
)

// silenceLink is one of the signed links an announcement offers, as the email carries it.
func silenceLink(t *testing.T, announcement notifications.Alert, label string) string {
	t.Helper()
	for _, link := range announcement.Silence {
		if link.Label == label {
			return link.URL
		}
	}
	t.Fatalf("no silence link for %q in %+v", label, announcement.Silence)

	return ""
}

func (s alertScene) alert() models.Alert {
	s.t.Helper()
	alert, err := model.Query[models.Alert]().OrderByDesc("id").First(s.Context())
	must(s.t, err)

	return alert
}

func TestAnAlertOffersFiveWaysToSilenceIt(t *testing.T) {
	scene := alerting(t)
	scene.goDown(scene.monitor("Home"))
	scene.evaluate()

	var labels []string
	for _, link := range scene.announced()[0].Silence {
		labels = append(labels, link.Label)
	}
	if strings.Join(labels, ", ") != "30 minutes, 1 hour, 6 hours, 1 day, 1 week" {
		t.Fatalf("silence links: %q", labels)
	}
}

func TestOpeningASilenceLinkOnlyAsks(t *testing.T) {
	scene := alerting(t)
	scene.goDown(scene.monitor("Home"))
	scene.evaluate()
	link := silenceLink(t, scene.announced()[0], "1 hour")

	// Mail scanners open every link of a message; that alone must not silence.
	scene.Get(link).AssertOK().AssertInertia("Silence").
		AssertProp("headline", "Home is down").
		AssertProp("until", "Mon, 14 Dec 11:00 CET").
		AssertPropMissing("silencedUntil")
	if scene.alert().SilencedUntil != nil {
		t.Fatal("opening the link silenced the alert")
	}

	scene.PostJSON(link, nil).AssertRedirect(link)
	scene.Get(link).AssertOK().AssertProp("silencedUntil", "Mon, 14 Dec 11:00 CET")
}

func TestASilenceLinkNeedsItsSignature(t *testing.T) {
	scene := alerting(t)
	scene.goDown(scene.monitor("Home"))
	scene.evaluate()
	link := silenceLink(t, scene.announced()[0], "1 hour")

	scene.PostJSON(strings.Replace(link, "/silence/1h", "/silence/1w", 1), nil).AssertForbidden()
	scene.PostJSON(strings.Split(link, "?")[0], nil).AssertForbidden()
	if scene.alert().SilencedUntil != nil {
		t.Fatal("an unsigned request silenced the alert")
	}

	scene.Travel(31 * 24 * time.Hour)
	scene.PostJSON(link, nil).AssertForbidden()
}

func TestASilencedOutageStaysOneQuietAlertThenRecoversOnce(t *testing.T) {
	scene := alerting(t)
	home := scene.monitor("Home")
	scene.goDown(home)
	scene.evaluate()
	scene.PostJSON(silenceLink(t, scene.announced()[0], "1 hour"), nil)

	// Maintenance: the page comes and goes, long enough each time to have recovered.
	scene.comeBack(home)
	scene.after(10 * time.Minute)
	scene.goDown(home)
	scene.after(10 * time.Minute)
	scene.comeBack(home)
	scene.after(20 * time.Minute)
	expectChanges(t, scene.changes(), "opened: Home is down")
	scene.AssertDatabaseCount("alerts", 1)

	scene.after(21 * time.Minute)
	scene.after(time.Minute)
	expectChanges(t, scene.changes(), "opened: Home is down", "resolved: Home is no longer down")
}

func TestAnOutageThatOutlastsItsSilenceIsAnnouncedOnceMore(t *testing.T) {
	scene := alerting(t)
	home := scene.monitor("Home")
	scene.goDown(home)
	scene.evaluate()

	// Any member may silence from the alerts screen, not only admins.
	_, err := db.Table("organization_user").WhereEq("organization_id", 2).Update(scene.Context(), db.Values{"role": "member"})
	must(t, err)
	path := "/admin/2/alerts/" + strconv.FormatInt(scene.alert().ID, 10) + "/silence"
	scene.admin.From("/admin/2/alerts").PostJSON(path, map[string]any{"silence": "30m"}).AssertRedirectBackWithoutErrors()
	scene.admin.Get("/admin/2/alerts").AssertProp("alerts.0.silencedUntil", "2026-12-14T10:30:00+01:00")

	scene.after(29 * time.Minute)
	scene.after(2 * time.Minute)
	scene.after(10 * time.Minute)
	expectChanges(t, scene.changes(), "opened: Home is down", "reminded: Home is down")
	if detail := scene.announced()[1].Detail; !strings.HasPrefix(detail, "The silence is over, the alert is not.") {
		t.Errorf("reminder: %q", detail)
	}

	scene.comeBack(home)
	scene.after(time.Minute)
	scene.after(5 * time.Minute)
	expectChanges(t, scene.changes(), "opened: Home is down", "reminded: Home is down", "resolved: Home is no longer down")
}

func TestResumingASilenceLetsTheRecoveryThrough(t *testing.T) {
	scene := alerting(t)
	home := scene.monitor("Home")
	scene.goDown(home)
	scene.evaluate()
	path := "/admin/2/alerts/" + strconv.FormatInt(scene.alert().ID, 10) + "/silence"
	scene.admin.From("/admin/2/alerts").PostJSON(path, map[string]any{"silence": "1w"}).AssertRedirectBackWithoutErrors()

	scene.comeBack(home)
	scene.after(time.Minute)
	scene.after(time.Hour)
	expectChanges(t, scene.changes(), "opened: Home is down")

	scene.admin.From("/admin/2/alerts").Delete(path).AssertRedirectBack()
	scene.after(time.Minute)
	expectChanges(t, scene.changes(), "opened: Home is down", "resolved: Home is no longer down")

	scene.admin.From("/admin/2/alerts").PostJSON(path, map[string]any{"silence": "1h"}).AssertInvalid("silence")
	scene.admin.From("/admin/2/alerts").PostJSON(path, map[string]any{"silence": "1y"}).AssertInvalid("silence")
}
