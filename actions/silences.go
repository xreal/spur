package actions

import (
	"context"
	"errors"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/models"
	"app/notifications"
)

// Silence is how long an alert stays quiet, for maintenance or a false alarm.
type Silence struct {
	Key   string        `json:"key"`
	Label string        `json:"label"`
	For   time.Duration `json:"-"`
}

var Silences = []Silence{
	{Key: "30m", Label: "30 minutes", For: 30 * time.Minute},
	{Key: "1h", Label: "1 hour", For: time.Hour},
	{Key: "6h", Label: "6 hours", For: 6 * time.Hour},
	{Key: "1d", Label: "1 day", For: 24 * time.Hour},
	{Key: "1w", Label: "1 week", For: 7 * 24 * time.Hour},
}

// A silence link outlives the longest silence, so the link of an alert
// that lasts a week still works for another.
const silenceLinkLifetime = 30 * 24 * time.Hour

var ErrAlertOver = errors.New("alerts: the alert is over")

func SilenceKeys() []string {
	keys := make([]string, len(Silences))
	for i, silence := range Silences {
		keys[i] = silence.Key
	}

	return keys
}

func SilenceFor(key string) (Silence, bool) {
	i := slices.IndexFunc(Silences, func(s Silence) bool { return s.Key == key })
	if i < 0 {
		return Silence{}, false
	}

	return Silences[i], true
}

// SilenceAlert holds an open alert quiet for the silence's time from now.
// A new silence replaces the last, so it shortens as well as extends.
func SilenceAlert(ctx context.Context, alertID int64, silence Silence) error {
	return setSilence(ctx, alertID, date.Now(ctx).Add(silence.For))
}

// ResumeAlert lets an alert speak again. A recovery the silence held back
// is announced with the next evaluation; a condition that goes on is not
// announced again, as whoever resumed it knows.
func ResumeAlert(ctx context.Context, alertID int64) error {
	return setSilence(ctx, alertID, nil)
}

func setSilence(ctx context.Context, alertID int64, until any) error {
	updated, err := model.Query[models.Alert]().
		WhereEq("id", alertID).
		WhereNull("resolved_at").
		Update(ctx, db.Values{"silenced_until": until})
	if err != nil {
		return err
	}
	if updated == 0 {
		return ErrAlertOver
	}

	return nil
}

// silenceLinks are signed, so a click from an email works without signing
// in; each one leads to a page that asks once, because mail scanners open
// every link of a message.
func silenceLinks(ctx context.Context, alert models.Alert) ([]notifications.Link, error) {
	links := make([]notifications.Link, len(Silences))
	for i, silence := range Silences {
		url, err := urls.TemporarySignedRoute(ctx, "alerts.silence", silenceLinkLifetime, "alert", alert.ID, "silence", silence.Key)
		if err != nil {
			return nil, err
		}
		links[i] = notifications.Link{Label: silence.Label, URL: url}
	}

	return links, nil
}
