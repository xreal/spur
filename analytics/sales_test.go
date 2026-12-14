package analytics_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"go.laravel.com/date"

	"app/analytics"
	"app/pkg/events"
)

// step is one checkout event of a cart.
type step struct {
	site     uint32
	at       time.Time
	name     string
	cart     string
	step     string
	payment  string
	shipping string
	coupon   string
	express  bool
	agent    bool
	visit    bool
	props    map[string]string
}

// checkout inserts the steps as one block under the token, the way a
// retried ingest batch arrives again.
func checkout(t *testing.T, conn driver.Conn, token string, steps ...step) {
	t.Helper()
	ctx := clickhouse.Context(t.Context(), clickhouse.WithSettings(clickhouse.Settings{"insert_deduplication_token": token}))
	batch, err := conn.PrepareBatch(ctx, `INSERT INTO events (
		site_id, timestamp, event_name, session_id, visit_start, visit_firsts, cart_key, checkout_step,
		payment_method, shipping_method, coupon_code, express_checkout, surface, props)`)
	must(t, err)
	for i, s := range steps {
		start, firsts := time.Unix(0, 0), events.Firsts(0)
		if s.visit {
			start, firsts = s.at, events.FirstEvent
		}
		if s.name == "purchase" && s.visit {
			firsts |= events.FirstPurchase
		}
		must(t, batch.Append(s.site, s.at, s.name, uint64(i+1), start, uint16(firsts), s.cart, s.step,
			s.payment, s.shipping, s.coupon, flag(s.express), int8(flag(s.agent)), props(s.props)))
	}
	must(t, batch.Send())
}

func flag(on bool) uint8 {
	if on {
		return 1
	}

	return 0
}

// on is a time of day on day, in UTC.
func on(day date.Date, hour, minute int) time.Time {
	return day.In(time.UTC).Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
}

func readCheckout(t *testing.T, clickhouse *analytics.ClickHouse, period analytics.Period, filter analytics.CheckoutFilter) analytics.Checkout {
	t.Helper()
	report, err := clickhouse.Checkout(t.Context(), 7, period, filter)
	must(t, err)

	return report
}

