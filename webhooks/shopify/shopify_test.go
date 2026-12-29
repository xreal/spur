package shopify_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"app/pkg/events"
	"app/webhooks/shopify"
)

// A German order: prices include 19% VAT, 10% off goods of 119.00, shipping
// 4.90 with 0.78 tax, and a tip of 5.00 that is no revenue.
const germanOrder = `{"id":5001,"created_at":"2026-12-15T10:00:00+01:00","currency":"EUR","taxes_included":true,"test":false,
	"financial_status":"pending","total_price":"117.00","subtotal_price":"107.10","total_line_items_price":"119.00","total_tax":"17.88",
	"total_tip_received":"5.00","total_outstanding":"117.00","customer":{"id":42,"email":"buyer@example.com"},"line_items":[{"gift_card":false}],
	"shipping_lines":[{"discounted_price":"4.90","is_removed":false,"tax_lines":[{"price":"0.78"}]}]}`

func TestAnOrderSplitsIntoSalesWithoutItsIncludedTax(t *testing.T) {
	got := parse(t, "orders/create", germanOrder)

	want(t, got, money{kind: events.OrderPlaced, gross: 11200, net: 9000, discount: 1000, shipping: 412, tax: 1788})
	if got.OrderKey != "5001" || got.EventID != "shopify:orders/create:5001" {
		t.Errorf("booked order %q as %q", got.OrderKey, got.EventID)
	}
}

func TestAnOrderWithTaxOnTopSplitsToo(t *testing.T) {
	got := parse(t, "orders/create", `{"id":5002,"created_at":"2026-12-15T10:00:00Z","currency":"USD","taxes_included":false,"financial_status":"paid",
		"total_price":"113.50","subtotal_price":"90.00","total_line_items_price":"100.00","total_tax":"8.50","line_items":[],
		"shipping_lines":[{"discounted_price":"15.00","tax_lines":[{"price":"1.00"}]}]}`)

	want(t, got, money{kind: events.OrderPlaced, gross: 11350, net: 9000, discount: 1000, shipping: 1500, tax: 850})
}

func TestAYenOrderHasNoCents(t *testing.T) {
	got := parse(t, "orders/create", `{"id":5003,"created_at":"2026-12-15T10:00:00Z","currency":"JPY","financial_status":"paid",
		"total_price":"1200","subtotal_price":"1200","total_line_items_price":"1200","total_tax":"0"}`)

	want(t, got, money{kind: events.OrderPlaced, gross: 1200, net: 1200})
}

func TestAGiftCardSoldIsNoNetSale(t *testing.T) {
	got := parse(t, "orders/create", strings.Replace(germanOrder, `"gift_card":false`, `"gift_card":true`, 1))

	if got.Itemized || got.GrossCents != 11200 {
		t.Errorf("booked %+v, want its money without a split", got)
	}
}

func TestACancellationTakesOffOnlyWhatWasNeverPaid(t *testing.T) {
	canceled := strings.Replace(germanOrder, `"currency"`, `"cancelled_at":"2026-12-15T12:00:00+01:00","currency"`, 1)

	unpaid := parse(t, "orders/cancelled", canceled)
	want(t, unpaid, money{kind: events.OrderCancel, refund: -11200, net: -9000, shipping: -412, tax: -1788})

	paid := parse(t, "orders/cancelled", strings.Replace(canceled, `"pending"`, `"refunded"`, 1))
	want(t, paid, money{kind: events.OrderCancel})
	if !unpaid.CancelsOrder || !paid.CancelsOrder {
		t.Error("a cancellation must count its order as canceled")
	}
}

func TestARefundBooksTheMoneyThatMoved(t *testing.T) {
	const line = `"refund_line_items":[{"subtotal_set":{"shop_money":{"amount":"53.55","currency_code":"EUR"}},"total_tax_set":{"shop_money":{"amount":"8.55","currency_code":"EUR"}}}]`
	const shipping = `"refund_shipping_lines":[{"subtotal_amount_set":{"shop_money":{"amount":"4.90","currency_code":"EUR"}},"shipping_line":{"discounted_price":"4.90","tax_lines":[{"price":"0.78"}]}}]`
	const repeated = `"order_adjustments":[{"kind":"shipping_refund","amount_set":{"shop_money":{"amount":"-4.12","currency_code":"EUR"}},"tax_amount_set":{"shop_money":{"amount":"-0.78","currency_code":"EUR"}}}]`
	const keepsTen = `"order_adjustments":[{"kind":"refund_discrepancy","amount_set":{"shop_money":{"amount":"10.00","currency_code":"EUR"}},"tax_amount_set":{"shop_money":{"amount":"0.00","currency_code":"EUR"}}}]`
	const amountOnly = `"order_adjustments":[{"kind":"refund_discrepancy","amount_set":{"shop_money":{"amount":"-20.00","currency_code":"EUR"}},"tax_amount_set":{"shop_money":{"amount":"0.00","currency_code":"EUR"}}}]`

	for name, refund := range map[string]struct {
		paid, parts string
		want        money
	}{
		"goods with included tax":           {"53.55", line, money{refund: -5355, net: -4500, tax: -855}},
		"goods with tax on top":             {"62.10", line, money{refund: -6210, net: -5355, tax: -855}},
		"goods and shipping":                {"58.45", line + "," + shipping, money{refund: -5845, net: -4500, shipping: -412, tax: -933}},
		"shipping told twice counts once":   {"58.45", line + "," + shipping + "," + repeated, money{refund: -5845, net: -4500, shipping: -412, tax: -933}},
		"less than the goods were worth":    {"43.55", line + "," + keepsTen, money{refund: -4355, net: -3500, tax: -855}},
		"an amount without any goods":       {"20.00", amountOnly, money{refund: -2000, net: -2000}},
		"an amount nothing explains, whole": {"1.23", line, money{refund: -123, unsplit: true}},
	} {
		t.Run(name, func(t *testing.T) {
			got := parse(t, "refunds/create", `{"id":77,"order_id":5001,"created_at":"2026-12-16T10:00:00Z","transactions":[{"kind":"refund","status":"success","amount":"`+refund.paid+`","currency":"EUR"}],`+refund.parts+`}`)

			refund.want.kind = events.OrderRefund
			want(t, got, refund.want)
			if got.OrderKey != "5001" {
				t.Errorf("refunds order %q", got.OrderKey)
			}
		})
	}
}

