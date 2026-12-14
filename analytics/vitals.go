package analytics

import (
	"context"
	"math"
	"time"

	"go.laravel.com/date"
)

// Rating is Google's verdict on a vital.
type Rating string

const (
	RatedGood             Rating = "good"
	RatedNeedsImprovement Rating = "needs_improvement"
	RatedPoor             Rating = "poor"
)

// threshold is where Google draws a vital's lines, in the unit events store
// it: good up to good, poor above poor. 009_vitals.sql counts page loads by
// the same lines.
type threshold struct{ good, poor float64 }

func (t threshold) rate(value float64) Rating {
	switch {
	case value <= t.good:
		return RatedGood
	case value <= t.poor:
		return RatedNeedsImprovement
	}

	return RatedPoor
}

var (
	ttfbLines = threshold{800, 1800}
	lcpLines  = threshold{2500, 4000}
	inpLines  = threshold{200, 500}
	clsLines  = threshold{100, 250} // thousandths
)

// Reading is one vital over many page loads: its percentiles, how many
// loads Google rates good, needing improvement or poor, and the rating of
// its 75th percentile. Times are milliseconds, layout shift is unitless. A
// vital nobody measured has no rating.
type Reading struct {
	P50              float64 `json:"p50"`
	P75              float64 `json:"p75"`
	P95              float64 `json:"p95"`
	Good             uint64  `json:"good"`
	NeedsImprovement uint64  `json:"needsImprovement"`
	Poor             uint64  `json:"poor"`
	Rating           Rating  `json:"rating"`
}

func (r Reading) Samples() uint64 {
	return r.Good + r.NeedsImprovement + r.Poor
}

// GoodShare is the share of page loads Google rates good.
func (r Reading) GoodShare() float64 {
	if r.Samples() == 0 {
		return 0
	}

	return float64(r.Good) / float64(r.Samples())
}

// Assessment is Google's verdict on the core web vitals together.
type Assessment string

const (
	CoreVitalsPassed Assessment = "passed"
	CoreVitalsFailed Assessment = "failed"
)

// Vitals are the four vitals of a period or a day. TTFB is no core vital;
// it explains a slow LCP.
type Vitals struct {
	LCP        Reading    `json:"lcp"`
	INP        Reading    `json:"inp"`
	CLS        Reading    `json:"cls"`
	TTFB       Reading    `json:"ttfb"`
	Assessment Assessment `json:"assessment"`
}

// assess passes the core vitals when each one measured is good at the 75th
// percentile. Browsers that measure no INP or layout shift leave theirs out
// rather than failing the shop; with nothing measured there is no verdict.
func (v Vitals) assess() Assessment {
	verdict := Assessment("")
	for _, reading := range []Reading{v.LCP, v.INP, v.CLS} {
		switch reading.Rating {
		case "":
		case RatedGood:
			verdict = CoreVitalsPassed
		default:
			return CoreVitalsFailed
		}
	}

	return verdict
}

// Device narrows vitals to one kind of device; the empty one keeps all.
type Device string

const (
	AnyDevice Device = ""
	Desktop   Device = "desktop"
	Mobile    Device = "mobile"
	Tablet    Device = "tablet"
)

// VitalsFilter narrows vitals to one store channel or one kind of device.
// The zero value keeps them all.
type VitalsFilter struct {
	Channel string `json:"channel"`
	Device  Device `json:"device"`
}

// Normalized keeps every device in place of one the rollups do not know.
func (f VitalsFilter) Normalized() VitalsFilter {
	switch f.Device {
	case Desktop, Mobile, Tablet:
	default:
		f.Device = AnyDevice
	}

	return f
}

// where narrows a query on a vitals rollup or on events, whose channel and
// device columns match.
func (f VitalsFilter) where() (string, []any) {
	sql, args := "", []any{}
	if f.Channel != "" {
		sql, args = sql+" AND channel = ?", append(args, f.Channel)
	}
	if f.Device != AnyDevice {
		sql, args = sql+" AND device = ?", append(args, string(f.Device))
	}

	return sql, args
}

// VitalsDay pairs a day with the day at the same position of the period
// before.
type VitalsDay struct {
	Date     date.Date `json:"date"`
	Current  Vitals    `json:"current"`
	Previous Vitals    `json:"previous"`
}

// VitalsSummary names the period and filter it was read for, so a late
// answer for an earlier choice can never pass for the current one.
type VitalsSummary struct {
	Period   Period       `json:"period"`
	Filter   VitalsFilter `json:"filter"`
	Current  Vitals       `json:"current"`
	Previous Vitals       `json:"previous"`
	Days     []VitalsDay  `json:"days"`
}

