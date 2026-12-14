package orbcarttest

// OrbCart's own events for one order of three pairs of socks and a tent set,
// at gross prices with 19% VAT, 7% off the order and 4.95 shipping.
const (
	Order = `{"specversion":"1.0","id":"evt_S_1","type":"order.created","source":"https://cart.test","subject":"ord_S","time":"2026-12-12T09:00:00Z","environment":"live","channel":"de","data":{"order":{"id":"ord_S","number":"NG-2026-004711","version":1},"total":{"amount":22787,"currency":"EUR"},"sales":{"gross":{"amount":20143,"currency":"EUR"},"discounts":{"amount":1410,"currency":"EUR"},"shipping":{"amount":416,"currency":"EUR"},"deposit":{"amount":0,"currency":"EUR"},"giftCards":{"amount":0,"currency":"EUR"},"tax":{"amount":3638,"currency":"EUR"}},"lines":[{"line":"l_1","reference":"SOCKS","quantity":3},{"line":"l_2","reference":"TENT-SET","quantity":1}]}}`
	// A pair of socks and the shipping go back.
	Refund = `{"specversion":"1.0","id":"evt_S_2","type":"payment.refunded","source":"https://cart.test","subject":"ord_S","time":"2026-12-12T10:00:00Z","environment":"live","channel":"de","data":{"order":{"id":"ord_S","number":"NG-2026-004711","version":2},"payment":"pay_S_1","refund":"refund_S_2","amount":{"amount":2346,"currency":"EUR"},"lines":[{"line":"l_1","quantity":1}],"shipping":true,"sales":{"gross":{"amount":1673,"currency":"EUR"},"discounts":{"amount":117,"currency":"EUR"},"shipping":{"amount":416,"currency":"EUR"},"deposit":{"amount":0,"currency":"EUR"},"giftCards":{"amount":0,"currency":"EUR"},"tax":{"amount":374,"currency":"EUR"}},"provider":"stripe","providerReference":"re_S_2"}}`
	// The Payment is released before any capture, told before OrbCart said
	// what a release leaves uncaptured.
	Release = `{"specversion":"1.0","id":"evt_S_3","type":"payment.canceled","source":"https://cart.test","subject":"ord_S","time":"2026-12-12T11:00:00Z","environment":"live","channel":"de","data":{"order":{"id":"ord_S"},"cart":"cart_S","payment":"pay_S_1","quote":"qt_S","amount":{"amount":22787,"currency":"EUR"},"method":"card","provider":"stripe","sales":{"gross":{"amount":20143,"currency":"EUR"},"discounts":{"amount":1410,"currency":"EUR"},"shipping":{"amount":416,"currency":"EUR"},"deposit":{"amount":0,"currency":"EUR"},"giftCards":{"amount":0,"currency":"EUR"},"tax":{"amount":3638,"currency":"EUR"}}}}`
)

// The same order canceled before its capture on shipment: first a pair of
// socks, then the rest with the shipping, and then its Payment released,
// which the cancellations told already.
const (
	CanceledSock = `{"specversion":"1.0","id":"evt_S_6","type":"order.canceled","source":"https://cart.test","subject":"ord_S","time":"2026-12-12T10:30:00Z","environment":"live","channel":"de","data":{"order":{"id":"ord_S","number":"NG-2026-004711","version":2},"lines":[{"line":"l_1","quantity":1}],"whole":false,"uncaptured":{"amount":1851,"currency":"EUR"},"sales":{"gross":{"amount":1673,"currency":"EUR"},"discounts":{"amount":117,"currency":"EUR"},"shipping":{"amount":0,"currency":"EUR"},"deposit":{"amount":0,"currency":"EUR"},"giftCards":{"amount":0,"currency":"EUR"},"tax":{"amount":295,"currency":"EUR"}}}}`
	CanceledRest = `{"specversion":"1.0","id":"evt_S_7","type":"order.canceled","source":"https://cart.test","subject":"ord_S","time":"2026-12-12T11:00:00Z","environment":"live","channel":"de","data":{"order":{"id":"ord_S","number":"NG-2026-004711","version":3},"lines":[{"line":"l_1","quantity":2},{"line":"l_2","quantity":1}],"whole":true,"uncaptured":{"amount":20936,"currency":"EUR"},"sales":{"gross":{"amount":18470,"currency":"EUR"},"discounts":{"amount":1293,"currency":"EUR"},"shipping":{"amount":416,"currency":"EUR"},"deposit":{"amount":0,"currency":"EUR"},"giftCards":{"amount":0,"currency":"EUR"},"tax":{"amount":3343,"currency":"EUR"}}}}`
	Released     = `{"specversion":"1.0","id":"evt_S_8","type":"payment.canceled","source":"https://cart.test","subject":"ord_S","time":"2026-12-12T11:00:05Z","environment":"live","channel":"de","data":{"order":{"id":"ord_S"},"cart":"cart_S","payment":"pay_S_1","quote":"qt_S","amount":{"amount":22787,"currency":"EUR"},"method":"card","provider":"stripe","uncaptured":{"amount":0,"currency":"EUR"}}}`
)

// The same order paid in full and then canceled whole: its refund takes the
// money back, so the cancellation takes nothing off itself.
const CanceledPaid = `{"specversion":"1.0","id":"evt_S_10","type":"order.canceled","source":"https://cart.test","subject":"ord_S","time":"2026-12-12T12:00:00Z","environment":"live","channel":"de","data":{"order":{"id":"ord_S","number":"NG-2026-004711","version":3},"lines":[{"line":"l_1","quantity":3},{"line":"l_2","quantity":1}],"whole":true,"uncaptured":{"amount":0,"currency":"EUR"}}}`
