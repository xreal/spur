package models

import (
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/slack"
)

type AlertChannelKind string

const (
	EmailChannel   AlertChannelKind = "email"
	SlackChannel   AlertChannelKind = "slack"
	WebhookChannel AlertChannelKind = "webhook"
)

// AlertChannel is one place a site's alerts go: an email address, a Slack
// incoming webhook or a webhook of the merchant's own, signed with Secret.
// Targets are encrypted because a Slack or webhook URL is enough to post
// into a merchant's systems. Digest adds the weekly summary.
type AlertChannel struct {
	model.Model

	ID        int64                    `json:"id"`
	SiteID    int64                    `json:"-"`
	Kind      AlertChannelKind         `json:"kind"`
	Name      string                   `json:"name"`
	Target    crypt.Encrypted[string]  `json:"-"`
	Secret    *crypt.Encrypted[string] `json:"-"`
	Digest    bool                     `json:"digest"`
	CreatedAt time.Time                `json:"-"`
	UpdatedAt time.Time                `json:"-"`
}

// A channel receives only the messages of its own kind; the zero route of
// every other kind makes a notification skip it.

func (c AlertChannel) MailAddress() mail.Address {
	if c.Kind != EmailChannel {
		return mail.Address{}
	}

	return mail.Address{Email: c.Target.Value}
}

func (c AlertChannel) SlackRoute() slack.Route {
	if c.Kind != SlackChannel {
		return slack.Route{}
	}

	return slack.Route{Webhook: c.Target.Value}
}

// SignedWebhook names the channel instead of its URL, so neither the URL
// nor the secret ever sits in the queue.
func (c AlertChannel) SignedWebhook() int64 {
	if c.Kind != WebhookChannel {
		return 0
	}

	return c.ID
}

// AlertLevel orders how urgent an alert is; a higher level is announced
// again.
type AlertLevel string

const (
	Warning  AlertLevel = "warning"
	Critical AlertLevel = "critical"
)

func (l AlertLevel) Above(other AlertLevel) bool {
	return l == Critical && other != Critical
}

// Alert is one condition of one subject, from the moment it fired until
// its recovery was announced. ClearedAt marks a condition that is gone but
// not yet long enough to be announced; firing again in that time continues
// the same alert, so a flapping page is one alert and one recovery.
// SilencedUntil holds the alert quiet, and open, until then.
type Alert struct {
	model.Model

	ID            int64                      `json:"id"`
	SiteID        int64                      `json:"-"`
	Rule          string                     `json:"rule"`
	Subject       string                     `json:"subject"`
	Level         AlertLevel                 `json:"level"`
	Facts         db.JSON[map[string]string] `json:"facts"`
	OpenedAt      time.Time                  `json:"openedAt"`
	ClearedAt     *time.Time                 `json:"-"`
	ResolvedAt    *time.Time                 `json:"resolvedAt"`
	SilencedUntil *time.Time                 `json:"silencedUntil"`
	CreatedAt     time.Time                  `json:"-"`
	UpdatedAt     time.Time                  `json:"-"`
}

func (a Alert) Silenced(now time.Time) bool {
	return a.SilencedUntil != nil && now.Before(*a.SilencedUntil)
}