func TestCheckoutCountsEachCartOnceByHowFarItGot(t *testing.T) {
	clickhouse, conn := open(t)
	sunday := monday.AddDays(-1)
	checkout(t, conn, "journeys",
		// A pays by card after PayPal failed twice.
		step{site: 7, at: on(monday, 9, 0), name: "begin_checkout", cart: "A", coupon: "WINTER"},
		step{site: 7, at: on(monday, 9, 1), name: "checkout_step_complete", cart: "A", props: map[string]string{"regions": "contact,address"}},
		step{site: 7, at: on(monday, 9, 2), name: "shipping_select", cart: "A", shipping: "dhl"},
		step{site: 7, at: on(monday, 9, 3), name: "payment_select", cart: "A", payment: "paypal"},
		step{site: 7, at: on(monday, 9, 4), name: "payment_failed", cart: "A", props: map[string]string{"outcome": "failed"}},
		step{site: 7, at: on(monday, 9, 5), name: "payment_failed", cart: "A", props: map[string]string{"outcome": "failed"}},
		step{site: 7, at: on(monday, 9, 6), name: "payment_select", cart: "A", payment: "card"},
		step{site: 7, at: on(monday, 9, 7), name: "order_requested", cart: "A"},
		step{site: 7, at: on(monday, 9, 8), name: "purchase", cart: "A"},
		// B buys in a wallet's express sheet.
		step{site: 7, at: on(monday, 10, 0), name: "begin_checkout", cart: "B", express: true},
		step{site: 7, at: on(monday, 10, 1), name: "payment_select", cart: "B", payment: "apple_pay"},
		step{site: 7, at: on(monday, 10, 2), name: "purchase", cart: "B"},
		// C is refused on Tuesday after entering its address; D breaks off the payment.
		step{site: 7, at: on(tuesday, 8, 0), name: "begin_checkout", cart: "C"},
		step{site: 7, at: on(tuesday, 8, 1), name: "checkout_step", cart: "C", step: "address"},
		step{site: 7, at: on(tuesday, 8, 2), name: "checkout_refused", cart: "C", props: map[string]string{"code": "out_of_stock"}},
		step{site: 7, at: on(tuesday, 9, 0), name: "payment_failed", cart: "D", props: map[string]string{"outcome": "canceled"}},
		// E began on Sunday and bought on Monday: it is the previous period's.
		step{site: 7, at: on(sunday, 22, 0), name: "begin_checkout", cart: "E"},
		step{site: 7, at: on(monday, 8, 0), name: "purchase", cart: "E"},
		// Neither a cartless event nor another shop's cart counts.
		step{site: 7, at: on(monday, 11, 0), name: "begin_checkout"},
		step{site: 8, at: on(monday, 11, 0), name: "begin_checkout", cart: "A"},
	)

	report := readCheckout(t, clickhouse, week, analytics.CheckoutFilter{})

	equal(t, "current", report.Current, analytics.Checkouts{
		Began: 4, Address: 2, Shipping: 1, Payment: 3, Requested: 1, Purchased: 2,
		Failed:   analytics.Carts{Count: 1, Purchased: 1},
		Canceled: analytics.Carts{Count: 1},
		Refused:  analytics.Carts{Count: 1},
		Express:  analytics.Carts{Count: 1, Purchased: 1},
	})
	equal(t, "previous", report.Previous, analytics.Checkouts{Began: 1, Purchased: 1})

	// The last choice wins: A paid by card, not by PayPal.
	equal(t, "card", readCheckout(t, clickhouse, week, analytics.CheckoutFilter{Payment: "card"}).Current.Began, uint64(1))
	equal(t, "paypal", readCheckout(t, clickhouse, week, analytics.CheckoutFilter{Payment: "paypal"}).Current.Began, uint64(0))
	equal(t, "coupon", readCheckout(t, clickhouse, week, analytics.CheckoutFilter{Coupon: "WINTER", Shipping: "dhl"}).Current.Purchased, uint64(1))
	equal(t, "express", readCheckout(t, clickhouse, week, analytics.CheckoutFilter{Express: analytics.ExpressCheckout}).Current.Began, uint64(1))
	equal(t, "standard", readCheckout(t, clickhouse, week, analytics.CheckoutFilter{Express: analytics.StandardCheckout}).Current.Began, uint64(3))
	equal(t, "unknown kind of checkout", readCheckout(t, clickhouse, week, analytics.CheckoutFilter{Express: "teleport"}).Filter, analytics.CheckoutFilter{})
}

func TestACheckoutBeginsOnTheSitesDay(t *testing.T) {
	clickhouse, conn := open(t)
	berlin := zone(t, "Europe/Berlin")
	// 23:30 UTC on Monday is half past midnight on Tuesday in Berlin.
	checkout(t, conn, "late", step{site: 7, at: on(monday, 23, 30), name: "begin_checkout", cart: "A"})

	tuesdayInBerlin := analytics.Period{From: tuesday, To: tuesday}.AsOf(tuesday.In(berlin).AddDate(0, 0, 7))
	mondayInUTC := analytics.Period{From: monday, To: monday}

	equal(t, "tuesday in Berlin", readCheckout(t, clickhouse, tuesdayInBerlin, analytics.CheckoutFilter{}).Current.Began, uint64(1))
	equal(t, "monday in UTC", readCheckout(t, clickhouse, mondayInUTC, analytics.CheckoutFilter{}).Current.Began, uint64(1))
}

func TestACartThatBeganBeforeThePeriodIsNotItsCheckout(t *testing.T) {
	clickhouse, conn := open(t)
	// Months apart, so the cart's rows lie in two partitions.
	checkout(t, conn, "returns",
		step{site: 7, at: on(monday.AddDays(-40), 9, 0), name: "begin_checkout", cart: "A", payment: "invoice"},
		step{site: 7, at: on(monday, 9, 0), name: "begin_checkout", cart: "A"},
		step{site: 7, at: on(monday, 9, 1), name: "purchase", cart: "A"},
	)

	equal(t, "current", readCheckout(t, clickhouse, week, analytics.CheckoutFilter{}).Current, analytics.Checkouts{})
}

