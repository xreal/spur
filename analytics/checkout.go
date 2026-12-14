package analytics

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"app/pkg/events"
)

// Express narrows checkout reports to the carts that paid through a
// wallet's express sheet instead of the checkout form, or to the others.
type Express string

const (
	AnyCheckout      Express = ""
	ExpressCheckout  Express = "express"
	StandardCheckout Express = "standard"
)

// CheckoutFilter narrows checkout reports to the carts that last chose a
// payment method, a shipping method or a coupon code, or that went through
// one kind of checkout. The zero value keeps every cart.
type CheckoutFilter struct {
	Payment  string  `json:"payment"`
	Shipping string  `json:"shipping"`
	Coupon   string  `json:"coupon"`
	Express  Express `json:"express"`
}

// Normalized keeps each choice as the ingest could have stored it and
// drops a kind of checkout that does not exist.
func (f CheckoutFilter) Normalized() CheckoutFilter {
	for _, choice := range []*string{&f.Payment, &f.Shipping, &f.Coupon} {
		*choice = events.Clip(strings.TrimSpace(*choice), events.MaxShort)
	}
	if f.Express != ExpressCheckout && f.Express != StandardCheckout {
		f.Express = AnyCheckout
	}

	return f
}

// where narrows rows that carry a cart's choices and steps under the names
// the per-cart reads give them.
func (f CheckoutFilter) where() (string, []any) {
	sql, args := "", []any{}
	for _, choice := range []struct{ column, value string }{{"payment", f.Payment}, {"shipping", f.Shipping}, {"coupon", f.Coupon}} {
		if choice.value != "" {
			sql, args = sql+" AND "+choice.column+" = ?", append(args, choice.value)
		}
	}
	switch f.Express {
	case ExpressCheckout:
		sql += " AND bitTest(steps, 8)"
	case StandardCheckout:
		sql += " AND NOT bitTest(steps, 8)"
	}

	return sql, args
}

// Carts are some of a period's checkouts and how many of them bought, such
// as the carts whose payment failed and those that paid in the end.
type Carts struct {
	Count     uint64 `json:"count"`
	Purchased uint64 `json:"purchased"`
}

// Checkouts count the carts whose checkout began in a period: the steps
// they reached, whenever they did, and what got in their way. Every cart
// counts once however often it tried, so Failed counts the carts whose
// payment failed, not the failed attempts. Canceled are the payments the
// buyer broke off, Refused the carts the checkout turned down, for example
// for an item sold out meanwhile.
type Checkouts struct {
	Began     uint64 `json:"began"`
	Address   uint64 `json:"address"`
	Shipping  uint64 `json:"shipping"`
	Payment   uint64 `json:"payment"`
	Requested uint64 `json:"requested"`
	Purchased uint64 `json:"purchased"`
	Failed    Carts  `json:"failed"`
	Canceled  Carts  `json:"canceled"`
	Refused   Carts  `json:"refused"`
	Express   Carts  `json:"express"`
	Resumed   Carts  `json:"resumed"`
}

func (c Checkouts) plus(other Checkouts) Checkouts {
	return Checkouts{
		Began:     c.Began + other.Began,
		Address:   c.Address + other.Address,
		Shipping:  c.Shipping + other.Shipping,
		Payment:   c.Payment + other.Payment,
		Requested: c.Requested + other.Requested,
		Purchased: c.Purchased + other.Purchased,
		Failed:    c.Failed.plus(other.Failed),
		Canceled:  c.Canceled.plus(other.Canceled),
		Refused:   c.Refused.plus(other.Refused),
		Express:   c.Express.plus(other.Express),
		Resumed:   c.Resumed.plus(other.Resumed),
	}
}

// chosen counts the checkouts as carts that chose one payment method.
func (c Checkouts) chosen() Chosen {
	return Chosen{Carts: c.Began, Purchased: c.Purchased, Failed: c.Failed.Count}
}

func (c Carts) plus(other Carts) Carts {
	return Carts{Count: c.Count + other.Count, Purchased: c.Purchased + other.Purchased}
}

// Rise names the checkout failures that clearly grew against the previous
// period: payments that failed, as a share of the carts that reached
// payment, carts the checkout refused, as a share of all, and the payment
// method whose own failures grew the most, if one did.
type Rise struct {
	Failed  bool        `json:"failed"`
	Refused bool        `json:"refused"`
	Method  *MethodRise `json:"method"`
}

// MethodRise is the payment method whose failures rose, with the carts that
// chose it in both periods.
type MethodRise struct {
	Key      string `json:"key"`
	Current  Chosen `json:"current"`
	Previous Chosen `json:"previous"`
}

