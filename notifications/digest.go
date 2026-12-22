package notifications

import (
	"context"
	"fmt"

	"go.laravel.com/mail"
	"go.laravel.com/notification"
	"go.laravel.com/slack"

	"app/models"
	"app/notifications/webhook"
	"app/pkg/brand"
)

// Digest sums up a site's last week for the channels that take it.
type Digest struct {
	Site      string
	SiteID    int64
	Week      string
	Monday    string
	Figures   []Figure
	Incidents int
	Alerts    int
	URL       string
}

// Figure is one number of the week and how it moved against the week
// before, already written out, such as "+12%".
type Figure struct {
	Label  string `json:"label"`
	Value  string `json:"value"`
	Change string `json:"change"`
}

func (n Digest) Messages(context.Context, *models.AlertChannel) (notification.Messages, error) {
	return notification.Messages{
		Mail: mail.Message{
			Subject: fmt.Sprintf("[%s] Your week: %s", n.Site, n.Week),
			View:    "mails.digest",
			Data:    n,
		},
		Channels: []any{n.slack(), n.webhook()},
	}, nil
}

// Health sums up the week's outages and alerts in one line.
func (n Digest) Health() string {
	if n.Incidents == 0 && n.Alerts == 0 {
		return "No outages and no alerts."
	}

	return fmt.Sprintf("%s and %s.", count(n.Incidents, "outage"), count(n.Alerts, "alert"))
}

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return fmt.Sprintf("%d %ss", n, noun)
}

func (n Digest) slack() slack.Message {
	fields := make([]slack.Field, len(n.Figures))
	for i, figure := range n.Figures {
		fields[i] = slack.Field{Label: slack.Markdownf("%s", figure.Label), Value: slack.Markdownf("*%s* %s", figure.Value, figure.Change)}
	}

	return slack.Message{
		Text: slack.Markdownf("%s: your week, %s", n.Site, n.Week),
		Blocks: []slack.Block{
			slack.Header{Text: fmt.Sprintf("%s · %s", n.Site, n.Week)},
			slack.Section{Text: slack.Markdownf("%s", n.Health()), Fields: fields},
			slack.Actions{Elements: []slack.Element{slack.Button{Label: "Open in " + brand.Name, URL: n.URL}}},
		},
	}
}

func (n Digest) webhook() webhook.Message {
	return webhook.Message{
		ID:   fmt.Sprintf("digest_%d_%s", n.SiteID, n.Monday),
		Type: "digest.weekly",
		Data: map[string]any{
			"site_id":   n.SiteID,
			"site":      n.Site,
			"week":      n.Week,
			"figures":   n.Figures,
			"incidents": n.Incidents,
			"alerts":    n.Alerts,
			"url":       n.URL,
		},
	}
}
