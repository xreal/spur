// Package alerts renders where a site's alerts go and what they said: its
// channels, and the alerts of the last 30 days, open ones first.
package alerts

import (
	"net/url"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/admin"
	"app/handlers/alertchannels"
	"app/models"
)

const (
	historyDays = 30
	historyMax  = 50
)

// Channel is an alert channel as the screen shows it. Slack and webhook
// URLs carry credentials, so only their host shows; the signing secret
// reaches admins alone, who set up the receiving end.
type Channel struct {
	ID     int64                   `json:"id"`
	Kind   models.AlertChannelKind `json:"kind"`
	Name   string                  `json:"name"`
	Target string                  `json:"target"`
	Digest bool                    `json:"digest"`
	Secret string                  `json:"secret,omitempty"`
}

type Alert struct {
	ID            int64             `json:"id"`
	Rule          string            `json:"rule"`
	Level         models.AlertLevel `json:"level"`
	Headline      string            `json:"headline"`
	Detail        string            `json:"detail"`
	OpenedAt      time.Time         `json:"openedAt"`
	ResolvedAt    *time.Time        `json:"resolvedAt"`
	SilencedUntil *time.Time        `json:"silencedUntil"`
}

func Index(r *web.Request) *web.Response {
	scope := admin.From(r)
	site := scope.Site

	stored, err := model.Query[models.AlertChannel]().WhereEq("site_id", site.ID).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	channels := make([]Channel, len(stored))
	for i, channel := range stored {
		channels[i] = shown(channel, scope.Manages())
	}

	recent, err := model.Query[models.Alert]().
		WhereEq("site_id", site.ID).
		WhereGroup(func(q *model.Builder[models.Alert]) *model.Builder[models.Alert] {
			return q.WhereNull("resolved_at").OrWhereGe("opened_at", scope.Now.AddDate(0, 0, -historyDays))
		}).
		OrderByRaw("resolved_at is not null").OrderByDesc("opened_at").OrderByDesc("id").
		Limit(historyMax).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	alerts := make([]Alert, len(recent))
	for i, alert := range recent {
		alerts[i] = described(alert, site.Name, scope.Now)
	}

	return inertia.Render("Alerts", inertia.Props{
		"channels":    channels,
		"alerts":      alerts,
		"maxChannels": alertchannels.MaxChannels,
		"silences":    actions.Silences,
	})
}

func shown(channel models.AlertChannel, manages bool) Channel {
	shown := Channel{ID: channel.ID, Kind: channel.Kind, Name: channel.Name, Target: channel.Target.Value, Digest: channel.Digest}
	if channel.Kind == models.EmailChannel {
		return shown
	}
	if address, err := url.Parse(channel.Target.Value); err == nil {
		shown.Target = address.Host
	}
	if manages && channel.Secret != nil {
		shown.Secret = channel.Secret.Value
	}

	return shown
}

func described(alert models.Alert, site string, now time.Time) Alert {
	zone := now.Location()
	headline, detail := actions.DescribeAlert(alert, site, zone)
	described := Alert{ID: alert.ID, Rule: alert.Rule, Level: alert.Level, Headline: headline, Detail: detail, OpenedAt: alert.OpenedAt.In(zone)}
	if alert.ResolvedAt != nil {
		resolved := alert.ResolvedAt.In(zone)
		described.ResolvedAt = &resolved
	} else if alert.Silenced(now) {
		until := alert.SilencedUntil.In(zone)
		described.SilencedUntil = &until
	}

	return described
}