// Checkout is a period's checkouts and those of the period before, named by
// the filter it applied.
type Checkout struct {
	Period   Period         `json:"period"`
	Filter   CheckoutFilter `json:"filter"`
	Current  Checkouts      `json:"current"`
	Previous Checkouts      `json:"previous"`
	Rise     Rise           `json:"rise"`
}

// Checkout counts the carts whose checkout began in period and in the
// period before it, by the steps they reached and what went wrong.
func (c *ClickHouse) Checkout(ctx context.Context, siteID uint32, period Period, filter CheckoutFilter) (Checkout, error) {
	filter = filter.Normalized()
	report := Checkout{Period: period, Filter: filter}
	previous := period.Previous()

	cohort, cohortArgs := carts(siteID, period, previous)
	narrow, narrowArgs := filter.where()
	var rows []struct {
		Current        bool   `ch:"current"`
		Method         string `ch:"method"`
		Began          uint64 `ch:"began"`
		Address        uint64 `ch:"reached_address"`
		Shipping       uint64 `ch:"reached_shipping"`
		Payment        uint64 `ch:"reached_payment"`
		Requested      uint64 `ch:"requested"`
		Purchased      uint64 `ch:"purchased"`
		Failed         uint64 `ch:"failed"`
		FailedBought   uint64 `ch:"failed_bought"`
		Canceled       uint64 `ch:"canceled"`
		CanceledBought uint64 `ch:"canceled_bought"`
		Refused        uint64 `ch:"refused"`
		RefusedBought  uint64 `ch:"refused_bought"`
		Express        uint64 `ch:"express"`
		ExpressBought  uint64 `ch:"express_bought"`
		Resumed        uint64 `ch:"resumed"`
		ResumedBought  uint64 `ch:"resumed_bought"`
	}
	err := c.conn.Select(bounded(ctx), &rows, `
		SELECT current, payment AS method, count() AS began,
			countIf(bitTest(steps, 0)) AS reached_address, countIf(bitTest(steps, 1)) AS reached_shipping,
			countIf(bitTest(steps, 2)) AS reached_payment, countIf(bitTest(steps, 3)) AS requested,
			countIf(bitTest(steps, 4)) AS purchased,
			countIf(bitTest(steps, 5)) AS failed, countIf(bitTest(steps, 5) AND bitTest(steps, 4)) AS failed_bought,
			countIf(bitTest(steps, 6)) AS canceled, countIf(bitTest(steps, 6) AND bitTest(steps, 4)) AS canceled_bought,
			countIf(bitTest(steps, 7)) AS refused, countIf(bitTest(steps, 7) AND bitTest(steps, 4)) AS refused_bought,
			countIf(bitTest(steps, 8)) AS express, countIf(bitTest(steps, 8) AND bitTest(steps, 4)) AS express_bought,
			countIf(bitTest(steps, 9)) AS resumed, countIf(bitTest(steps, 9) AND bitTest(steps, 4)) AS resumed_bought
		FROM (`+cohort+`)
		WHERE 1`+narrow+`
		GROUP BY current, method`, slices.Concat(cohortArgs, narrowArgs)...)
	if err != nil {
		return report, err
	}

	byMethod := map[string]*[2]Checkouts{}
	for _, row := range rows {
		counts := Checkouts{
			Began: row.Began, Address: row.Address, Shipping: row.Shipping, Payment: row.Payment,
			Requested: row.Requested, Purchased: row.Purchased,
			Failed:   Carts{row.Failed, row.FailedBought},
			Canceled: Carts{row.Canceled, row.CanceledBought},
			Refused:  Carts{row.Refused, row.RefusedBought},
			Express:  Carts{row.Express, row.ExpressBought},
			Resumed:  Carts{row.Resumed, row.ResumedBought},
		}
		if byMethod[row.Method] == nil {
			byMethod[row.Method] = &[2]Checkouts{}
		}
		if row.Current {
			report.Current = report.Current.plus(counts)
			byMethod[row.Method][0] = counts
		} else {
			report.Previous = report.Previous.plus(counts)
			byMethod[row.Method][1] = counts
		}
	}

	now, before := report.Current, report.Previous
	report.Rise.Failed = rose(share{now.Failed.Count, now.Payment}, share{before.Failed.Count, before.Payment})
	report.Rise.Refused = rose(share{now.Refused.Count, now.Began}, share{before.Refused.Count, before.Began})
	worst := 0.0
	for method, periods := range byMethod {
		current, previous := periods[0].chosen(), periods[1].chosen()
		now, before := share{current.Failed, current.Carts}, share{previous.Failed, previous.Carts}
		if excess := now.excess(before); method != "" && rose(now, before) && excess > worst {
			report.Rise.Method, worst = &MethodRise{Key: method, Current: current, Previous: previous}, excess
		}
	}

	return report, nil
}

