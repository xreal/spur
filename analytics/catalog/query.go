package catalog

import (
	"cmp"
	"errors"
	"slices"
	"time"

	"app/pkg/events"
)

// Query is what a widget asks for. Boards store it, so every field is
// checked again before it reaches SQL.
type Query struct {
	Metric string `json:"metric"`
	// Event is the merchant's own event the metric reads.
	Event string `json:"event,omitempty"`
	// Unit is what the event's value measures; Number when left out.
	Unit Unit      `json:"unit,omitempty"`
	By   Dimension `json:"by,omitempty"`
	// Prop names the key to split by when By is Prop.
	Prop  string `json:"prop,omitempty"`
	Limit int    `json:"limit,omitzero"`
	// Combine makes the query a derived metric: this one row by row
	// against a second metric split the same way.
	Combine *Combination `json:"combine,omitempty"`
}

// Combination is the second metric of a derived one and how the two meet.
// It has no Combine of its own, so derived metrics never nest.
type Combination struct {
	Op     Operator `json:"op"`
	Metric string   `json:"metric"`
	Event  string   `json:"event,omitempty"`
	Unit   Unit     `json:"unit,omitempty"`
}

// Operator joins two metrics row by row.
type Operator string

const (
	// Ratio is A / B, such as revenue per signup.
	Ratio Operator = "ratio"
	// Difference is A − B in their shared unit.
	Difference Operator = "difference"
	// PercentOf is A / B × 100, printed as a percentage.
	PercentOf Operator = "percent"
)

var (
	ErrUnknownMetric   = errors.New("catalog: no such metric")
	ErrNoEvent         = errors.New("catalog: the metric needs one of the site's own events")
	ErrNotSplittable   = errors.New("catalog: the metric cannot be split this way")
	ErrNoProp          = errors.New("catalog: splitting by a prop needs its key")
	ErrUnknownUnit     = errors.New("catalog: a value is measured in money, seconds, pieces or a number")
	ErrUnknownOperator = errors.New("catalog: metrics combine as a ratio, a difference or a percentage")
	ErrNotCombinable   = errors.New("catalog: pages are too many to line up two metrics")
	ErrUnitsDiffer     = errors.New("catalog: only metrics of the same unit can be subtracted")
	ErrDerivedTwice    = errors.New("catalog: a derived metric cannot be combined again")
)

const (
	defaultLimit = 10
	maxLimit     = 100
)

// Plan is a query the catalog accepted, with the unit its values carry.
type Plan struct {
	Metric Metric
	Unit   Unit
	query  Query
	// A derived plan reads its two metrics as parts and joins their rows
	// with op.
	parts []Plan
	op    Operator
}

// Prepare checks q against the catalog.
func Prepare(q Query) (Plan, error) {
	if q.Limit <= 0 || q.Limit > maxLimit {
		q.Limit = defaultLimit
	}
	plan, err := prepare(q)
	if err != nil || q.Combine == nil {
		return plan, err
	}

	return plan.combine(*q.Combine)
}

func prepare(q Query) (Plan, error) {
	metric, ok := Lookup(q.Metric)
	switch {
	case !ok:
		return Plan{}, ErrUnknownMetric
	case metric.NeedsEvent && (!events.ValidName(q.Event) || events.Name(q.Event).Builtin()):
		return Plan{}, ErrNoEvent
	case !metric.Splits(q.By):
		return Plan{}, ErrNotSplittable
	case q.By == Prop && !events.ValidName(q.Prop):
		return Plan{}, ErrNoProp
	case metric.formula != nil:
		return derive(metric, q)
	}

	unit := metric.Unit
	if metric.Measured() {
		unit = cmp.Or(q.Unit, Number)
		if !slices.Contains(measures, unit) {
			return Plan{}, ErrUnknownUnit
		}
	}

	return Plan{Metric: metric, Unit: unit, query: q}, nil
}

// derive plans a metric that is a fixed combination of two others, under
// its own name and unit.
func derive(metric Metric, q Query) (Plan, error) {
	first, err := prepare(Query{Metric: metric.formula.first, By: q.By, Limit: q.Limit})
	if err != nil {
		return Plan{}, err
	}
	plan, err := first.combine(Combination{Op: metric.formula.op, Metric: metric.formula.second})
	if err != nil {
		return Plan{}, err
	}
	plan.Metric, plan.Unit = metric, metric.Unit

	return plan, nil
}

