package feature_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/servers"
	"app/services"
	"app/tests"
)

type fakeReadings struct {
	services.Analytics
	fail     bool
	tokens   []string
	readings []servers.Reading
}

func (f *fakeReadings) RecordServerReadings(_ context.Context, token string, readings []servers.Reading) error {
	f.tokens = append(f.tokens, token)
	if f.fail {
		return errors.New("clickhouse is down")
	}
	f.readings = append(f.readings, readings...)

	return nil
}

func (f *fakeReadings) Close() error { return nil }

type monitoredShop struct {
	client   *laraveltest.Client
	readings *fakeReadings
	token    string
}

// newMonitoredShop has one site with one server, web-1.
func newMonitoredShop(t *testing.T) *monitoredShop {
	client := tests.New(t)
	readings := &fakeReadings{}
	services.From(client.Context()).Analytics = readings

	ctx := client.Context()
	must(t, db.Table("organizations").Insert(ctx, db.Values{"id": 1, "name": "Clay & Crema"}))
	must(t, db.Table("sites").Insert(ctx, db.Values{"id": 7, "organization_id": 1, "name": "Demo", "domain": "shop.test", "public_key": "pk_demo"}))
	_, token, err := actions.AddServer(ctx, 7, "web-1")
	must(t, err)

	return &monitoredShop{client: client, readings: readings, token: token}
}

func (s *monitoredShop) report(token string, windows ...string) *webtest.Response {
	body := fmt.Sprintf(`{"v":1,"agent":"0.1.0","epoch":"3e0f3c0a-6f0e-4b52-9d0b-5a1f0c7f9a11","now":600000,"clock":%d,"windows":[%s]}`,
		time.Now().UnixMilli(), strings.Join(windows, ","))
	r := httptest.NewRequest(http.MethodPost, "http://spur.test/agent/v1/windows", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+token)

	return s.client.Do(r)
}

func window(seq, end int) string {
	return fmt.Sprintf(`{"seq":%d,"end":%d,"duration":60000,"samples":12,"uptime":600,"rebootRequired":true,
		"cpu":{"cores":4,"load":125,"busy":{"avg":2500,"max":9000},"iowait":{"avg":10,"max":20},"steal":{"avg":0,"max":0}},
		"memory":{"total":8000,"availableAvg":5000,"availableMin":4000,"swapTotal":0,"swapUsed":0,"swappedIn":0,"swappedOut":0,"oomKills":0},
		"filesystems":[{"path":"/","total":100,"available":60}],"fromANewerAgent":1}`, seq, end)
}

func TestAServersWindowsReachClickHouseOnce(t *testing.T) {
	shop := newMonitoredShop(t)

	shop.report(shop.token, window(1, 540000)).AssertNoContent()
	// The answer got lost, so the agent sends the window again with the next.
	shop.report(shop.token, window(1, 540000), window(2, 600000)).AssertNoContent()
	must(t, actions.FlushServerReadings(shop.client.Context()))
	must(t, actions.FlushServerReadings(shop.client.Context()))

	if len(shop.readings.readings) != 2 {
		t.Fatalf("readings = %d, want 2", len(shop.readings.readings))
	}
	first := shop.readings.readings[0]
	if first.SiteID != 7 || first.Window.CPU.Busy.Max != 9000 || first.Window.Pressure != nil {
		t.Errorf("reading = %+v", first)
	}
	if age := time.Since(first.EndedAt); age < time.Minute || age > 2*time.Minute {
		t.Errorf("the window ended %s ago, want a minute", age)
	}
	shop.client.AssertDatabaseHas("servers", db.Values{"name": "web-1", "agent_version": "0.1.0", "reboot_required": true})
}

func TestWindowsWaitForClickHouseAndGoAsTheSameBatch(t *testing.T) {
	shop := newMonitoredShop(t)
	shop.report(shop.token, window(1, 540000)).AssertNoContent()

	shop.readings.fail = true
	if err := actions.FlushServerReadings(shop.client.Context()); err == nil {
		t.Fatal("a failed flush reports no error")
	}
	shop.report(shop.token, window(2, 600000)).AssertNoContent()
	shop.readings.fail = false
	must(t, actions.FlushServerReadings(shop.client.Context()))

	if len(shop.readings.readings) != 2 {
		t.Errorf("readings = %d, want 2", len(shop.readings.readings))
	}
	if tokens := shop.readings.tokens; len(tokens) != 3 || tokens[0] != tokens[1] || tokens[1] == tokens[2] {
		t.Errorf("tokens = %v, want the failed batch again and then a new one", tokens)
	}
}

func TestReportsNoAgentOfOursSendsAreRefused(t *testing.T) {
	shop := newMonitoredShop(t)

	shop.report("spur_guessed", window(1, 540000)).AssertStatus(http.StatusUnauthorized)
	shop.report("", window(1, 540000)).AssertStatus(http.StatusUnauthorized)
	shop.report(shop.token).AssertStatus(http.StatusUnprocessableEntity)
	shop.report(shop.token, window(1, 600001)).AssertStatus(http.StatusUnprocessableEntity)
	// Refused for good, so the agent drops it rather than sending it forever.
	shop.report(shop.token, strings.Replace(window(1, 540000), "9000", "-1", 1)).AssertStatus(http.StatusUnprocessableEntity)
	shop.client.AssertDatabaseCount("server_outbox", 0)
}