func TestFailuresThatClearlyRoseNameTheirPaymentMethod(t *testing.T) {
	clickhouse, conn := open(t)
	sunday := monday.AddDays(-1)
	var steps []step
	carts := func(day date.Date, method string, count, failed int) {
		for i := range count {
			cart := fmt.Sprint(day, method, i)
			at := on(day, 9, i)
			steps = append(steps, step{site: 7, at: at, name: "payment_select", cart: cart, payment: method})
			if i < failed {
				steps = append(steps, step{site: 7, at: at.Add(time.Second), name: "payment_failed", cart: cart})
			}
		}
	}
	carts(monday, "paypal", 40, 12)
	carts(monday, "card", 40, 1)
	carts(sunday, "paypal", 40, 1)
	carts(sunday, "card", 40, 1)
	checkout(t, conn, "payments", steps...)

	report := readCheckout(t, clickhouse, week, analytics.CheckoutFilter{})
	equal(t, "rise", report.Rise, analytics.Rise{Failed: true, Method: &analytics.MethodRise{
		Key: "paypal", Current: analytics.Chosen{Carts: 40, Failed: 12}, Previous: analytics.Chosen{Carts: 40, Failed: 1},
	}})

	payments, err := clickhouse.Choices(t.Context(), 7, "EUR", week, analytics.ByPayment, analytics.CheckoutFilter{}, 10)
	must(t, err)
	rows := map[string]analytics.ChoiceRow{}
	for _, row := range payments.Rows {
		rows[row.Key] = row
	}
	equal(t, "rising", []bool{rows["paypal"].Rising, rows["card"].Rising}, []bool{true, false})
	equal(t, "paypal", rows["paypal"].Current, analytics.Chosen{Carts: 40, Failed: 12})
	equal(t, "paypal before", rows["paypal"].Previous, analytics.Chosen{Carts: 40, Failed: 1})
}

func TestAHandfulOfFailuresIsNoRise(t *testing.T) {
	clickhouse, conn := open(t)
	var steps []step
	for i := range 9 {
		cart := fmt.Sprint("A", i)
		steps = append(steps,
			step{site: 7, at: on(monday, 9, i), name: "payment_select", cart: cart, payment: "paypal"},
			step{site: 7, at: on(monday, 10, i), name: "payment_failed", cart: cart})
	}
	steps = append(steps, step{site: 7, at: on(monday.AddDays(-1), 9, 0), name: "payment_select", cart: "before", payment: "paypal"})
	checkout(t, conn, "few", steps...)

	equal(t, "rise", readCheckout(t, clickhouse, week, analytics.CheckoutFilter{}).Rise, analytics.Rise{})
}