// VitalsSummary reads how fast a site felt to its visitors in period and
// in the period before, each also day by day in the site's time zone, in
// one scan of vitals_hourly.
func (c *ClickHouse) VitalsSummary(ctx context.Context, siteID uint32, period Period, filter VitalsFilter) (VitalsSummary, error) {
	filter = filter.Normalized()
	previous := period.Previous()
	summary := VitalsSummary{Period: period, Filter: filter, Days: make([]VitalsDay, period.Days())}

	narrowed, filterArgs := filter.where()
	args := append([]any{period.start(), period.timezone(), siteID, previous.start(), previous.end(), period.start(), period.end()}, filterArgs...)

	var rows []struct {
		IsTotal uint64    `ch:"is_total"`
		Current bool      `ch:"current"`
		Day     time.Time `ch:"day"`
		vitalsRow
	}
	err := c.conn.Select(ctx, &rows, `
		SELECT
			grouping(day) AS is_total,
			toBool(hour >= ?) AS current,
			toDate(hour, ?) AS day,
			quantilesTDigestMerge(0.5, 0.75, 0.95)(lcp_quantiles) AS lcp,
			[sum(lcp_good), sum(lcp_needs_improvement), sum(lcp_poor)] AS lcp_ratings,
			quantilesTDigestMerge(0.5, 0.75, 0.95)(inp_quantiles) AS inp,
			[sum(inp_good), sum(inp_needs_improvement), sum(inp_poor)] AS inp_ratings,
			quantilesTDigestMerge(0.5, 0.75, 0.95)(cls_quantiles) AS cls,
			[sum(cls_good), sum(cls_needs_improvement), sum(cls_poor)] AS cls_ratings,
			quantilesTDigestMerge(0.5, 0.75, 0.95)(ttfb_quantiles) AS ttfb,
			[sum(ttfb_good), sum(ttfb_needs_improvement), sum(ttfb_poor)] AS ttfb_ratings
		FROM vitals_hourly
		WHERE site_id = ? AND (hour >= ? AND hour < ? OR hour >= ? AND hour < ?)`+narrowed+`
		GROUP BY GROUPING SETS ((current, day), (current))`, args...)
	if err != nil {
		return VitalsSummary{}, err
	}

	daily := make(map[date.Date]Vitals, 2*period.Days())
	for _, row := range rows {
		if row.IsTotal == 1 {
			if row.Current {
				summary.Current = row.vitals()
			} else {
				summary.Previous = row.vitals()
			}
			continue
		}
		daily[date.Of(row.Day)] = row.vitals()
	}
	for i := range summary.Days {
		summary.Days[i] = VitalsDay{Date: period.From.AddDays(i), Current: daily[period.From.AddDays(i)], Previous: daily[previous.From.AddDays(i)]}
	}

	return summary, nil
}

// vitalsRow holds each vital's merged 50th, 75th and 95th percentile and
// its good, needs improvement and poor counts.
type vitalsRow struct {
	LCP         []float32 `ch:"lcp"`
	LCPRatings  []uint64  `ch:"lcp_ratings"`
	INP         []float32 `ch:"inp"`
	INPRatings  []uint64  `ch:"inp_ratings"`
	CLS         []float32 `ch:"cls"`
	CLSRatings  []uint64  `ch:"cls_ratings"`
	TTFB        []float32 `ch:"ttfb"`
	TTFBRatings []uint64  `ch:"ttfb_ratings"`
}

func (r vitalsRow) vitals() Vitals {
	v := Vitals{
		LCP:  reading(r.LCP, r.LCPRatings, lcpLines, 1),
		INP:  reading(r.INP, r.INPRatings, inpLines, 1),
		CLS:  reading(r.CLS, r.CLSRatings, clsLines, 1000),
		TTFB: reading(r.TTFB, r.TTFBRatings, ttfbLines, 1),
	}
	v.Assessment = v.assess()

	return v
}

// reading rates a vital in the unit events store it and shows it in its
// own: per is how many stored units make one shown.
func reading(quantiles []float32, ratings []uint64, lines threshold, per float64) Reading {
	r := Reading{Good: ratings[0], NeedsImprovement: ratings[1], Poor: ratings[2]}
	if r.Samples() == 0 {
		return r
	}

	stored := func(i int) float64 { return math.Round(float64(quantiles[i])) }
	r.P50, r.P75, r.P95 = stored(0)/per, stored(1)/per, stored(2)/per
	r.Rating = lines.rate(stored(1))

	return r
}

// PageVitals is a page's 75th percentile of each loading vital. Loads are
// the page loads that measured LCP; a vital none of them measured is nil.
type PageVitals struct {
	Path  string   `ch:"path" json:"path"`
	Loads uint64   `ch:"loads" json:"loads"`
	LCP   float64  `ch:"lcp" json:"lcp"`
	INP   *float64 `ch:"inp" json:"inp"`
	TTFB  *float64 `ch:"ttfb" json:"ttfb"`
}

