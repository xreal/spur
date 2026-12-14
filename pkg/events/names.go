package events

type Name string

// Built-in names never count against a site's custom event cap.
const (
	PageView      Name = "page_view"
	Engagement    Name = "engagement"
	OutboundClick Name = "outbound_click"

	CategoryView  Name = "category_view"
	ListView      Name = "list_view"
	ProductView   Name = "product_view"
	ProductSelect Name = "product_select"
	Search        Name = "search"

	AddToCart       Name = "add_to_cart"
	RemoveFromCart  Name = "remove_from_cart"
	ViewCart        Name = "view_cart"
	CouponEntered   Name = "coupon_entered"
	GiftCardEntered Name = "gift_card_entered"

	BeginCheckout        Name = "begin_checkout"
	CheckoutStep         Name = "checkout_step"
	CheckoutStepComplete Name = "checkout_step_complete"
	ShippingSelect       Name = "shipping_select"
	PaymentSelect        Name = "payment_select"
	CheckoutRefused      Name = "checkout_refused"
	OrderRequested       Name = "order_requested"
	PaymentFailed        Name = "payment_failed"
	Purchase             Name = "purchase"
	Refund               Name = "refund"

	UIPressed   Name = "ui_pressed"
	UIOpened    Name = "ui_opened"
	UIClosed    Name = "ui_closed"
	UISubmitted Name = "ui_submitted"
	UIRejected  Name = "ui_rejected"
)

var builtin = map[Name]bool{
	PageView: true, Engagement: true, OutboundClick: true,
	CategoryView: true, ListView: true, ProductView: true, ProductSelect: true, Search: true,
	AddToCart: true, RemoveFromCart: true, ViewCart: true, CouponEntered: true, GiftCardEntered: true,
	BeginCheckout: true, CheckoutStep: true, CheckoutStepComplete: true, ShippingSelect: true,
	PaymentSelect: true, CheckoutRefused: true, OrderRequested: true, PaymentFailed: true,
	Purchase: true, Refund: true,
	UIPressed: true, UIOpened: true, UIClosed: true, UISubmitted: true, UIRejected: true,
}

// Builtin reports whether the name belongs to Spur's own taxonomy rather
// than to a merchant's custom events.
func (n Name) Builtin() bool {
	return builtin[n]
}

// movesUnits reports whether the event puts units into or out of a cart or
// order, so a missing quantity means one.
func (n Name) movesUnits() bool {
	return n == AddToCart || n == RemoveFromCart || n == Purchase
}
