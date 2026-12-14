package feature_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"
	"go.laravel.com/notificationtest"

	"app/actions"
	"app/models"
	"app/notifications"
	"app/tests"
)

func channelForm(kind, target string) map[string]any {
	return map[string]any{"kind": kind, "name": "Ops", "target": target, "digest": true}
}

func TestAnAdminSendsAlertsToEmailSlackAndWebhooks(t *testing.T) {
	client := tests.New(t)
	admin, _ := memberOfSecondSite(t, client)

	for _, form := range []map[string]any{
		channelForm("email", "ops@mine.test"),
		channelForm("slack", "https://hooks.slack.com/services/T000/B000/XXXX"),
		channelForm("webhook", "https://hooks.mine.test/spur?token=abc"),
	} {
		admin.From("/admin/2/alerts").PostJSON("/admin/2/alert-channels", form).AssertRedirectBackWithoutErrors()
	}

	channels, err := model.Query[models.AlertChannel]().WhereEq("site_id", 2).OrderBy("id").Get(client.Context())
	must(t, err)
	if len(channels) != 3 || channels[0].Secret != nil || channels[2].Secret == nil || !strings.HasPrefix(channels[2].Secret.Value, "whsec_") {
		t.Fatalf("channels: %+v", channels)
	}

	admin.Get("/admin/2/alerts").AssertOK().AssertInertia("Alerts").
		AssertProp("channels.0.target", "ops@mine.test").
		AssertProp("channels.1.target", "hooks.slack.com").
		AssertProp("channels.2.target", "hooks.mine.test").
		AssertProp("channels.2.secret", channels[2].Secret.Value)
}

func TestChannelsOnlyPostWhereTheyMayGo(t *testing.T) {
	client := tests.New(t)
	admin, _ := memberOfSecondSite(t, client)

	for _, form := range []map[string]any{
		channelForm("email", "not an address"),
		channelForm("slack", "https://hooks.slack.com.evil.test/services/T000"),
		channelForm("slack", "https://example.com/services/T000"),
		channelForm("webhook", "http://hooks.mine.test/spur"),
		channelForm("webhook", "https://10.0.0.8/spur"),
		channelForm("webhook", "https://169.254.169.254/latest/meta-data"),
		channelForm("webhook", "https://localhost/spur"),
		channelForm("sms", "+41790000000"),
	} {
		field := "target"
		if form["kind"] == "sms" {
			field = "kind"
		}
		admin.From("/admin/2/alerts").PostJSON("/admin/2/alert-channels", form).AssertInvalid(field)
	}
	client.AssertDatabaseEmpty("alert_channels")
}

func TestASiteHasAtMostFiveChannels(t *testing.T) {
	client := tests.New(t)
	admin, _ := memberOfSecondSite(t, client)
	for range 5 {
		admin.From("/admin/2/alerts").PostJSON("/admin/2/alert-channels", channelForm("email", "ops@mine.test")).AssertRedirectBackWithoutErrors()
	}

	admin.From("/admin/2/alerts").PostJSON("/admin/2/alert-channels", channelForm("email", "ops@mine.test")).AssertInvalid("target")
	client.AssertDatabaseCount("alert_channels", 5)
}

func TestMembersSeeTheChannelsButOnlyAdminsChangeThem(t *testing.T) {
	scene := alerting(t)
	hook := scene.channel(models.WebhookChannel, "https://hooks.mine.test/spur", false)
	member := scene.admin
	_, err := db.Table("organization_user").WhereEq("organization_id", 2).Update(scene.Context(), db.Values{"role": "member"})
	must(t, err)

	member.Get("/admin/2/alerts").AssertOK().AssertProp("manages", false).AssertPropMissing("channels.1.secret")
	member.From("/admin/2/alerts").PostJSON("/admin/2/alert-channels", channelForm("email", "x@mine.test")).AssertForbidden()
	member.DeleteJSON("/admin/2/alert-channels/"+strconv.FormatInt(hook.ID, 10), nil).AssertForbidden()
	member.PutJSON("/admin/2/team-layout", map[string]any{"widgets": []any{}}).AssertForbidden()
	scene.AssertDatabaseCount("alert_channels", 2)
}

func TestAnotherSitesChannelIsNotFound(t *testing.T) {
	client := tests.New(t)
	admin, _ := memberOfSecondSite(t, client)
	must(t, db.Table("alert_channels").Insert(client.Context(), db.Values{"site_id": 1, "kind": "email", "name": "Theirs", "target": "x", "digest": true}))

	admin.DeleteJSON("/admin/2/alert-channels/1", nil).AssertNotFound()
	admin.PostJSON("/admin/2/alert-channels/1/test", nil).AssertNotFound()
	client.AssertDatabaseCount("alert_channels", 1)
}

func TestATestAlertTellsWhetherTheChannelWorks(t *testing.T) {
	client := tests.New(t)
	admin, _ := memberOfSecondSite(t, client)
	scene := alertScene{Client: client, t: t}
	slack := scene.channel(models.SlackChannel, "https://hooks.slack.com/services/T000/B000/XXXX", false)
	gone := scene.channel(models.SlackChannel, "https://hooks.slack.com/services/T000/B000/GONE", false)
	httpclienttest.New(client).
		Respond("hooks.slack.com/services/T000/B000/GONE", httpclienttest.Status(404)).
		Respond("hooks.slack.com/*", httpclienttest.Text("ok"))

	admin.From("/admin/2/alerts").PostJSON("/admin/2/alert-channels/"+strconv.FormatInt(slack.ID, 10)+"/test", nil).
		AssertRedirectBackWithoutErrors().AssertSessionHas("status", "Test sent to slack.")
	admin.From("/admin/2/alerts").PostJSON("/admin/2/alert-channels/"+strconv.FormatInt(gone.ID, 10)+"/test", nil).
		AssertInvalid("test." + strconv.FormatInt(gone.ID, 10))
}

func TestTheWeeklyDigestGoesOutOnceOnMondayMorning(t *testing.T) {
	scene := alerting(t)
	scene.channel(models.SlackChannel, "https://hooks.slack.com/services/T000/B000/XXXX", false)
	digests := func() int { return len(scene.sent.Sent[notifications.Digest]()) }

	scene.TravelTo(time.Date(2026, time.December, 14, 6, 30, 0, 0, time.UTC)) // 7:30 in Zurich
	must(t, actions.SendDigests(scene.Context()))
	if digests() != 0 {
		t.Fatal("sent before 8:00")
	}

	scene.TravelTo(time.Date(2026, time.December, 14, 7, 0, 0, 0, time.UTC))
	must(t, actions.SendDigests(scene.Context()))
	scene.Travel(time.Hour)
	must(t, actions.SendDigests(scene.Context()))

	scene.sent.AssertSentTimes[notifications.Digest](1)
	scene.sent.AssertSent(func(sent notificationtest.Sent[notifications.Digest]) bool {
		digest := sent.Notification
		return sent.Mail != nil && digest.Week == "7 Dec – 13 Dec 2026" && digest.Figures[0] == notifications.Figure{Label: "Revenue", Value: "CHF 2.00", Change: "–"}
	})
}
