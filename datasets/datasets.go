// Package datasets reads a merchant's own figures: ad spend, unit costs and
// targets. Each kind has a fixed shape, so every value joins Spur's figures
// over a dimension both sides know, and nothing but numbers and bounded
// keys gets in. It parses and checks rows; storing them is up to actions.
package datasets

import (
	"fmt"
	"slices"

	"go.laravel.com/date"
)

// Kind is one of the shapes a merchant may import.
type Kind string

const (
	// AdSpend is what a day's ads cost per channel and, optionally, campaign.
	AdSpend Kind = "ad_spend"
	// ProductCosts is what one unit of a SKU costs from a day on.
	ProductCosts Kind = "product_costs"
	// Targets is a month's goal for net sales and orders.
	Targets Kind = "targets"
)

// Kinds lists every kind in the order the screen shows them.
var Kinds = []Kind{AdSpend, ProductCosts, Targets}

func (k Kind) Known() bool {
	return slices.Contains(Kinds, k)
}

// Since is the day a unit cost without a start date applies from: always.
var Since = date.Date{Year: 1970, Month: 1, Day: 1}

// The keys of a target row: which of the shop's figures it aims for.
const (
	NetSalesTarget = "net_sales"
	OrdersTarget   = "orders"
)

// Row is one value of a dataset. Day is the ad spend's day, the first day a
// unit cost applies or the first of a target's month; Channel only carries
// ad spend's channel group. Key is the campaign, the SKU or the target's
// figure. Money is in minor units of the site's currency. A Value of 0
// removes the row.
type Row struct {
	Day     date.Date `json:"day"`
	Channel string    `json:"channel,omitempty"`
	Key     string    `json:"key,omitempty"`
	Value   int64     `json:"value"`
}

// Identity is what a row is found by: importing a row with the same one
// replaces its value.
type Identity struct {
	Day     date.Date
	Channel string
	Key     string
}

func (r Row) Identity() Identity {
	return Identity{Day: r.Day, Channel: r.Channel, Key: r.Key}
}

// Limits bound what one import or one site may hold. A site's datasets stay
// small next to its events; these keep a runaway script from changing that.
const (
	MaxRows      = 50_000
	MaxKeyRunes  = 128
	MaxCampaigns = 5_000
	MaxSKUs      = 100_000
)

// MaxKeys is how many distinct keys a site may keep in a dataset of kind k:
// campaigns per channel for ad spend, SKUs for unit costs.
func (k Kind) MaxKeys() int {
	switch k {
	case AdSpend:
		return MaxCampaigns
	case ProductCosts:
		return MaxSKUs
	}

	return 0
}

// Problem is why one line of a file or one row of a request was refused.
// Line counts from 1, like a spreadsheet's rows.
type Problem struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

func (p Problem) Error() string {
	return fmt.Sprintf("line %d: %s", p.Line, p.Message)
}

// Record is one line of a file or one row of a request, by column name.
type Record struct {
	Line   int
	Fields map[string]string
}

// Options are what rows may leave out: the channel of a file that only
// holds one, and the currency the amounts are written in.
type Options struct {
	Currency string
	Channel  string
}

// Parse turns records into rows, in the order they came. Ad spend repeated
// for a day, channel and campaign adds up, as an export split by ad group
// does; a unit cost or target given twice is a mistake. Nothing is parsed
// for keeps unless every record is right, so a file is imported whole or
// not at all.
func Parse(kind Kind, records []Record, options Options) ([]Row, []Problem) {
	shape := shapes[kind]
	var (
		rows     []Row
		problems []Problem
		seen     = map[Identity]int{}
	)
	for _, record := range records {
		parsed, err := shape.parse(record.Fields, options)
		if err != nil {
			problems = append(problems, Problem{Line: record.Line, Message: err.Error()})
			continue
		}
		for _, row := range parsed {
			at, repeated := seen[row.Identity()]
			switch {
			case !repeated:
				seen[row.Identity()] = len(rows)
				rows = append(rows, row)
			case shape.adds:
				rows[at].Value += row.Value
			default:
				problems = append(problems, Problem{Line: record.Line, Message: shape.repeated(row)})
			}
		}
	}
	if len(problems) > 0 {
		return nil, problems
	}

	return rows, nil
}

// Span is the first and last day the rows name.
func Span(rows []Row) (first, last date.Date) {
	for i, row := range rows {
		if i == 0 || row.Day.Before(first) {
			first = row.Day
		}
		if i == 0 || row.Day.After(last) {
			last = row.Day
		}
	}

	return first, last
}

// Delta is what one import changed about one row, as ClickHouse sums it:
// the difference in value, and +1 when the row appeared or -1 when it went.
type Delta struct {
	SiteID  uint32    `json:"site"`
	Dataset Kind      `json:"dataset"`
	Day     date.Date `json:"day"`
	Channel string    `json:"channel,omitempty"`
	Key     string    `json:"key,omitempty"`
	Value   int64     `json:"value"`
	Entries int64     `json:"entries,omitzero"`
}

// Change is the delta that takes a row from was to now, and whether there
// is one at all. A value of 0 is no row.
func Change(siteID uint32, kind Kind, was int64, now Row) (Delta, bool) {
	delta := Delta{SiteID: siteID, Dataset: kind, Day: now.Day, Channel: now.Channel, Key: now.Key, Value: now.Value - was}
	switch {
	case was == 0 && now.Value != 0:
		delta.Entries = 1
	case was != 0 && now.Value == 0:
		delta.Entries = -1
	}

	return delta, delta.Value != 0 || delta.Entries != 0
}
