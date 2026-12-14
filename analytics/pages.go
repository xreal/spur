package analytics

import (
	"context"
	"slices"

	"app/pkg/events"
)

// PageFilter narrows page reports to one kind of device or to the paths
// that start with Prefix, such as /blog/. The zero value keeps them all.
type PageFilter struct {
	Device Device `json:"device"`
	Prefix string `json:"prefix"`
}

// Normalized keeps every device in place of one the rollups do not know.
func (f PageFilter) Normalized() PageFilter {
	f.Device = VitalsFilter{Device: f.Device}.Normalized().Device

	return f
}

func (f PageFilter) where() (string, []any) {
	sql, args := "", []any{}
	if f.Device != AnyDevice {
		sql, args = sql+" AND device = ?", append(args, string(f.Device))
	}
	if f.Prefix != "" {
		sql, args = sql+" AND startsWith(path, ?)", append(args, f.Prefix)
	}

	return sql, args
}

// Page is what visitors did on one path. Engagements count the page views
// that reported how long the page was looked at and how far it was
// scrolled; EngagedMillis and Scroll are their sums, so averages divide by
// them, never by all views.
type Page struct {
	Path           string `ch:"path" json:"path"`
	Views          uint64 `ch:"views" json:"views"`
	Visitors       uint64 `ch:"visitors" json:"visitors"`
	Engagements    uint64 `ch:"engagements" json:"engagements"`
	EngagedMillis  uint64 `ch:"engaged_ms" json:"engagedMillis"`
	Scroll         uint64 `ch:"scroll" json:"scroll"`
	OutboundClicks uint64 `ch:"outbound_clicks" json:"outboundClicks"`
}

// Pages are a period's most viewed pages, named by the filter they applied.
type Pages struct {
	Period Period     `json:"period"`
	Filter PageFilter `json:"filter"`
	Pages  []Page     `json:"pages"`
}

// Pages ranks a site's pages by views, at most limit.
func (c *ClickHouse) Pages(ctx context.Context, siteID uint32, period Period, filter PageFilter, limit int) (Pages, error) {
	filter = filter.Normalized()
	pages := Pages{Period: period, Filter: filter, Pages: []Page{}}
	narrow, args := filter.where()

	err := c.conn.Select(ctx, &pages.Pages, `
		SELECT path, sum(pageviews) AS views, uniqMerge(page_hourly.visitors) AS visitors,
			sum(page_hourly.engagements) AS engagements, sum(page_hourly.engaged_ms) AS engaged_ms,
			sum(scroll_depth) AS scroll, sum(page_hourly.outbound_clicks) AS outbound_clicks
		FROM page_hourly
		WHERE site_id = ? AND hour >= ? AND hour < ?`+narrow+`
		GROUP BY path
		HAVING views > 0 OR outbound_clicks > 0
		ORDER BY views DESC, path
		LIMIT ?`, slices.Concat([]any{siteID, period.start(), period.end()}, args, []any{limit})...)

	return pages, err
}

// Exit is one host visitors left the site for through a link.
type Exit struct {
	Domain   string `ch:"domain" json:"domain"`
	Clicks   uint64 `ch:"clicks" json:"clicks"`
	Visitors uint64 `ch:"visitors" json:"visitors"`
}

// Exits are a period's outbound clicks by host, named by their filter; the
// prefix narrows the pages they were clicked on.
type Exits struct {
	Period Period     `json:"period"`
	Filter PageFilter `json:"filter"`
	Exits  []Exit     `json:"exits"`
}

// Exits ranks the hosts a site's visitors clicked through to, at most limit.
func (c *ClickHouse) Exits(ctx context.Context, siteID uint32, period Period, filter PageFilter, limit int) (Exits, error) {
	filter = filter.Normalized()
	exits := Exits{Period: period, Filter: filter, Exits: []Exit{}}
	narrow, args := filter.where()

	err := c.conn.Select(ctx, &exits.Exits, `
		SELECT domain, sum(outbound_hourly.clicks) AS clicks, uniqMerge(outbound_hourly.visitors) AS visitors
		FROM outbound_hourly
		WHERE site_id = ? AND hour >= ? AND hour < ?`+narrow+`
		GROUP BY domain
		ORDER BY clicks DESC, domain
		LIMIT ?`, slices.Concat([]any{siteID, period.start(), period.end()}, args, []any{limit})...)

	return exits, err
}

