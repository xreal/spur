package commands

import (
	"context"
	"strconv"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/pkg/release"
)

// Stats prints key=value lines for scripts, such as the host CLI's status
// screen. An unreachable ClickHouse shows as clickhouse=down, never as a
// failure, so the lines from the app's database still arrive.
type Stats struct{}

func (*Stats) Name() string { return "stats" }

func (*Stats) Description() string { return "Print the installation's vital signs as key=value lines" }

// ClickHouse gets this long to answer before it counts as down...
const statsTimeout = 3 * time.Second

func (*Stats) Run(ctx context.Context, out *console.Console) error {
	sites, err := db.Table("sites").Count(ctx)
	if err != nil {
		return err
	}
	users, err := db.Table("users").Count(ctx)
	if err != nil {
		return err
	}
	ingested := ingestedToday(ctx, settings(ctx).ClickHouseURL, date.Now(ctx))

	out.Line("version=" + release.Version)
	out.Linef("sites=%d", sites)
	out.Linef("users=%d", users)
	out.Line("events_today=" + ingested.eventsToday)
	out.Line("last_event_at=" + ingested.lastEventAt)
	out.Line("clickhouse=" + ingested.clickhouse)

	return nil
}

type ingestion struct {
	eventsToday string
	lastEventAt string
	clickhouse  string
}

var unreachable = ingestion{clickhouse: "down"}

// ingestedToday reads the hourly rollup rather than raw events, so it stays
// instant on a shop with millions of events a day. The last event is looked
// up only within the newest hour that has any.
func ingestedToday(ctx context.Context, url string, now time.Time) ingestion {
	options, err := clickhouse.ParseDSN(url)
	if err != nil {
		return unreachable
	}
	options.DialTimeout = statsTimeout
	conn, err := clickhouse.Open(options)
	if err != nil {
		return unreachable
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, statsTimeout)
	defer cancel()

	var count uint64
	if err := conn.QueryRow(ctx, "SELECT sum(events) FROM site_hourly WHERE hour >= ?", now.UTC().Truncate(24*time.Hour)).Scan(&count); err != nil {
		return unreachable
	}
	var last time.Time
	if err := conn.QueryRow(ctx, "SELECT max(timestamp) FROM events WHERE timestamp >= (SELECT max(hour) FROM site_hourly)").Scan(&last); err != nil {
		return unreachable
	}

	ingested := ingestion{eventsToday: strconv.FormatUint(count, 10), clickhouse: "up"}
	if last.Unix() > 0 {
		ingested.lastEventAt = last.UTC().Format(time.RFC3339)
	}

	return ingested
}
