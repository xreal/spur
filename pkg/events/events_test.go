package events

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestEventNames(t *testing.T) {
	for name, valid := range map[string]bool{
		"page_view":             true,
		"b2b_quote_request":     true,
		"a":                     true,
		strings.Repeat("a", 64): true,
		strings.Repeat("a", 65): false,
		"":                      false,
		"Page_View":             false,
		"1st_visit":             false,
		"_private":              false,
		"add-to-cart":           false,
		"größe":                 false,
	} {
		if got := ValidName(name); got != valid {
			t.Errorf("ValidName(%q) = %v, want %v", name, got, valid)
		}
	}
}

func TestPropsAreBounded(t *testing.T) {
	props, err := BoundProps(Props{"size": strings.Repeat("ü", 200)})
	if err != nil {
		t.Fatal(err)
	}
	if got := len([]rune(props["size"])); got != MaxPropValueRunes {
		t.Errorf("value kept %d runes, want %d", got, MaxPropValueRunes)
	}

	tooMany := Props{}
	for key := range strings.FieldsSeq("a b c d e f g h i") {
		tooMany[key] = "1"
	}
	if _, err := BoundProps(tooMany); !errors.Is(err, ErrTooManyProps) {
		t.Errorf("9 keys: err = %v, want ErrTooManyProps", err)
	}

	if _, err := BoundProps(Props{"Nested.Key": "x"}); !errors.Is(err, ErrInvalidPropKey) {
		t.Errorf("bad key: err = %v, want ErrInvalidPropKey", err)
	}
}

func TestSearchQueriesAreMasked(t *testing.T) {
	for query, want := range map[string]string{
		"  Red   SHOES ":                 "red shoes",
		"order for jane.doe@example.com": "order for [email]",
		"call +49 30 1234567 please":     "call [phone] please",
		"0170-1234567":                   "[phone]",
		"(030) 123 45 67":                "[phone]",
		"4006381333931":                  "4006381333931",
		"sku 123456789":                  "sku 123456789",
		"size 42 - 44":                   "size 42 - 44",
	} {
		if got := MaskSearchQuery(query); got != want {
			t.Errorf("MaskSearchQuery(%q) = %q, want %q", query, got, want)
		}
	}

	if got := len([]rune(MaskSearchQuery(strings.Repeat("ß", 500)))); got != MaxSearchQueryRunes {
		t.Errorf("long query kept %d runes, want %d", got, MaxSearchQueryRunes)
	}
}

func TestOrbCartKeysJoinOnTheSharedKey(t *testing.T) {
	for key, want := range map[string]string{
		"cart_01JAZ":  "01JAZ",
		"ord_01JAZ":   "01JAZ",
		" ord_01JAZ ": "01JAZ",
		"01JAZ":       "01JAZ",
		"cart_":       "cart_",
		"order_1":     "order_1",
	} {
		if got := NormalizeKey(key); got != want {
			t.Errorf("NormalizeKey(%q) = %q, want %q", key, got, want)
		}
	}
}

func TestNormalizeRejectsBadNamesAndCleansTheRest(t *testing.T) {
	bad := Event{Name: "Add To Cart"}
	if err := bad.Normalize(); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("err = %v, want ErrInvalidName", err)
	}

	event := Event{Name: Search, CartKey: "cart_K1", SearchQuery: "Mail ME a@b.de"}
	if err := event.Normalize(); err != nil {
		t.Fatal(err)
	}
	if event.CartKey != "K1" || event.SearchQuery != "mail me [email]" {
		t.Errorf("got cart key %q and query %q", event.CartKey, event.SearchQuery)
	}
}