// combine adds the second metric with the first one's split. Both parts
// read up to the largest limit, so the rows they share line up before the
// derived values are ranked and cut to the widget's limit.
func (p Plan) combine(c Combination) (Plan, error) {
	if !slices.Contains([]Operator{Ratio, Difference, PercentOf}, c.Op) {
		return Plan{}, ErrUnknownOperator
	}
	if p.query.By == Page {
		return Plan{}, ErrNotCombinable
	}
	other, err := prepare(Query{Metric: c.Metric, Event: c.Event, Unit: c.Unit, By: p.query.By, Prop: p.query.Prop, Limit: maxLimit})
	if err != nil {
		return Plan{}, err
	}
	if len(p.parts) > 0 || len(other.parts) > 0 {
		return Plan{}, ErrDerivedTwice
	}
	if c.Op == Difference && other.Unit != p.Unit {
		return Plan{}, ErrUnitsDiffer
	}

	first := p
	first.query.Limit = maxLimit
	derived := Plan{Metric: p.Metric, Unit: p.Unit, query: p.query, parts: []Plan{first, other}, op: c.Op}
	switch c.Op {
	case Ratio:
		derived.Unit = Number
	case PercentOf:
		derived.Unit = Share
	}

	return derived, nil
}

// MaxDays is how far back the plan may read, the shorter cap of its
// parts; 0 leaves it open.
func (p Plan) MaxDays() int {
	days := p.Metric.MaxDays
	for _, part := range p.parts {
		if part.Metric.MaxDays > 0 && (days == 0 || part.Metric.MaxDays < days) {
			days = part.Metric.MaxDays
		}
	}

	return days
}

// Window is the stretch of UTC hours a plan reads, and the zone its days
// are counted in.
type Window struct {
	Start, End time.Time
	Zone       string
}

// Statement is one parametrized read selecting key and value rows.
type Statement struct {
	SQL  string
	Args []any
}

// Row is one key and its value. Money is in minor units of the site's
// currency, a share is a ratio.
type Row struct {
	Key   string  `ch:"key" json:"key"`
	Value float64 `ch:"value" json:"value"`
}

// Statements are the plan's reads for one site. They are independent and
// may run at once.
func (p Plan) Statements(siteID uint32, currency string, window Window) []Statement {
	s := scope{siteID: siteID, currency: currency, window: window}
	var statements []Statement
	for _, metric := range p.metrics() {
		statements = append(statements, metric.Metric.plan.sql(metric, s)...)
	}

	return statements
}

// Rows are the plan's rows from what its statements returned, in order.
// A derived row needs the first metric's key; a ratio or percentage needs
// a second value other than 0, since a missing value is never a zero.
func (p Plan) Rows(results ...[]Row) []Row {
	folded := make([][]Row, 0, 2)
	for _, metric := range p.metrics() {
		reads := metric.Metric.plan.reads()
		folded = append(folded, metric.Metric.plan.rows(results[:reads]))
		results = results[reads:]
	}
	if len(p.parts) == 0 {
		return folded[0]
	}

	first, second := folded[0], folded[1]
	others := make(map[string]float64, len(second))
	for _, row := range second {
		others[row.Key] = row.Value
	}
	rows := make([]Row, 0, len(first))
	for _, row := range first {
		other, ok := others[row.Key]
		switch p.op {
		case Difference:
			rows = append(rows, Row{Key: row.Key, Value: row.Value - other})
		default:
			if ok && other != 0 {
				rows = append(rows, Row{Key: row.Key, Value: row.Value / other})
			}
		}
	}

	return p.ranked(rows)
}

// metrics are the plans that read: the plan itself, or the two parts of a
// derived one.
func (p Plan) metrics() []Plan {
	if len(p.parts) == 0 {
		return []Plan{p}
	}

	return p.parts
}

// ranked orders derived rows the way a single metric's statement would:
// totals, days and presence keep the first metric's order, everything else
// goes largest first and is cut to the limit.
func (p Plan) ranked(rows []Row) []Row {
	if slices.Contains([]Dimension{Total, Day, Presence}, p.query.By) {
		return rows
	}
	slices.SortFunc(rows, func(a, b Row) int {
		return cmp.Or(cmp.Compare(b.Value, a.Value), cmp.Compare(a.Key, b.Key))
	})

	return rows[:min(len(rows), p.query.Limit)]
}
