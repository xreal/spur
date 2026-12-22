// Package notifications holds what Spur tells a site's alert channels.
package notifications

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/mail"
	"go.laravel.com/notification"
	"go.laravel.com/slack"

	"app/models"
	"app/notifications/webhook"
	"app/pkg/brand"
)

// Change is what happened to an alert that its channels hear about.
type Change string

const (
	Opened    Change = "opened"
	Escalated Change = "escalated"
	Resolved  Change = "resolved"
	// Reminded follows a silence that ended while the alert goes on.
	Reminded Change = "reminded"
	Tested   Change = "test"
)

// Link is a labelled URL a message offers, such as a way to silence it.
type Link struct {
	Label string
	URL   string
}

// Alert tells a site's channels that one of its alerts opened, grew more
// urgent, goes on after a silence or is over. The rule already put the
// facts into words, in the site's own time zone, so every channel says the
// same. Silence offers signed links that quiet the alert for a while.
type Alert struct {
	Site     string
	SiteID   int64
	Alert    models.Alert
	Change   Change
	Headline string
	Detail   string
	URL      string
	At       time.Time
	Silence  []Link
}

func (n Alert) Messages(context.Context, *models.AlertChannel) (notification.Messages, error) {
	return notification.Messages{
		Mail: mail.Message{
			Subject: fmt.Sprintf("[%s] %s", n.Site, n.Headline),
			View:    "mails.alert",
			Data:    n,
		},
		Channels: []any{n.slack(), n.webhook()},
	}, nil
}

func (n Alert) Resolved() bool {
	return n.Change == Resolved
}

// When labels the moment At stands for.
func (n Alert) When() string {
	switch n.Change {
	case Opened:
		return "Since"
	case Resolved:
		return "Resolved"
	case Tested:
		return "Sent"
	}

	return "As of"
}

func (n Alert) slack() slack.Message {
	mark := ":large_orange_circle:"
	switch {
	case n.Resolved():
		mark = ":white_check_mark:"
	case n.Alert.Level == models.Critical:
		mark = ":red_circle:"
	}

	blocks := []slack.Block{
		slack.Section{Text: slack.Markdownf("%s *%s*\n%s", slack.Markdown(mark), n.Headline, n.Detail)},
		slack.Context{Elements: []slack.ContextElement{slack.Markdownf("%s · %s", n.Site, slack.Date(n.At))}},
		slack.Actions{Elements: []slack.Element{slack.Button{Label: "Open in " + brand.Name, URL: n.URL}}},
	}
	if len(n.Silence) > 0 {
		links := make([]string, len(n.Silence))
		for i, link := range n.Silence {
			links[i] = string(slack.Link(link.URL, link.Label))
		}
		blocks = append(blocks, slack.Context{Elements: []slack.ContextElement{
			slack.Markdownf("Silence for %s", slack.Markdown(strings.Join(links, " · "))),
		}})
	}

	return slack.Message{Text: slack.Markdownf("%s %s", slack.Markdown(mark), n.Headline), Blocks: blocks}
}

func (n Alert) webhook() webhook.Message {
	id := fmt.Sprintf("alert_%d_%s", n.Alert.ID, n.Change)
	switch n.Change {
	case Escalated:
		id += "_" + string(n.Alert.Level)
	case Reminded:
		id += fmt.Sprintf("_%d", n.At.Unix())
	case Tested:
		id = fmt.Sprintf("test_%d", n.At.UnixNano())
	}

	return webhook.Message{
		ID:   id,
		Type: "alert." + string(n.Change),
		Data: map[string]any{
			"alert_id":    n.Alert.ID,
			"site_id":     n.SiteID,
			"site":        n.Site,
			"rule":        n.Alert.Rule,
			"subject":     n.Alert.Subject,
			"level":       n.Alert.Level,
			"headline":    n.Headline,
			"detail":      n.Detail,
			"facts":       n.Alert.Facts.V,
			"opened_at":   n.Alert.OpenedAt.UTC().Format(time.RFC3339),
			"resolved_at": formatOptional(n.Alert.ResolvedAt),
			"url":         n.URL,
		},
	}
}

func formatOptional(at *time.Time) any {
	if at == nil {
		return nil
	}

	return at.UTC().Format(time.RFC3339)
}