func TestChoicesSplitCartsAndTheMoneyTheirOrdersMoved(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	checkout(t, conn, "carts",
		step{site: 7, at: on(monday, 9, 0), name: "payment_select", cart: "K1", payment: "paypal", shipping: "dhl", coupon: "WINTER"},
		step{site: 7, at: on(monday, 9, 1), name: "purchase", cart: "K1"},
		step{site: 7, at: on(monday, 10, 0), name: "payment_select", cart: "K2", payment: "paypal", coupon: "WINTER"},
		step{site: 7, at: on(monday, 10, 1), name: "purchase", cart: "K2"},
		step{site: 7, at: on(tuesday, 9, 0), name: "payment_select", cart: "K3", payment: "card", coupon: "ANNA-1234"},
		step{site: 7, at: on(tuesday, 9, 1), name: "purchase", cart: "K3"},
		step{site: 7, at: on(tuesday, 10, 0), name: "payment_select", cart: "K4", payment: "card"},
		step{site: 8, at: on(monday, 9, 0), name: "payment_select", cart: "K9", payment: "paypal"},
	)
	itemized := func(entry events.OrderLedgerEntry, sales events.Sales) events.OrderLedgerEntry {
		if !entry.Itemize(sales) {
			t.Fatalf("%s: sales %+v don't add up", entry.EventID, sales)
		}
		return entry
	}
	must(t, clickhouse.RecordLedger(ctx, "orders", []events.OrderLedgerEntry{
		itemized(order(7, "K1", monday, 4950), events.Sales{Gross: 5000, Discounts: 500, Shipping: 450}),
		itemized(order(7, "K2", monday, 2000), events.Sales{Gross: 2200, Discounts: 200}),
		itemized(order(7, "K3", tuesday, 3000), events.Sales{Gross: 3000}),
		itemized(order(7, "phone", tuesday, 900), events.Sales{Gross: 900}),
		itemized(order(8, "K9", monday, 7777), events.Sales{Gross: 7777}),
	}))
	// A retried delivery carries its token again and counts once.
	must(t, clickhouse.RecordLedger(ctx, "refunds", []events.OrderLedgerEntry{itemized(refund("K1", tuesday, 1000), events.Sales{Gross: 1000})}))
	must(t, clickhouse.RecordLedger(ctx, "refunds", []events.OrderLedgerEntry{itemized(refund("K1", tuesday, 1000), events.Sales{Gross: 1000})}))

	read := func(by analytics.Choice, filter analytics.CheckoutFilter) analytics.Choices {
		t.Helper()
		choices, err := clickhouse.Choices(ctx, 7, "EUR", week, by, filter, 10)
		must(t, err)
		return choices
	}

	payments := read(analytics.ByPayment, analytics.CheckoutFilter{})
	equal(t, "net sales", payments.NetSales, true)
	equal(t, "payments", payments.Rows, []analytics.ChoiceRow{
		{Key: "paypal", Current: analytics.Chosen{Carts: 2, Purchased: 2}, Orders: 2, Revenue: 5500, Discounts: 700},
		{Key: "card", Current: analytics.Chosen{Carts: 2, Purchased: 1}, Orders: 1, Revenue: 3000},
	})
	equal(t, "the phone order chose nothing Spur saw", payments.Unchosen, analytics.Untracked{Orders: 1, Revenue: 900})

	equal(t, "shipping", read(analytics.ByShipping, analytics.CheckoutFilter{}).Rows, []analytics.ChoiceRow{
		{Key: "dhl", Current: analytics.Chosen{Carts: 1, Purchased: 1}, Orders: 1, Revenue: 3500, Discounts: 500},
	})
	// A code one cart used alone stays unlisted.
	coupons := read(analytics.ByCoupon, analytics.CheckoutFilter{})
	equal(t, "coupons", coupons.Rows, []analytics.ChoiceRow{
		{Key: "WINTER", Current: analytics.Chosen{Carts: 2, Purchased: 2}, Orders: 2, Revenue: 5500, Discounts: 700, Buyers: &analytics.OrderBuyers{}},
	})

	card := read(analytics.ByCoupon, analytics.CheckoutFilter{Payment: "card"})
	equal(t, "card coupons", card.Rows, []analytics.ChoiceRow{})
	equal(t, "a filter counts tracked carts only", card.Unchosen, analytics.Untracked{})
}

func TestCodesTellNewBuyersFromReturningOnes(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	earlier := monday.AddDays(-30)
	track(t, conn, held(7, 101, "OLD", earlier), held(7, 101, "C1", monday), held(7, 102, "C2", monday))
	checkout(t, conn, "codes",
		step{site: 7, at: on(monday, 9, 0), name: "begin_checkout", cart: "C1", coupon: "WELCOME"},
		step{site: 7, at: on(monday, 9, 1), name: "begin_checkout", cart: "C2", coupon: "WELCOME"},
		// Nobody recognizes the buyer of a cart without consent.
		step{site: 7, at: on(tuesday, 9, 0), name: "begin_checkout", cart: "C3", coupon: "WELCOME"},
	)
	must(t, clickhouse.RecordLedger(ctx, "orders", []events.OrderLedgerEntry{
		order(7, "OLD", earlier, 1000), order(7, "C1", monday, 2000), order(7, "C2", monday, 2000), order(7, "C3", tuesday, 2000),
	}))

	codes, err := clickhouse.Choices(ctx, 7, "EUR", week, analytics.ByCoupon, analytics.CheckoutFilter{}, 10)
	must(t, err)

	equal(t, "orders", codes.Rows[0].Orders, int64(3))
	equal(t, "buyers", codes.Rows[0].Buyers, &analytics.OrderBuyers{New: 1, Returning: 1})
}

