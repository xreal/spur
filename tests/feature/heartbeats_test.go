package feature_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/models"
	"app/tests"
)

func validJob(changes map[string]any) map[string]any {
	form := map[string]any{"name": "Nightly backup", "everyMinutes": 24 * 60, "graceMinutes": 60, "minValue": nil, "maxValue": nil}
	for key, value := range changes {
		form[key] = value
	}

	return form
}

func jobOf(t *testing.T, client *laraveltest.Client, site int64, job models.Heartbeat) models.Heartbeat {
	t.Helper()
	job.SiteID, job.Token = site, models.NewHeartbeatToken()
	if job.EveryMinutes == 0 {
		job.EveryMinutes, job.GraceMinutes = 60, 5
	}
	must(t, model.Create(client.Context(), &job))

	return job
}

func TestAJobIsAddedAndItsAddressCalled(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)

	member.From("/admin/2/servers").PostJSON("/admin/2/heartbeats", validJob(nil)).AssertRedirectBackWithoutErrors()
	page := member.Get("/admin/2/servers").AssertOK().AssertInertia("Servers").
		AssertProp("jobs.0.name", "Nightly backup").
		AssertProp("jobs.0.status", "pending").
		AssertPropMissing("jobs.0.token")
	address := page.Prop[string]("jobs.0.url")
	path := address[strings.Index(address, "/ping/"):]

	client.Get(path + "/start").AssertNoContent()
	client.Travel(90 * time.Second)
	client.Post(path+"?value=42", nil).AssertNoContent()
	member.Get("/admin/2/servers").
		AssertProp("jobs.0.status", "ok").AssertProp("jobs.0.lastDurationMs", 90_000).AssertProp("jobs.0.lastValue", 42)

	client.Get(path + "/fail").AssertNoContent()
	member.Get("/admin/2/servers").AssertProp("jobs.0.status", "failed").AssertProp("jobs.0.lastDurationMs", nil)

	client.Get(path + "?value=many").AssertStatus(422)
	client.Get("/ping/unknown").AssertNotFound()
}

func TestAJobIsExpectedOnlyInWaysThatMakeSense(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)

	for field, changes := range map[string]map[string]any{
		"name":         {"name": ""},
		"everyMinutes": {"everyMinutes": 7},
		"graceMinutes": {"graceMinutes": 0},
		"maxValue":     {"minValue": 10, "maxValue": 5},
	} {
		member.From("/admin/2/servers").PostJSON("/admin/2/heartbeats", validJob(changes)).AssertInvalid(field)
	}
	client.AssertDatabaseEmpty("heartbeats")
}

func TestOnlyTheSitesOwnJobsChange(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)
	mine, theirs := jobOf(t, client, 2, models.Heartbeat{Name: "Mine"}), jobOf(t, client, 1, models.Heartbeat{Name: "Theirs"})
	at := func(job models.Heartbeat) string { return fmt.Sprintf("/admin/2/heartbeats/%d", job.ID) }

	member.PutJSON(at(theirs), validJob(nil)).AssertNotFound()
	member.Delete(at(theirs)).AssertNotFound()
	member.PostJSON("/admin/1/heartbeats", validJob(nil)).AssertNotFound()

	member.From("/admin/2/servers").PutJSON(at(mine), validJob(map[string]any{"name": "Renamed"})).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseHas("heartbeats", map[string]any{"id": mine.ID, "name": "Renamed", "token": mine.Token})
	member.Delete(at(mine))
	client.AssertDatabaseCount("heartbeats", 1)
}

func TestAJobThatStaysAwayIsAnnouncedAndItsReturnToo(t *testing.T) {
	scene := alerting(t)
	backup := jobOf(t, scene.Client, 2, models.Heartbeat{Name: "Backup", EveryMinutes: 60, GraceMinutes: 15})
	scene.after(24 * time.Hour)
	expectChanges(t, scene.changes())

	scene.Get("/ping/" + backup.Token).AssertNoContent()
	scene.after(75 * time.Minute)
	expectChanges(t, scene.changes())
	scene.after(time.Minute)
	expectChanges(t, scene.changes(), "opened: Backup did not run")

	scene.Get("/ping/" + backup.Token).AssertNoContent()
	scene.after(time.Minute)
	scene.after(time.Minute)
	expectChanges(t, scene.changes(), "opened: Backup did not run", "resolved: Backup runs again")
}

func TestAJobSaysThatItFailedOrIsOutOfItsLimits(t *testing.T) {
	scene := alerting(t)
	queue := jobOf(t, scene.Client, 2, models.Heartbeat{Name: "Mail queue", MaxValue: new(int64(100))})
	ping := func(how string) {
		scene.Get("/ping/" + queue.Token + how).AssertNoContent()
		scene.after(time.Minute)
	}

	ping("?value=100")
	expectChanges(t, scene.changes())
	ping("?value=250")
	expectChanges(t, scene.changes(), "opened: Mail queue is up to 250")
	if detail := scene.announced()[0].Detail; !strings.Contains(detail, "at most 100") {
		t.Errorf("detail = %q", detail)
	}
	ping("/fail")
	if last := scene.changes(); last[len(last)-1] != "opened: Mail queue failed" && last[len(last)-2] != "opened: Mail queue failed" {
		t.Errorf("announced %q, want the failure", last)
	}
}