func TestARefundInTheBuyersCurrencyBooksTheShops(t *testing.T) {
	got := parse(t, "refunds/create", `{"id":78,"order_id":5001,"created_at":"2026-12-16T10:00:00Z",
		"transactions":[{"kind":"refund","status":"success","amount":"59.50","currency":"USD"}],
		"refund_line_items":[{"subtotal_set":{"shop_money":{"amount":"53.55","currency_code":"EUR"},"presentment_money":{"amount":"59.50","currency_code":"USD"}},
			"total_tax_set":{"shop_money":{"amount":"8.55","currency_code":"EUR"},"presentment_money":{"amount":"9.50","currency_code":"USD"}}}]}`)

	want(t, got, money{kind: events.OrderRefund, refund: -5355, net: -4500, tax: -855})
	if got.Currency != "EUR" {
		t.Errorf("booked in %s", got.Currency)
	}
}

func TestWhatMovesNoMoneyBooksNothing(t *testing.T) {
	for name, webhook := range map[string]struct{ topic, test, body string }{
		"a refund that failed":       {"refunds/create", "", `{"id":79,"order_id":5001,"created_at":"2026-12-16T10:00:00Z","transactions":[{"kind":"refund","status":"failure","amount":"5.00","currency":"EUR"}]}`},
		"an unpaid order called off": {"refunds/create", "", `{"id":80,"order_id":5001,"created_at":"2026-12-16T10:00:00Z","transactions":[]}`},
		"another topic":              {"products/update", "", `{"id":1}`},
		"the sample of the admin":    {"orders/create", "true", germanOrder},
	} {
		event, err := shopify.Parse(header(webhook.topic, webhook.test), []byte(webhook.body))
		if err != nil || event.Entry != nil {
			t.Errorf("%s: booked %+v, %v", name, event.Entry, err)
		}
	}
}

func TestOnlyShopifysSignatureHolds(t *testing.T) {
	body := []byte(germanOrder)
	mac := hmac.New(sha256.New, []byte("shpss_secret"))
	mac.Write(body)
	signed := http.Header{"X-Shopify-Hmac-Sha256": {base64.StdEncoding.EncodeToString(mac.Sum(nil))}}

	if err := shopify.Verify("shpss_secret", signed, body); err != nil {
		t.Errorf("refused Shopify's own signature: %v", err)
	}
	if shopify.Verify("shpss_secret", signed, append(body, ' ')) == nil || shopify.Verify("another", signed, body) == nil || shopify.Verify("shpss_secret", http.Header{}, body) == nil {
		t.Error("accepted a changed body, another secret or no signature")
	}
}

// money is an entry's signed amounts in cents.
type money struct {
	kind                                        events.LedgerKind
	gross, refund, net, discount, shipping, tax int64
	unsplit                                     bool
}

func want(t *testing.T, e events.OrderLedgerEntry, want money) {
	t.Helper()
	got := money{e.Kind, e.GrossCents, e.RefundCents, e.NetCents, e.DiscountCents, e.ShippingCents, e.TaxCents, !e.Itemized}
	if got != want {
		t.Errorf("booked %+v\n  want %+v", got, want)
	}
}

func parse(t *testing.T, topic, body string) events.OrderLedgerEntry {
	t.Helper()
	event, err := shopify.Parse(header(topic, ""), []byte(body))
	if err != nil || event.Entry == nil {
		t.Fatalf("%s booked nothing: %v", topic, err)
	}

	return *event.Entry
}

func header(topic, test string) http.Header {
	h := http.Header{}
	h.Set("X-Shopify-Topic", topic)
	h.Set("X-Shopify-Test", test)

	return h
}