// SlowestPages ranks a site's pages by their 75th percentile LCP, at most
// limit, leaving out pages with fewer than minSamples loads, whose few
// readings would mislead. Pages count per UTC day, so the edges of a
// period in another time zone shift by its offset; a ranking can bear that.
func (c *ClickHouse) SlowestPages(ctx context.Context, siteID uint32, period Period, filter VitalsFilter, minSamples uint64, limit int) ([]PageVitals, error) {
	narrowed, filterArgs := filter.Normalized().where()
	args := append([]any{siteID, period.From.String(), period.To.String()}, filterArgs...)

	var pages []PageVitals
	err := c.conn.Select(ctx, &pages, `
		SELECT
			path,
			sum(lcp_samples) AS loads,
			toFloat64(round(quantileTDigestMerge(0.75)(lcp_p75))) AS lcp,
			if(sum(inp_samples) > 0, toFloat64(round(quantileTDigestMerge(0.75)(inp_p75))), NULL) AS inp,
			if(sum(ttfb_samples) > 0, toFloat64(round(quantileTDigestMerge(0.75)(ttfb_p75))), NULL) AS ttfb
		FROM vitals_page_daily
		WHERE site_id = ? AND day >= ? AND day <= ?`+narrowed+`
		GROUP BY path
		HAVING loads >= ?
		ORDER BY lcp DESC, loads DESC, path
		LIMIT ?`, append(args, max(minSamples, 1), limit)...)

	return pages, err
}

// SpeedConversionDays bounds the visits SpeedConversion reads from raw
// events, which no rollup keeps per visit.
const SpeedConversionDays = 30

// speedLimits are the upper bounds of SpeedConversion's buckets, in
// milliseconds of the landing page's LCP: the last two are Google's lines.
var speedLimits = []uint32{1500, 2500, 4000}

// SpeedBucket counts the visits whose landing page painted its largest
// content after more than Above and at most UpTo milliseconds, and how many
// of them bought. The slowest bucket has no UpTo.
type SpeedBucket struct {
	Above     uint32 `json:"above"`
	UpTo      uint32 `json:"upTo,omitempty"`
	Visits    uint64 `json:"visits"`
	Purchased uint64 `json:"purchased"`
}

func (b SpeedBucket) Conversion() float64 {
	if b.Visits == 0 {
		return 0
	}

	return float64(b.Purchased) / float64(b.Visits)
}

// SpeedConversion names the days it read: the last SpeedConversionDays of
// a longer period.
type SpeedConversion struct {
	Period  Period        `json:"period"`
	Filter  VitalsFilter  `json:"filter"`
	Buckets []SpeedBucket `json:"buckets"`
}

// SpeedConversion asks what slow pages cost: it groups the visits that
// began in period by how fast their landing page loaded and counts the
// ones that bought. Visits whose browser measured no LCP are left out.
//
// It is the one vitals report that reads raw events, so it is bounded to
// SpeedConversionDays and runs under its own time and memory limits.
func (c *ClickHouse) SpeedConversion(ctx context.Context, siteID uint32, period Period, filter VitalsFilter) (SpeedConversion, error) {
	period, filter = period.last(SpeedConversionDays), filter.Normalized()
	report := SpeedConversion{Period: period, Filter: filter, Buckets: make([]SpeedBucket, len(speedLimits)+1)}
	for i := range report.Buckets {
		if i > 0 {
			report.Buckets[i].Above = speedLimits[i-1]
		}
		if i < len(speedLimits) {
			report.Buckets[i].UpTo = speedLimits[i]
		}
	}

	ctx = limited(ctx, 10*time.Second, 256<<20)
	narrowed, filterArgs := filter.where()
	// A visit that began in the period may buy after it ends; a day more of
	// events finds those purchases without reading another period's visits.
	args := append([]any{siteID, period.start(), period.end().AddDate(0, 0, 1), period.start(), period.end()}, filterArgs...)

	var rows []struct {
		Bucket    uint8  `ch:"bucket"`
		Visits    uint64 `ch:"visits"`
		Purchased uint64 `ch:"purchased"`
	}
	err := c.conn.Select(ctx, &rows, `
		SELECT
			multiIf(landing_lcp <= ?, 0, landing_lcp <= ?, 1, landing_lcp <= ?, 2, 3) AS bucket,
			count() AS visits,
			sum(purchased) AS purchased
		FROM (
			SELECT
				argMinIf(lcp_ms, timestamp, bitTest(vitals_mask, 1)) AS landing_lcp,
				max(bitTest(visit_firsts, 6)) AS purchased
			FROM events
			WHERE site_id = ? AND event_name IN ('engagement', 'purchase')
				AND timestamp >= ? AND timestamp < ? AND visit_start >= ? AND visit_start < ?
				AND ((event_name = 'engagement' AND bitTest(vitals_mask, 1)) OR (event_name = 'purchase' AND bitTest(visit_firsts, 6)))`+narrowed+`
			GROUP BY session_id, visit_start
			HAVING max(bitTest(vitals_mask, 1)) = 1
		)
		GROUP BY bucket`, append([]any{speedLimits[0], speedLimits[1], speedLimits[2]}, args...)...)
	if err != nil {
		return SpeedConversion{}, err
	}

	for _, row := range rows {
		report.Buckets[row.Bucket].Visits = row.Visits
		report.Buckets[row.Bucket].Purchased = row.Purchased
	}

	return report, nil
}
