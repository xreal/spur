package feature_test

import (
	"encoding/json/v2"
	"io"
	"mime/quotedprintable"
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"app/actions"
	"app/models"
	"app/notifications/webhook"
	"app/services"
	"app/tests"
)

// delivering sends for real through the Cloudflare mailer, Slack and the
// signed webhook channel, with every provider faked at the HTTP level.
func delivering(t *testing.T) (alertScene, *httpclienttest.Fake) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"MAIL_MAILER":            "cloudflare",
		"MAIL_FROM_ADDRESS":      "spur@alerts.test",
		"CLOUDFLARE_ACCOUNT_ID":  "account-1",
		"CLOUDFLARE_EMAIL_TOKEN": "token-1",
	}))
	client.TravelTo(monday9)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	memberOfSecondSite(t, client)
	providers := httpclienttest.New(client).
		Respond("api.cloudflare.com/*", httpclienttest.JSON(map[string]any{"success": true, "result": map[string]any{"delivered": []string{"ops@mine.test"}}})).
		Respond("hooks.slack.com/*", httpclienttest.Text("ok")).
		Respond("hooks.mine.test/*", httpclienttest.Status(204)).
		PreventStrayRequests()

	return alertScene{Client: client, t: t}, providers
}

func TestAnAlertReachesEmailSlackAndASignedWebhook(t *testing.T) {
	scene, providers := delivering(t)
	scene.channel(models.EmailChannel, "ops@mine.test", true)
	scene.channel(models.SlackChannel, "https://hooks.slack.com/services/T000/B000/XXXX", false)
	hook := scene.channel(models.WebhookChannel, "https://hooks.mine.test/spur", false)

	scene.goDown(scene.monitor("Home"))
	must(t, actions.EvaluateAlerts(scene.Context()))

	providers.AssertSentCount(3)
	providers.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		return req.URL == "https://api.cloudflare.com/client/v4/accounts/account-1/email/sending/send_raw" &&
			req.HasHeader("Authorization", "Bearer token-1") &&
			data["from"] == "spur@alerts.test" &&
			strings.Contains(data["mime_message"].(string), "Home is down") &&
			strings.Contains(readable(t, data["mime_message"].(string)), "/alerts/1/silence/1w?")
	})
	providers.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://hooks.slack.com/services/T000/B000/XXXX" && strings.Contains(string(req.Body), "Home is down") &&
			strings.Contains(string(req.Body), "/alerts/1/silence/30m?")
	})
	providers.AssertSent(func(req *httpclienttest.Request) bool {
		if req.URL != "https://hooks.mine.test/spur" {
			return false
		}
		id, at := req.Header.Get("webhook-id"), req.Header.Get("webhook-timestamp")
		signature, err := webhook.Sign(hook.Secret.Value, id, at, req.Body)
		var event struct {
			Type string         `json:"type"`
			Data map[string]any `json:"data"`
		}
		return err == nil && id == "alert_1_opened" &&
			req.Header.Get("webhook-signature") == signature &&
			json.Unmarshal(req.Body, &event) == nil &&
			event.Type == "alert.opened" && event.Data["headline"] == "Home is down" && event.Data["rule"] == "monitor_down"
	})
}

func TestAnnouncementsWaitInTheQueueBesideTheirAlert(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"QUEUE_CONNECTION": "database"}))
	client.TravelTo(monday9)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	memberOfSecondSite(t, client)
	scene := alertScene{Client: client, t: t}
	scene.channel(models.EmailChannel, "ops@mine.test", true)

	scene.goDown(scene.monitor("Home"))
	must(t, actions.EvaluateAlerts(client.Context()))

	client.AssertDatabaseCount("alerts", 1)
	client.AssertDatabaseCount("jobs", 1)
}

// readable undoes the quoted-printable encoding that wraps long lines of a mail body.
func readable(t *testing.T, mime string) string {
	t.Helper()
	decoded, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(mime)))
	must(t, err)

	return string(decoded)
}
