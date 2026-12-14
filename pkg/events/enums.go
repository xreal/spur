package events

// The numeric values of these types match the Enum8 definitions in
// clickhouse/migrations; Columns sends them as raw Int8.

type ConsentLevel int8

const (
	Anonymous ConsentLevel = 0
	Full      ConsentLevel = 1
)

type Surface int8

const (
	Storefront Surface = 0
	Agent      Surface = 1
)

type Device int8

const (
	UnknownDevice Device = 0
	Desktop       Device = 1
	Mobile        Device = 2
	Tablet        Device = 3
)

// Stock is three-valued on purpose: a product view that says nothing about
// stock must not count as an out-of-stock view.
type Stock int8

const (
	UnknownStock Stock = 0
	InStock      Stock = 1
	OutOfStock   Stock = 2
)

// Acquisition is the channel group a session arrived through, derived from
// click ids, UTM tags and the referrer.
type Acquisition string

const (
	Direct        Acquisition = "direct"
	OrganicSearch Acquisition = "organic_search"
	PaidSearch    Acquisition = "paid_search"
	OrganicSocial Acquisition = "organic_social"
	PaidSocial    Acquisition = "paid_social"
	AIAssistant   Acquisition = "ai"
	Email         Acquisition = "email"
	Affiliate     Acquisition = "affiliate"
	Display       Acquisition = "display"
	Video         Acquisition = "video"
	SMS           Acquisition = "sms"
	Referral      Acquisition = "referral"
)

var acquisitions = map[Acquisition]bool{
	Direct: true, OrganicSearch: true, PaidSearch: true, OrganicSocial: true, PaidSocial: true, AIAssistant: true,
	Email: true, Affiliate: true, Display: true, Video: true, SMS: true, Referral: true,
}

// Known reports whether a names one of Spur's channel groups.
func (a Acquisition) Known() bool {
	return acquisitions[a]
}