func TestTheLargestReportFits(t *testing.T) {
	shop := newMonitoredShop(t)
	containers := make([]string, 40)
	for i := range containers {
		containers[i] = fmt.Sprintf(`{"name":"shop_worker_%d","cpu":1200,"memory":123456789,"limit":999999999,"oomKills":0,"restarts":0}`, i)
	}
	windows := make([]string, 60)
	for i := range windows {
		windows[i] = strings.Replace(window(i+1, 600000), `"fromANewerAgent":1`, `"containers":[`+strings.Join(containers, ",")+`]`, 1)
	}

	shop.report(shop.token, windows...).AssertNoContent()
	shop.client.AssertDatabaseCount("server_outbox", 60)
}

func TestPruningKeepsWhatClickHouseStillNeeds(t *testing.T) {
	shop := newMonitoredShop(t)
	ctx, now := shop.client.Context(), time.Now()
	row := func(seq int, created time.Time, flushed *time.Time) {
		must(t, db.Table("server_outbox").Insert(ctx, db.Values{
			"site_id": 7, "server_id": 1, "epoch": "e", "seq": seq, "ended_at": created, "reading": "{}", "created_at": created, "flushed_at": flushed,
		}))
	}
	row(1, now.Add(-25*time.Hour), new(now.Add(-25*time.Hour)))
	row(2, now.Add(-time.Hour), new(now.Add(-time.Hour)))
	row(3, now.Add(-6*24*time.Hour), nil)
	row(4, now.Add(-8*24*time.Hour), nil)

	must(t, actions.PruneServerOutbox(ctx))

	left, err := db.Table("server_outbox").OrderBy("seq").Pluck[int](ctx, "seq")
	must(t, err)
	if fmt.Sprint(left) != "[2 3]" {
		t.Errorf("rows left = %v, want 2 (just flushed) and 3 (still waiting)", left)
	}
}

func TestServersAreAddedListedAndRemovedFromTheCommandLine(t *testing.T) {
	shop := newMonitoredShop(t)

	shop.client.Command("server:add web-1").AssertFailed().AssertErrorOutputContains("already has a server named web-1")
	shop.client.Command("server:add db-1 --site=other.test").AssertFailed().AssertErrorOutputContains("No site has the domain other.test")
	shop.client.Command("server:add db-1").AssertSuccessful().AssertOutputContains("spur_")

	shop.report(shop.token, window(1, 540000)).AssertNoContent()
	shop.client.Command("server:list").AssertSuccessful().AssertOutputContains("web-1").AssertOutputContains("never")

	shop.client.Command("server:remove web-1").AssertSuccessful()
	shop.report(shop.token, window(2, 600000)).AssertStatus(http.StatusUnauthorized)
	shop.client.AssertDatabaseCount("servers", 1)
}

func TestTheServersScreenShowsHowEachIsDoing(t *testing.T) {
	client := tests.New(t)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	member, _ := memberOfSecondSite(t, client)
	ctx := client.Context()
	idle, _, err := actions.AddServer(ctx, 2, "db-1")
	must(t, err)
	web, token, err := actions.AddServer(ctx, 2, "web-1")
	must(t, err)
	_, _, err = actions.AddServer(ctx, 1, "theirs")
	must(t, err)
	(&monitoredShop{client: client}).report(token, window(1, 600000)).AssertNoContent()

	page := member.Get("/admin/2/servers?span=week").AssertOK().AssertInertia("Servers").
		AssertPropCount("servers", 2).
		AssertProp("servers.0.name", "db-1").AssertProp("servers.0.status", "pending").
		AssertProp("servers.1.status", "reporting").AssertProp("servers.1.latest.cpu.busy.avg", 2500).
		AssertPropMissing("servers.1.tokenHash").
		AssertProp("chosen", web.ID)
	page.LoadDeferredProps().AssertProp("usage.serverId", web.ID).AssertProp("usage.span", "week")

	// A server without figures, or of another shop, has none to show.
	member.Get(fmt.Sprintf("/admin/2/servers?server=%d&span=century", idle.ID)).AssertProp("chosen", web.ID).AssertProp("span", "day")

	client.Travel(6 * time.Minute)
	member.Get("/admin/2/servers").AssertProp("servers.1.status", "silent")
}

func TestAdminsAddAndRemoveServersOnTheScreen(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	admin, _ := memberOfSecondSite(t, client)

	added := admin.From("/admin/2/servers").PostJSON("/admin/2/servers", map[string]any{"name": "web-1"}).AssertOK()
	shown := added.Flash[struct {
		Server string `json:"server"`
		Value  string `json:"value"`
	}]("token")
	if shown.Server != "web-1" || !strings.HasPrefix(shown.Value, "spur_") {
		t.Fatalf("token shown = %+v", shown)
	}
	(&monitoredShop{client: client}).report(shown.Value, window(1, 600000)).AssertNoContent()
	admin.From("/admin/2/servers").PostJSON("/admin/2/servers", map[string]any{"name": "web-1"}).AssertInvalid("name")

	theirs, _, err := actions.AddServer(client.Context(), 1, "theirs")
	must(t, err)
	admin.Delete(fmt.Sprintf("/admin/2/servers/%d", theirs.ID)).AssertNotFound()

	id, err := db.Table("servers").WhereEq("name", "web-1").Value[int64](client.Context(), "id")
	must(t, err)
	admin.Delete(fmt.Sprintf("/admin/2/servers/%d", id))
	(&monitoredShop{client: client}).report(shown.Value, window(2, 600000)).AssertStatus(http.StatusUnauthorized)

	must(t, func() error {
		_, err := db.Table("organization_user").Update(client.Context(), db.Values{"role": "member"})
		return err
	}())
	admin.PostJSON("/admin/2/servers", map[string]any{"name": "web-2"}).AssertForbidden()
}