func TestFrictionCountsEveryReasonOnceAcrossRetriedBatches(t *testing.T) {
	clickhouse, conn := open(t)
	batch := []step{
		step{site: 7, at: on(monday, 9, 0), name: "payment_failed", cart: "A", props: map[string]string{"outcome": "failed"}},
		step{site: 7, at: on(monday, 9, 1), name: "payment_failed", cart: "A", props: map[string]string{"outcome": "failed"}},
		step{site: 7, at: on(monday, 9, 2), name: "payment_failed", cart: "B", props: map[string]string{"outcome": "canceled"}},
		step{site: 7, at: on(monday, 9, 3), name: "checkout_refused", cart: "C", props: map[string]string{"code": "out_of_stock"}},
		step{site: 7, at: on(monday, 9, 4), name: "ui_rejected", props: map[string]string{"scope": "checkout/address", "fields": "postal_code,phone"}},
		step{site: 7, at: on(monday, 9, 5), name: "ui_rejected", props: map[string]string{"scope": "checkout/address", "fields": "postal_code"}},
		// A newsletter form is no checkout.
		step{site: 7, at: on(monday, 9, 6), name: "ui_rejected", props: map[string]string{"scope": "footer/newsletter", "fields": "email"}},
		step{site: 8, at: on(monday, 9, 7), name: "checkout_refused", cart: "Z", props: map[string]string{"code": "other_shop"}},
	}
	checkout(t, conn, "friction", batch...)
	checkout(t, conn, "friction", batch...)

	friction, err := clickhouse.Friction(t.Context(), 7, week, 5)
	must(t, err)

	equal(t, "failures", friction.Failures, []analytics.Reason{{Key: "failed", Events: 2}, {Key: "canceled", Events: 1}})
	equal(t, "refusals", friction.Refusals, []analytics.Reason{{Key: "out_of_stock", Events: 1}})
	equal(t, "rejections", friction.Rejections, []analytics.Reason{{Key: "postal_code", Events: 2}, {Key: "phone", Events: 1}})
}

func TestOrderHoursFollowTheSitesClock(t *testing.T) {
	clickhouse, _ := open(t)
	ctx := t.Context()
	kolkata := zone(t, "Asia/Kolkata")
	at := func(id string, when time.Time) events.OrderLedgerEntry {
		return events.OrderLedgerEntry{SiteID: 7, EventID: id, OrderKey: id, OccurredAt: when, Kind: events.OrderPlaced, Currency: "EUR", GrossCents: 100}
	}
	must(t, clickhouse.RecordLedger(ctx, "orders", []events.OrderLedgerEntry{
		// 09:40 and 10:10 in Kolkata share the UTC hour that starts at 09:30 there.
		at("a", on(monday, 4, 10)),
		at("b", on(monday, 4, 40)),
		at("c", on(tuesday, 15, 0)),
	}))

	hours, err := clickhouse.OrderHours(ctx, 7, "EUR", week.AsOf(tuesday.In(kolkata).AddDate(0, 0, 7)))
	must(t, err)

	equal(t, "monday 9:30", hours.Orders[0][9], int64(2))
	equal(t, "tuesday 20:30", hours.Orders[1][20], int64(1))
	var total int64
	for _, day := range hours.Orders {
		for _, orders := range day {
			total += orders
		}
	}
	equal(t, "all orders", total, int64(3))
}

func TestSurfacesSplitPeopleFromAgents(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	checkout(t, conn, "visits",
		step{site: 7, at: on(monday, 9, 0), name: "page_view", visit: true},
		step{site: 7, at: on(monday, 9, 5), name: "page_view", visit: true},
		step{site: 7, at: on(monday, 9, 10), name: "purchase", cart: "K2", visit: true, agent: true},
	)
	agentOrder := order(7, "K2", monday, 3000)
	agentOrder.Surface = events.Agent
	must(t, clickhouse.RecordLedger(ctx, "orders", []events.OrderLedgerEntry{order(7, "K1", monday, 5000), agentOrder}))

	surfaces, err := clickhouse.Surfaces(ctx, 7, "EUR", week)
	must(t, err)

	equal(t, "measure", surfaces.NetSales, false)
	equal(t, "surfaces", surfaces.Surfaces, []analytics.Surface{
		{Key: "storefront", Visits: 2, Orders: 1, Revenue: 5000},
		{Key: "agent", Visits: 1, Purchased: 1, Orders: 1, Revenue: 3000},
	})
}
