package orders_test

import (
	"strings"
	"testing"

	"app/pkg/events"
	"app/webhooks/orders"
)

const placed = `{"type":"order","order":"10042","time":"2026-12-15T10:00:00Z","currency":"EUR","total":11900,"tax":1900,"shipping":500,"discount":1000}`

func TestAMessageBooksItsSplit(t *testing.T) {
	order := entry(t, placed)
	if order.GrossCents != 11900 || order.NetCents != 9500 || order.DiscountCents != 1000 || order.ShippingCents != 500 || order.TaxCents != 1900 || !order.Itemized {
		t.Errorf("order booked %+v", order)
	}

	refund := entry(t, strings.Replace(placed, `"order",`, `"refund",`, 1))
	if refund.Kind != events.OrderRefund || refund.RefundCents != -11900 || refund.NetCents != -9500 || refund.CancelsOrder {
		t.Errorf("refund booked %+v", refund)
	}
}

func TestACancellationOfAPaidOrderTakesNothingOff(t *testing.T) {
	canceled := entry(t, `{"type":"cancellation","order":"10042","time":"2026-12-15T10:00:00Z","currency":"EUR","total":0}`)

	if !canceled.CancelsOrder || canceled.RefundCents != 0 || !canceled.Itemized {
		t.Errorf("booked %+v", canceled)
	}
}

func TestAMessageIsRefusedWithItsReason(t *testing.T) {
	for reason, message := range map[string]string{
		"email":      strings.Replace(placed, `"total"`, `"email":"buyer@example.com","total"`, 1),
		"customer":   strings.Replace(placed, `"total"`, `"customer":"buyer@example.com","total"`, 1),
		"whole":      strings.Replace(placed, `11900`, `119.00`, 1),
		"both":       strings.Replace(placed, `"shipping":500,`, ``, 1),
		"fit":        strings.Replace(placed, `"tax":1900`, `"tax":19000`, 1),
		"total must": strings.Replace(placed, `"total":11900,`, ``, 1),
		"type":       strings.Replace(placed, `"order",`, `"shipment",`, 1),
	} {
		_, err := orders.Parse([]byte(message))
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("want a refusal naming %q, got %v", reason, err)
		}
	}
}

func entry(t *testing.T, body string) events.OrderLedgerEntry {
	t.Helper()
	message, err := orders.Parse([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	entry := message.Entry(1, "orders:evt_1")
	if err := entry.Validate(); err != nil {
		t.Fatal(err)
	}

	return entry
}
