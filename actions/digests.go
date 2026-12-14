package actions

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/notification"

	"app/analytics"
	"app/models"
	"app/notifications"
	"app/services"
)

// Digests go out on Monday from this hour in the site's own zone.
const digestHour = 8

type digestSite struct {
	alertSite
	Currency     string     `db:"currency"`
	DigestSentOn *date.Date `db:"digest_sent_on"`
}

// SendDigests sums up the last week, Monday to Sunday, for every site with
// a channel that takes the digest. It runs every hour and sends each
// site's digest once, on the first run after Monday 8:00 there.
func SendDigests(ctx context.Context) error {
	sites, err := db.Table("sites").
		WhereIn("id", db.Table("alert_channels").Select("site_id").WhereEq("digest", true)).
		Select("id", "name", "timezone", "currency", "digest_sent_on").
		OrderBy("id").
		Get[digestSite](ctx)
	if err != nil {
		return err
	}

	for _, site := range sites {
		if site.zone, err = time.LoadLocation(site.Timezone); err != nil {
			return err
		}
		local := date.Now(ctx).In(site.zone)
		today := date.Of(local)
		if local.Weekday() != time.Monday || local.Hour() < digestHour || site.DigestSentOn != nil && *site.DigestSentOn == today {
			continue
		}
		if err := sendDigest(ctx, site, today, local); err != nil {
			return err
		}
	}

	return nil
}

func sendDigest(ctx context.Context, site digestSite, today date.Date, local time.Time) error {
	week := analytics.LastDays(today.AddDays(-1), 7).AsOf(local)
	pulse, err := services.From(ctx).Analytics.Pulse(ctx, uint32(site.ID), site.Currency, week)
	if err != nil {
		return err
	}
	since := week.From.In(site.zone)
	incidents, err := model.Query[models.MonitorIncident]().WhereEq("site_id", site.ID).WhereGe("started_at", since).Count(ctx)
	if err != nil {
		return err
	}
	alerts, err := model.Query[models.Alert]().WhereEq("site_id", site.ID).WhereGe("opened_at", since).Count(ctx)
	if err != nil {
		return err
	}
	channels, err := model.Query[models.AlertChannel]().WhereEq("site_id", site.ID).WhereEq("digest", true).OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	digest := notifications.Digest{
		Site:      site.Name,
		SiteID:    site.ID,
		Week:      fmt.Sprintf("%s – %s", week.From.Format("2 Jan"), week.To.Format("2 Jan 2006")),
		Monday:    today.String(),
		Figures:   weekFigures(pulse),
		Incidents: int(incidents),
		Alerts:    int(alerts),
		URL:       ScreenURL(ctx, site.ID, ""),
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("sites").WhereEq("id", site.ID).Update(ctx, db.Values{"digest_sent_on": today}); err != nil {
			return err
		}

		return notification.QueueAll(ctx, digest, channels)
	})
}

func weekFigures(pulse analytics.Pulse) []notifications.Figure {
	now, before := pulse.Current, pulse.Previous
	conversion := func(t analytics.Totals) float64 {
		if t.Visits.Count == 0 {
			return 0
		}
		return float64(t.Visits.Purchased) / float64(t.Visits.Count)
	}

	return []notifications.Figure{
		{Label: "Revenue", Value: money(now.Revenue, pulse.Currency), Change: change(float64(now.Revenue), float64(before.Revenue))},
		{Label: "Orders", Value: grouped(now.Orders), Change: change(float64(now.Orders), float64(before.Orders))},
		{Label: "Visits", Value: grouped(int64(now.Visits.Count)), Change: change(float64(now.Visits.Count), float64(before.Visits.Count))},
		{Label: "Conversion", Value: fmt.Sprintf("%.1f%%", 100*conversion(now)), Change: change(conversion(now), conversion(before))},
	}
}

// change is the move against the week before; a week before with nothing
// has no percentage to compare with.
func change(now, before float64) string {
	if before == 0 {
		return "–"
	}

	return fmt.Sprintf("%+.0f%%", math.Round(100*(now-before)/before))
}

func money(cents int64, currency string) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}

	return fmt.Sprintf("%s%s %s.%02d", sign, currency, grouped(cents/100), cents%100)
}

func grouped(n int64) string {
	digits := strconv.FormatInt(n, 10)
	for i := len(digits) - 3; i > 0 && digits[i-1] != '-'; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}

	return digits
}
