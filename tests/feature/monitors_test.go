package feature_test

import (
	"strconv"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"

	"app/tests"
)

func validMonitor(changes map[string]any) map[string]any {
	form := map[string]any{
		"name": "Checkout", "url": "https://mine.test/checkout", "method": "GET",
		"expectedStatus": 0, "keyword": "Pay now", "intervalSeconds": 60,
	}
	for key, value := range changes {
		form[key] = value
	}

	return form
}

func TestAMemberWatchesAPageOfTheirShop(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)

	member.From("/admin/2/health").PostJSON("/admin/2/monitors", validMonitor(nil)).AssertRedirectBackWithoutErrors()

	client.AssertDatabaseHas("monitors", db.Values{
		"site_id": 2, "name": "Checkout", "url": "https://mine.test/checkout", "keyword": "Pay now",
		"interval_seconds": 60, "timeout_ms": 10000, "enabled": true, "status": "pending",
	})
}

func TestMonitorsOnlyWatchWhatTheyCanReach(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)
	cases := []struct {
		field   string
		changes map[string]any
	}{
		{"url", map[string]any{"url": "http://192.168.1.10/"}},
		{"url", map[string]any{"url": "http://localhost:8080/"}},
		{"url", map[string]any{"url": "http://169.254.169.254/latest/meta-data"}},
		{"url", map[string]any{"url": "ftp://mine.test/"}},
		{"keyword", map[string]any{"method": "HEAD"}},
		{"intervalSeconds", map[string]any{"intervalSeconds": 30}},
		{"expectedStatus", map[string]any{"expectedStatus": 42}},
		{"name", map[string]any{"name": ""}},
	}

	for _, c := range cases {
		member.From("/admin/2/health").PostJSON("/admin/2/monitors", validMonitor(c.changes)).AssertInvalid(c.field)
	}
	client.AssertDatabaseEmpty("monitors")
}

func TestASiteWatchesAtMostFivePages(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)
	for range 5 {
		monitorOf(t, client, 2, "Page")
	}
	monitorOf(t, client, 1, "Theirs")

	member.From("/admin/2/health").PostJSON("/admin/2/monitors", validMonitor(nil)).AssertInvalid("url")

	client.AssertDatabaseCount("monitors", 6)
}

func TestOnlyTheSitesOwnMonitorsChange(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)
	theirs := monitorOf(t, client, 1, "Theirs")
	path := "/admin/2/monitors/" + strconv.FormatInt(theirs.ID, 10)

	member.PutJSON(path, validMonitor(nil)).AssertNotFound()
	member.Post(path+"/pause", nil).AssertNotFound()
	member.Delete(path).AssertNotFound()
	member.PostJSON("/admin/1/monitors", validMonitor(nil)).AssertNotFound()

	client.AssertDatabaseHas("monitors", db.Values{"id": theirs.ID, "name": "Theirs", "enabled": true})
}

func TestAMonitorIsEditedPausedResumedAndDeleted(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)
	mine := monitorOf(t, client, 2, "Home")
	path := "/admin/2/monitors/" + strconv.FormatInt(mine.ID, 10)
	back := member.From("/admin/2/health")

	back.PutJSON(path, validMonitor(map[string]any{"name": "Cart", "intervalSeconds": 300})).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseHas("monitors", db.Values{"id": mine.ID, "name": "Cart", "interval_seconds": 300})

	back.Post(path+"/pause", nil).AssertRedirectBack()
	client.AssertDatabaseHas("monitors", db.Values{"id": mine.ID, "enabled": false})

	back.Delete(path + "/pause").AssertRedirectBack()
	client.AssertDatabaseHas("monitors", db.Values{"id": mine.ID, "enabled": true})

	back.Delete(path).AssertRedirectBack()
	client.AssertDatabaseEmpty("monitors")
}

func TestPausingEndsTheOutageAndStartsOver(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)
	down := monitorOf(t, client, 2, "Checkout")
	must(t, model.Update(client.Context(), &down, db.Values{"status": models.MonitorDown, "consecutive_failures": 2}))
	must(t, model.Create(client.Context(), &models.MonitorIncident{
		SiteID: 2, MonitorID: down.ID, StartedAt: date.Now(client.Context()).Add(-time.Hour), Cause: "status", Detail: "503",
	}))

	member.From("/admin/2/health").Post("/admin/2/monitors/"+strconv.FormatInt(down.ID, 10)+"/pause", nil).AssertRedirectBack()

	client.AssertDatabaseHas("monitors", db.Values{"id": down.ID, "enabled": false, "status": "pending", "consecutive_failures": 0})
	client.AssertDatabaseMissing("monitor_incidents", db.Values{"monitor_id": down.ID, "resolved_at": nil})
}

func TestAnotherAddressForgetsTheOldCertificate(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)
	secure := monitorOf(t, client, 2, "Home")
	must(t, model.Update(client.Context(), &secure, db.Values{"tls_expires_at": date.Now(client.Context()).AddDate(0, 0, 3)}))
	path := "/admin/2/monitors/" + strconv.FormatInt(secure.ID, 10)

	member.From("/admin/2/health").PutJSON(path, validMonitor(map[string]any{"url": secure.URL})).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseMissing("monitors", db.Values{"id": secure.ID, "tls_expires_at": nil})

	member.From("/admin/2/health").PutJSON(path, validMonitor(map[string]any{"url": "http://mine.test/"})).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseHas("monitors", db.Values{"id": secure.ID, "tls_expires_at": nil})
}
