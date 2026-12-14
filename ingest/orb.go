package ingest

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strconv"
	"strings"
	"time"

	"app/pkg/events"
)

// orbEvent is one @orbcommerce/storefront-events event as its toEndpoint
// listener posts it: a bare JSON array of these.
type orbEvent struct {
	ID          string         `json:"id"`
	Time        string         `json:"time"`
	Type        string         `json:"type"`
	Subject     string         `json:"subject"`
	Environment string         `json:"environment"`
	Part        string         `json:"part"`
	Path        []string       `json:"path"`
	Data        jsontext.Value `json:"data"`
}

type orbMoney struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

// orbLine covers OrbCart's EventLine and the storefront's EventProduct.
type orbLine struct {
	Reference string    `json:"reference"`
	Quantity  int64     `json:"quantity"`
	Price     *orbMoney `json:"price"`
	Net       *orbMoney `json:"net"`
	Brand     string    `json:"brand"`
	Category  string    `json:"category"`
	Variant   string    `json:"variant"`
}

// orbData is the union of every standard event's data.
type orbData struct {
	orbLine

	List     string    `json:"list"`
	Products []orbLine `json:"products"`
	Fields   []string  `json:"fields"`
	Lines    []orbLine `json:"lines"`
	Total    *orbMoney `json:"total"`
	Tax      *orbMoney `json:"tax"`
	Shipping *orbMoney `json:"shipping"`
	Coupon   string    `json:"coupon"`
	From     int64     `json:"from"`
	To       int64     `json:"to"`
	Applied  *bool     `json:"applied"`
	Step     string    `json:"step"`
	Regions  []string  `json:"regions"`
	Method   string    `json:"method"`
	Code     string    `json:"code"`
	Outcome  string    `json:"outcome"`
	Order    string    `json:"order"`
}

// countsFor reports whether the event comes from the environment the site
// tracks; OrbCart's test and preview-{name} traffic never feeds a live site.
func (o orbEvent) countsFor(site *Site) bool {
	return o.Environment == "" || o.Environment == cmp.Or(site.Environment, "live")
}

func (o orbEvent) at() time.Time {
	t, err := time.Parse(time.RFC3339Nano, o.Time)
	if err != nil {
		return time.Time{}
	}

	return t
}

