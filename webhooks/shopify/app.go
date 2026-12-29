package shopify

import (
	"fmt"
	"strings"
)

// The fields Parse reads. An app that subscribes to these alone gets the
// figures of an order and none of its buyer but a number.
var (
	orderFields = []string{
		"id", "created_at", "processed_at", "cancelled_at", "currency", "taxes_included", "test", "financial_status",
		"total_price", "subtotal_price", "total_line_items_price", "total_tax", "total_tip_received", "total_outstanding",
		"customer.id", "line_items.gift_card",
		"shipping_lines.discounted_price", "shipping_lines.is_removed", "shipping_lines.tax_lines.price",
	}
	refundFields = []string{
		"id", "order_id", "created_at", "processed_at",
		"transactions.kind", "transactions.status", "transactions.amount", "transactions.currency", "transactions.test",
		"refund_line_items.subtotal_set", "refund_line_items.total_tax_set",
		"refund_shipping_lines.subtotal_amount_set", "refund_shipping_lines.shipping_line.discounted_price",
		"refund_shipping_lines.shipping_line.tax_lines.price",
		"order_adjustments.kind", "order_adjustments.amount_set", "order_adjustments.tax_amount_set",
	}
)

// AppConfig is the part of a shopify.app.toml that makes Shopify post the
// figures of every order and refund to url.
func AppConfig(url string) string {
	return fmt.Sprintf(`[access_scopes]
scopes = "read_orders"

[webhooks]
api_version = "2026-10"

[[webhooks.subscriptions]]
topics = [%s]
uri = "%s"
include_fields = [
%s]

[[webhooks.subscriptions]]
topics = [%s]
uri = "%s"
include_fields = [
%s]`,
		quoted(orderCreated, orderCanceled), url, lines(orderFields),
		quoted(refundCreated), url, lines(refundFields))
}

func quoted(values ...string) string {
	return `"` + strings.Join(values, `", "`) + `"`
}

func lines(fields []string) string {
	var list strings.Builder
	for _, field := range fields {
		list.WriteString("  " + quoted(field) + ",\n")
	}

	return list.String()
}