func TestLedgerEntriesAreSignedDeltas(t *testing.T) {
	order := OrderLedgerEntry{EventID: "evt_1", Kind: OrderPlaced, GrossCents: 11900, TaxCents: 1900, NetCents: 10000, Itemized: true}
	refund := OrderLedgerEntry{EventID: "evt_2", Kind: OrderRefund, RefundCents: -5950, TaxCents: -950, NetCents: -5000, Itemized: true}

	for _, entry := range []OrderLedgerEntry{order, refund} {
		if err := entry.Validate(); err != nil {
			t.Errorf("%+v: %v", entry, err)
		}
	}
	if net := order.GrossCents + order.RefundCents + refund.GrossCents + refund.RefundCents; net != 5950 {
		t.Errorf("net revenue = %d, want 5950", net)
	}

	for entry, want := range map[OrderLedgerEntry]error{
		{Kind: OrderPlaced, GrossCents: 100}:                                                       ErrMissingEventID,
		{EventID: "e", Kind: OrderPlaced, GrossCents: -100}:                                        ErrOrderSign,
		{EventID: "e", Kind: OrderPlaced, RefundCents: -100}:                                       ErrOrderSign,
		{EventID: "e", Kind: OrderRefund, RefundCents: 100}:                                        ErrReversalSign,
		{EventID: "e", Kind: OrderCancel, GrossCents: -100}:                                        ErrReversalSign,
		{EventID: "e", Kind: OrderRefund, RefundCents: -100, NetCents: 100, Itemized: true}:        ErrReversalSign,
		{EventID: "e", Kind: OrderPlaced, GrossCents: 100, NetCents: 90, Itemized: true}:           ErrSalesMismatch,
		{EventID: "e", Kind: OrderPlaced, GrossCents: 100, NetCents: 100}:                          ErrSalesMismatch,
		{EventID: "e", Kind: OrderCancel, RefundCents: -100, ShippingCents: -100, Itemized: false}: ErrSalesMismatch,
		{EventID: "e", Kind: OrderRefund, RefundCents: -100, CancelsOrder: true}:                   ErrCancelsOrder,
	} {
		if err := entry.Validate(); !errors.Is(err, want) {
			t.Errorf("%+v: err = %v, want %v", entry, err, want)
		}
	}
}

func TestOnlySalesThatAddUpItemizeAnEntry(t *testing.T) {
	// 100.00 of goods less 10.00 off, 4.90 shipping, 18.03 VAT: the buyer pays 112.93.
	sales := Sales{Gross: 10000, Discounts: 1000, Shipping: 490, Tax: 1803}

	order := OrderLedgerEntry{EventID: "e", Kind: OrderPlaced, GrossCents: 11293}
	if !order.Itemize(sales) || order.Validate() != nil {
		t.Fatalf("order not itemized: %+v", order)
	}
	if order.NetCents != 9000 || order.DiscountCents != 1000 || order.ShippingCents != 490 || order.TaxCents != 1803 {
		t.Errorf("order = %+v", order)
	}

	// A refund books its goods after their discounts as returns, never a discount of its own.
	refund := OrderLedgerEntry{EventID: "e", Kind: OrderRefund, RefundCents: -3570}
	if !refund.Itemize(Sales{Gross: 3300, Discounts: 300, Tax: 570}) || refund.Validate() != nil {
		t.Fatalf("refund not itemized: %+v", refund)
	}
	if refund.NetCents != -3000 || refund.DiscountCents != 0 || refund.ShippingCents != 0 || refund.TaxCents != -570 {
		t.Errorf("refund = %+v", refund)
	}

	for name, entry := range map[string]OrderLedgerEntry{
		"short of the money":   {EventID: "e", Kind: OrderPlaced, GrossCents: 11300},
		"refund of more money": {EventID: "e", Kind: OrderRefund, RefundCents: -11300},
	} {
		if entry.Itemize(sales) || entry.Itemized || entry.NetCents != 0 || entry.Validate() != nil {
			t.Errorf("%s: itemized %+v", name, entry)
		}
	}
}

func TestNormalizeBoundsEveryTextField(t *testing.T) {
	long := strings.Repeat("ü", 400) // 800 bytes, two per rune
	e := Event{Name: AddToCart, SKU: long, Variant: long, CouponCode: long, City: long, Lines: []Line{{SKU: long, Variant: long}}}
	if err := e.Normalize(); err != nil {
		t.Fatal(err)
	}

	for name, got := range map[string]string{"sku": e.SKU, "variant": e.Variant, "coupon": e.CouponCode, "city": e.City, "line sku": e.Lines[0].SKU} {
		if len(got) > MaxText || !utf8.ValidString(got) {
			t.Errorf("%s kept %d bytes or split a rune", name, len(got))
		}
	}
	if len(e.Variant) > MaxShort {
		t.Errorf("variant kept %d bytes", len(e.Variant))
	}
}
