// Package alertchannels lets an admin decide where a site's alerts go: up
// to five email addresses, Slack channels or webhooks of their own.
package alertchannels

import (
	"fmt"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/notification"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/admin"
	"app/handlers/monitors"
	"app/models"
	"app/notifications"
	"app/notifications/webhook"
)

const MaxChannels = 5

// A Slack incoming webhook lives on Slack's own host, so a URL anywhere
// else can never point the app at another server.
const slackWebhook = `^https://hooks\.slack\.com/services/[A-Za-z0-9_/-]+$`

type ChannelForm struct {
	Kind   models.AlertChannelKind `json:"kind"`
	Name   string                  `json:"name"`
	Target string                  `json:"target"`
	Digest bool                    `json:"digest"`
}

func (f *ChannelForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Kind, rule.Required, rule.In(models.EmailChannel, models.SlackChannel, models.WebhookChannel)),
		rule.Field(&f.Name, rule.Required, rule.Max(64)),
		rule.Field(&f.Target, rule.Required, rule.Max(2048),
			rule.When(f.Kind == models.EmailChannel, rule.Email),
			rule.When(f.Kind == models.SlackChannel, rule.Regex(slackWebhook)),
			rule.When(f.Kind == models.WebhookChannel, rule.URLSchemes("https"), monitors.PublicHost),
		),
	)
}

// Store adds a channel. A webhook gets its signing secret here, once.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[ChannelForm]()
	if err != nil {
		return web.Fail(err)
	}

	site := admin.From(r).Site
	count, err := model.Query[models.AlertChannel]().WhereEq("site_id", site.ID).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if count >= MaxChannels {
		return web.Invalid("target", fmt.Sprintf("A site has at most %d alert channels.", MaxChannels))
	}

	channel := models.AlertChannel{
		SiteID: int64(site.ID),
		Kind:   form.Kind,
		Name:   form.Name,
		Target: crypt.NewEncrypted(form.Target),
		Digest: form.Digest,
	}
	if form.Kind == models.WebhookChannel {
		secret := crypt.NewEncrypted(webhook.NewSecret())
		channel.Secret = &secret
	}
	if err := model.Create(r, &channel); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

type settingsForm struct {
	Name   string `json:"name"`
	Digest bool   `json:"digest"`
}

func (f *settingsForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(64)))
}

// Update renames a channel or turns its digest on or off. An address is
// replaced by adding the new one, so a secret never changes under a
// receiver that relies on it.
func Update(r *web.Request) *web.Response {
	channel, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[settingsForm]()
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, &channel, db.Values{"name": form.Name, "digest": form.Digest}); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	channel, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &channel); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Test sends a test alert right away and reports what the channel's
// provider answered, so a mistyped address shows up now, not in an outage.
func Test(r *web.Request) *web.Response {
	channel, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	scope := admin.From(r)
	test := notifications.Alert{
		Site:     scope.Site.Name,
		SiteID:   int64(scope.Site.ID),
		Alert:    models.Alert{Rule: "test", Level: models.Warning, Facts: db.NewJSON(map[string]string{}), OpenedAt: date.Now(r)},
		Change:   notifications.Tested,
		Headline: "Alerts reach this channel",
		Detail:   "This is a test. Real alerts arrive here when a page goes down, a certificate runs out, orders stop or conversion drops.",
		URL:      actions.ScreenURL(r, int64(scope.Site.ID), "alerts"),
		At:       scope.Now,
	}
	if err := notification.Send(r, test, &channel); err != nil {
		return web.Invalid(fmt.Sprintf("test.%d", channel.ID), "The test could not be delivered: "+err.Error())
	}

	return web.Back().With("status", "Test sent to "+channel.Name+".")
}

func find(r *web.Request) (models.AlertChannel, error) {
	return model.Query[models.AlertChannel]().WhereEq("site_id", admin.From(r).Site.ID).FromRoute(r, "channel")
}
