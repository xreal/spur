package catalog

import (
	"fmt"
	"slices"
)

// planner writes a metric's reads and folds what they return into its
// rows. Nothing a widget sends reaches the SQL but through arguments.
type planner interface {
	sql(p Plan, s scope) []Statement
	// reads is how many statements sql writes.
	reads() int
	rows(results [][]Row) []Row
}

// oneRead is a planner whose single statement selects its rows.
type oneRead struct{}

func (oneRead) reads() int { return 1 }

func (oneRead) rows(results [][]Row) []Row { return results[0] }

type scope struct {
	siteID   uint32
	currency string
	window   Window
}

// hours scopes a read of an hourly rollup to the site and the window.
func (s scope) hours() (string, []any) {
	return "site_id = ? AND hour >= ? AND hour < ?", []any{s.siteID, s.window.Start, s.window.End}
}

var keys = map[Dimension]string{
	Total:   "''",
	Day:     "toString(toDate(hour, ?))",
	Store:   "channel",
	Device:  "toString(device)",
	Channel: "toString(acquisition)",
	Page:    "path",
	Prop:    "prop_value",
}

func (s scope) key(by Dimension) (string, []any) {
	if by == Day {
		return keys[Day], []any{s.window.Zone}
	}

	return keys[by], nil
}

// order lists days in order and everything else largest first.
func order(p Plan) (string, []any) {
	switch p.query.By {
	case Total:
		return "", nil
	case Day:
		return "ORDER BY key", nil
	}

	return "ORDER BY value DESC, key LIMIT ?", []any{p.query.Limit}
}

// rollup reads one hourly rollup: value over the metric's view, prop over
// the props rollup when split by a prop. A valued metric leaves out rows
// without a single value, which have no average or percentile.
type rollup struct {
	oneRead
	value, prop string
	valued      bool
}

func (r rollup) sql(p Plan, s scope) []Statement {
	view, value := p.Metric.View, r.value
	if p.query.By == Prop {
		view, value = "custom_event_props_hourly", r.prop
	}
	if p.Metric.Measured() && p.Unit != Money {
		value = "(" + value + ") / 100"
	}

	key, keyArgs := s.key(p.query.By)
	where, whereArgs := s.hours()
	if p.Metric.NeedsEvent {
		where, whereArgs = where+" AND event_name = ?", append(whereArgs, p.query.Event)
	}
	if p.query.By == Prop {
		where, whereArgs = where+" AND prop_key = ?", append(whereArgs, p.query.Prop)
	}
	having := ""
	if r.valued {
		having = "HAVING sum(valued_events) > 0"
	}
	orderBy, orderArgs := order(p)

	return []Statement{{SQL: fmt.Sprintf(`
		SELECT %s AS key, toFloat64(%s) AS value
		FROM %s
		WHERE %s
		GROUP BY key
		%s
		%s`, key, value, view, where, having, orderBy), Args: slices.Concat(keyArgs, whereArgs, orderArgs)}}
}

// rate puts a custom event's count over the sessions of the same key.
type rate struct{ oneRead }

func (rate) sql(p Plan, s scope) []Statement {
	key, keyArgs := s.key(p.query.By)
	where, whereArgs := s.hours()
	orderBy, orderArgs := order(p)

	return []Statement{{SQL: fmt.Sprintf(`
		SELECT key, if(seen = 0, 0, happened * 100 / seen) AS value
		FROM (SELECT %[1]s AS key, uniqMerge(visitors) AS seen FROM site_hourly WHERE %[2]s GROUP BY key) AS sessions
		LEFT JOIN (
			SELECT %[1]s AS key, sum(events) AS happened FROM custom_event_hourly WHERE %[2]s AND event_name = ? GROUP BY key
		) AS custom USING key
		%[3]s`, key, where, orderBy),
		Args: slices.Concat(keyArgs, whereArgs, keyArgs, whereArgs, []any{p.query.Event}, orderArgs)}}
}

// presence compares sessions with the event to all others, from the rows
// custom_event_sessions keeps per session and UTC day. A session counts in
// the period its first custom event or purchase falls in. "Without" is the
// site's sessions of those days less the ones with the event, so both
// together always make the whole. Revenue is what the browser saw bought in
// the site's currency, not the ledger. The session rows and the site's
// sessions are two reads of about equal cost, so they run side by side.
type presence struct {
	// count is what the metric counts per session on one side.
	count func(side) float64
}

// side is the sessions with the event, or those without it.
type side struct {
	sessions, converted, revenue float64
}

func (presence) reads() int { return 2 }

func (presence) sql(p Plan, s scope) []Statement {
	w := s.window

	return []Statement{
		{SQL: `
			SELECT entry.1 AS key, entry.2 AS value
			FROM (
				SELECT
					countIf(with_event) AS with_sessions,
					countIf(with_event AND bought) AS with_converted,
					sumIf(spent, with_event) AS with_revenue,
					countIf(bought) AS converted,
					sum(spent) AS revenue
				FROM (
					SELECT
						max(has(event_names, ?)) AS with_event,
						sum(purchases) > 0 AS bought,
						if(max(order_currency) = ?, sum(order_cents), 0) AS spent
					FROM custom_event_sessions
					WHERE site_id = ? AND day >= toDate(?) AND day <= toDate(?)
					GROUP BY day, session_id
					HAVING min(first_hour) >= ? AND min(first_hour) < ?
				)
			)
			ARRAY JOIN [
				('with_sessions', toFloat64(with_sessions)),
				('with_converted', toFloat64(with_converted)),
				('with_revenue', toFloat64(with_revenue)),
				('converted', toFloat64(converted)),
				('revenue', toFloat64(revenue))
			] AS entry`,
			Args: []any{p.query.Event, s.currency, s.siteID, w.Start, w.End, w.Start, w.End}},
		{SQL: `
			SELECT 'sessions' AS key, toFloat64(sum(day_sessions)) AS value
			FROM (
				SELECT uniqMerge(visitors) AS day_sessions FROM site_hourly
				WHERE site_id = ? AND hour >= ? AND hour < ?
				GROUP BY toDate(hour)
			)`,
			Args: []any{s.siteID, w.Start, w.End}},
	}
}

func (r presence) rows(results [][]Row) []Row {
	tally := map[string]float64{}
	for _, row := range slices.Concat(results...) {
		tally[row.Key] = row.Value
	}
	with := side{sessions: tally["with_sessions"], converted: tally["with_converted"], revenue: tally["with_revenue"]}
	without := side{
		sessions:  tally["sessions"] - with.sessions,
		converted: tally["converted"] - with.converted,
		revenue:   tally["revenue"] - with.revenue,
	}

	return []Row{{Key: "with", Value: r.perSession(with)}, {Key: "without", Value: r.perSession(without)}}
}

func (r presence) perSession(s side) float64 {
	if s.sessions <= 0 {
		return 0
	}

	return r.count(s) / s.sessions
}