// carts are the carts whose checkout began in period or in previous, one
// row each with everything it did and chose since, and whether it began in
// period. A cart's rows are merged across all its months: its checkout
// begins with its first checkout event ever, and its last choice wins.
//
// The inner read finds the candidates in the months the periods touch, so
// the partitions prune; the outer one merges only their rows by the key.
func carts(siteID uint32, period, previous Period) (string, []any) {
	from, until := previous.start(), period.end()
	firstMonth := time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, time.UTC)
	afterLastMonth := time.Date(until.Year(), until.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
	spans := []any{previous.start(), previous.end(), period.start(), period.end()}

	return `
		SELECT cart_key, min(began) AS opened, toBool(opened >= ?) AS current, groupBitOr(steps) AS steps,
			argMaxMerge(payment) AS payment, argMaxMerge(shipping) AS shipping, argMaxMerge(coupon) AS coupon
		FROM cart_checkout
		WHERE site_id = ? AND cart_key IN (
			SELECT cart_key FROM cart_checkout
			WHERE site_id = ? AND day >= ? AND day < ? AND (began >= ? AND began < ? OR began >= ? AND began < ?)
		)
		GROUP BY cart_key
		HAVING opened >= ? AND opened < ? OR opened >= ? AND opened < ?`,
		slices.Concat([]any{period.start(), siteID, siteID, firstMonth, afterLastMonth}, spans, spans)
}

// bounded runs a read that groups a period's carts, unlike the hourly
// rollups, under limits of its own, so a large shop's quarter can never
// starve the small server it shares.
func bounded(ctx context.Context) context.Context {
	return limited(ctx, 10*time.Second, 256<<20)
}

// share is part of a whole, such as the carts whose payment failed of
// those that reached payment.
type share struct{ part, whole uint64 }

func (s share) ratio() float64 {
	if s.whole == 0 {
		return 0
	}

	return float64(s.part) / float64(s.whole)
}

// excess is how many more there are than the share before would expect.
func (s share) excess(before share) float64 {
	return float64(s.part) - float64(s.whole)*before.ratio()
}

// minFailures keeps a handful of failures from passing for a trend.
const minFailures = 10

// rose reports whether a share clearly grew: at least minFailures now, half
// as large again as before, and further apart than chance would put two
// shares of so many carts, by two standard errors. Without a previous
// period to compare with nothing rose.
func rose(now, before share) bool {
	if now.part < minFailures || now.whole == 0 || before.whole == 0 || now.ratio() < 1.5*before.ratio() {
		return false
	}
	pooled := float64(now.part+before.part) / float64(now.whole+before.whole)
	spread := math.Sqrt(pooled * (1 - pooled) * (1/float64(now.whole) + 1/float64(before.whole)))

	return spread > 0 && (now.ratio()-before.ratio())/spread >= 2
}

// Reason is why checkouts stumbled, by how often: a payment's outcome, the
// code of a refusal or a field a checkout form rejected.
type Reason struct {
	Key    string `ch:"key" json:"key"`
	Events uint64 `ch:"events" json:"events"`
}

// Friction is what went wrong in a period's checkouts, most frequent first.
// It counts events, never carts: Failures every failed payment attempt by
// outcome, Refusals every refusal by code and Rejections every field a
// checkout form rejected, which no cart is named for. It reads the whole
// shop; a cart's choices are not known here.
type Friction struct {
	Period     Period   `json:"period"`
	Failures   []Reason `json:"failures"`
	Refusals   []Reason `json:"refusals"`
	Rejections []Reason `json:"rejections"`
}

// Friction reads a period's checkout failures, refusals and form
// rejections by reason, at most limit of each.
func (c *ClickHouse) Friction(ctx context.Context, siteID uint32, period Period, limit int) (Friction, error) {
	friction := Friction{Period: period, Failures: []Reason{}, Refusals: []Reason{}, Rejections: []Reason{}}
	var rows []struct {
		Kind string `ch:"kind"`
		Reason
	}
	err := c.conn.Select(ctx, &rows, `
		SELECT kind, reason AS key, sum(events) AS events
		FROM checkout_hourly
		WHERE site_id = ? AND hour >= ? AND hour < ?
		GROUP BY kind, key
		ORDER BY kind, events DESC, key
		LIMIT ? BY kind`, siteID, period.start(), period.end(), limit)
	if err != nil {
		return friction, err
	}

	kinds := map[events.Name]*[]Reason{
		events.PaymentFailed:   &friction.Failures,
		events.CheckoutRefused: &friction.Refusals,
		events.UIRejected:      &friction.Rejections,
	}
	for _, row := range rows {
		reasons := kinds[events.Name(row.Kind)]
		*reasons = append(*reasons, row.Reason)
	}

	return friction, nil
}