// GoalFilter narrows goal reports like PageFilter, by the page a goal
// happened on, and to one goal for its breakdown.
type GoalFilter struct {
	PageFilter
	Goal string `json:"goal"`
}

// Normalized drops a goal name no event could carry.
func (f GoalFilter) Normalized() GoalFilter {
	f.PageFilter = f.PageFilter.Normalized()
	if !events.ValidName(f.Goal) || events.Name(f.Goal).Builtin() {
		f.Goal = ""
	}

	return f
}

// Goal is one of a merchant's own events or one of its breakdown's rows:
// how often it happened and in how many sessions.
type Goal struct {
	Key      string `ch:"key" json:"key"`
	Events   uint64 `ch:"events" json:"events"`
	Visitors uint64 `ch:"visitors" json:"visitors"`
}

// Goals are a period's custom events, most frequent first, and the visits
// that began in it under the same device filter, the base of a goal's rate.
// With a goal chosen, Sources and Pages break it down by the channel group
// its session arrived through and the page it happened on.
type Goals struct {
	Period  Period     `json:"period"`
	Filter  GoalFilter `json:"filter"`
	Visits  uint64     `json:"visits"`
	Goals   []Goal     `json:"goals"`
	Sources []Goal     `json:"sources"`
	Pages   []Goal     `json:"pages"`
}

// Goals reads a site's custom events, at most limit per list.
func (c *ClickHouse) Goals(ctx context.Context, siteID uint32, period Period, filter GoalFilter, limit int) (Goals, error) {
	filter = filter.Normalized()
	goals := Goals{Period: period, Filter: filter, Goals: []Goal{}, Sources: []Goal{}, Pages: []Goal{}}
	narrow, args := filter.where()

	tasks := []func(context.Context) error{
		func(ctx context.Context) error {
			return c.conn.Select(ctx, &goals.Goals, `
				SELECT event_name AS key, sum(custom_event_hourly.events) AS events, uniqMerge(custom_event_hourly.visitors) AS visitors
				FROM custom_event_hourly
				WHERE site_id = ? AND hour >= ? AND hour < ?`+narrow+`
				GROUP BY key
				ORDER BY events DESC, key
				LIMIT ?`, slices.Concat([]any{siteID, period.start(), period.end()}, args, []any{limit})...)
		},
		func(ctx context.Context) error {
			visits, visitArgs := "", []any{siteID, period.start(), period.end()}
			if filter.Device != AnyDevice {
				visits, visitArgs = " AND device = ?", append(visitArgs, string(filter.Device))
			}
			return c.conn.QueryRow(ctx, `
				SELECT sum(visits) FROM visit_hourly
				WHERE site_id = ? AND hour >= ? AND hour < ?`+visits, visitArgs...).Scan(&goals.Visits)
		},
	}
	if filter.Goal != "" {
		tasks = append(tasks, func(ctx context.Context) error {
			var rows []struct {
				Kind string `ch:"kind"`
				Goal
			}
			err := c.conn.Select(ctx, &rows, `
				SELECT entry.1 AS kind, entry.2 AS key,
					sum(custom_event_hourly.events) AS events, uniqMerge(custom_event_hourly.visitors) AS visitors
				FROM custom_event_hourly
				ARRAY JOIN [('source', toString(acquisition)), ('page', path)] AS entry
				WHERE site_id = ? AND hour >= ? AND hour < ?`+narrow+` AND event_name = ?
				GROUP BY kind, key
				ORDER BY kind, events DESC, key
				LIMIT ? BY kind`,
				slices.Concat([]any{siteID, period.start(), period.end()}, args, []any{filter.Goal, limit})...)
			if err != nil {
				return err
			}
			for _, row := range rows {
				if row.Kind == "source" {
					goals.Sources = append(goals.Sources, row.Goal)
				} else {
					goals.Pages = append(goals.Pages, row.Goal)
				}
			}
			return nil
		})
	}

	err := parallel(ctx, tasks...)

	return goals, err
}