// event maps the storefront fact onto Spur's taxonomy. It reports false for
// facts that carry nothing to count, such as a line change to the same
// quantity.
func (o orbEvent) event() (events.Event, bool) {
	// Data is decoded leniently: a field of an unexpected shape stays empty
	// instead of failing the event, let alone the batch it came in.
	var d orbData
	if len(o.Data) > 0 && o.Data.Kind() == '{' {
		_ = json.Unmarshal(o.Data, &d)
	}

	e := events.Event{CartKey: o.Subject, Props: events.Props{}}
	if o.Part != "" {
		e.Props["part"] = o.Part
	}
	if len(o.Path) > 0 {
		e.Props["scope"] = strings.Join(o.Path, "/")
	}

	switch o.Type {
	case "product.viewed":
		e.Name = events.ProductView
		d.orbLine.fill(&e)
	case "product.selected":
		e.Name = events.ProductSelect
		d.orbLine.fill(&e)
		e.Props["list"] = d.List
	case "product_list.viewed":
		e.Name = events.ListView
		e.Lines, e.Currency = lines(d.Products)
		e.Props["list"] = d.List
	case "cart.viewed":
		e.Name = events.ViewCart
		d.cart(&e)
	case "cart.line_added":
		e.Name = events.AddToCart
		d.orbLine.fill(&e)
	case "cart.line_removed":
		e.Name = events.RemoveFromCart
		d.orbLine.fill(&e)
	case "cart.line_changed":
		delta := d.To - d.From
		if delta == 0 {
			return e, false
		}
		e.Name, e.SKU, e.Quantity = events.AddToCart, d.Reference, clampInt16(delta)
		if delta < 0 {
			e.Name, e.Quantity = events.RemoveFromCart, clampInt16(-delta)
		}
	case "cart.code_entered":
		e.Name = events.CouponEntered
		e.Props["applied"] = applied(d.Applied)
	case "cart.gift_card_entered":
		e.Name = events.GiftCardEntered
		e.Props["applied"] = applied(d.Applied)
	case "checkout.started":
		e.Name = events.BeginCheckout
		d.cart(&e)
	case "checkout.step_entered":
		e.Name, e.CheckoutStep = events.CheckoutStep, d.Step
	case "checkout.step_completed":
		e.Name, e.CheckoutStep = events.CheckoutStepComplete, d.Step
		e.Props["regions"] = strings.Join(d.Regions, ",")
	case "checkout.shipping_chosen":
		e.Name, e.ShippingMethod = events.ShippingSelect, d.Method
		d.cart(&e)
		if d.Price != nil {
			e.Shipping = clampInt32(d.Price.Amount)
			e.Currency = cmp.Or(e.Currency, d.Price.Currency)
		}
	case "checkout.payment_chosen":
		e.Name, e.Payment = events.PaymentSelect, d.Method
		d.cart(&e)
	case "checkout.refused":
		e.Name = events.CheckoutRefused
		e.Props["code"] = d.Code
		e.Props["fields"] = strings.Join(d.Fields, ",")
	case "checkout.order_requested":
		e.Name = events.OrderRequested
		d.cart(&e)
	case "checkout.payment_failed":
		e.Name = events.PaymentFailed
		e.Props["outcome"] = d.Outcome
	case "checkout.ordered":
		e.Name = events.Purchase
		d.cart(&e)
		if d.Tax != nil {
			e.Tax = clampInt32(d.Tax.Amount)
		}
		if d.Shipping != nil {
			e.Shipping = clampInt32(d.Shipping.Amount)
		}
		if e.CartKey == "" {
			e.CartKey = d.Order
		}
	case "ui.pressed", "ui.opened", "ui.closed", "ui.submitted", "ui.rejected":
		e.Name = events.Name("ui_" + strings.TrimPrefix(o.Type, "ui."))
		if len(d.Fields) > 0 {
			e.Props["fields"] = strings.Join(d.Fields, ",")
		}
	default:
		// A merchant's own "namespace.fact" becomes the custom event
		// namespace_fact; its flat data becomes props.
		e.Name = events.Name(strings.ReplaceAll(o.Type, ".", "_"))
		var custom rawProps
		if len(o.Data) > 0 && o.Data.Kind() == '{' {
			_ = json.Unmarshal(o.Data, &custom)
		}
		e.ValueCents, e.Currency = measure(custom["value"], custom["currency"])
		delete(custom, "value")
		delete(custom, "currency")
		mergeProps(e.Props, custom)
	}

	return e, true
}

func (l orbLine) fill(e *events.Event) {
	e.SKU, e.Variant, e.Category, e.Brand = l.Reference, l.Variant, l.Category, l.Brand
	e.Quantity = clampInt16(l.Quantity)
	if l.Price != nil {
		e.PriceCents, e.Currency = clampInt32(l.Price.Amount), l.Price.Currency
	}
}

func (d orbData) cart(e *events.Event) {
	var currency string
	e.Lines, currency = lines(d.Lines)
	e.CouponCode = d.Coupon
	if d.Total != nil {
		e.ValueCents, e.Currency = d.Total.Amount, d.Total.Currency
	} else {
		e.Currency = currency
	}
}

// lines keeps each line's unit price; a line without a price but with its
// net total gets the net unit price instead.
func lines(source []orbLine) ([]events.Line, string) {
	var currency string
	out := make([]events.Line, 0, min(len(source), events.MaxLines))
	for _, l := range source[:min(len(source), events.MaxLines)] {
		line := events.Line{SKU: l.Reference, Variant: l.Variant, Quantity: clampInt16(l.Quantity)}
		switch {
		case l.Price != nil:
			line.PriceCents, currency = clampInt32(l.Price.Amount), l.Price.Currency
		case l.Net != nil && l.Quantity > 0:
			line.PriceCents, currency = clampInt32(l.Net.Amount/l.Quantity), l.Net.Currency
		}
		out = append(out, line)
	}

	return out, currency
}

func applied(ok *bool) string {
	return strconv.FormatBool(ok != nil && *ok)
}
