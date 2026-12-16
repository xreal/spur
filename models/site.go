package models

import (
	"crypto/rand"
	"net/url"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/model"
)

// ConsentMode decides when the ingest recognizes a visitor across days. It
// mirrors ingest.ConsentMode, which reads sites.consent_mode.
type ConsentMode string

const (
	Cookieless      ConsentMode = "cookieless"
	ConsentRequired ConsentMode = "consent"
	FullRecognition ConsentMode = "full"
)

// Raw events live at most this long in ClickHouse, whatever a site keeps;
// reports read rollups and keep their history.
const (
	MinRetentionDays = 7
	MaxRetentionDays = 90
)

// PublicKeyPrefix starts every site's key in the tracker snippet. It names
// no product and no "track" word, so blocklists have nothing to match.
const PublicKeyPrefix = "pk_"

// Site is one shop that Spur counts. PublicKey is public by design: it sits
// in the shop's HTML and only names the site to the ingest.
type Site struct {
	model.Model

	ID             int64       `json:"id"`
	OrganizationID int64       `json:"-"`
	Name           string      `json:"name"`
	Domain         string      `json:"domain"`
	PublicKey      string      `json:"publicKey"`
	Currency       string      `json:"currency"`
	ConsentMode    ConsentMode `json:"consentMode"`
	RetentionDays  int         `json:"retentionDays"`
	Environment    string      `json:"environment"`
	Timezone       string      `json:"timezone"`
	CreatedAt      *time.Time  `json:"-"`
	UpdatedAt      *time.Time  `json:"-"`
}

// NewPublicKey returns a fresh random key; 26 base32 characters carry 130
// bits, so nobody guesses another shop's key.
func NewPublicKey() string {
	return PublicKeyPrefix + strings.ToLower(rand.Text())
}

// LiveEnvironment is the environment of a shop that takes real orders. A
// site of any other one counts only the orders of that test shop.
const LiveEnvironment = "live"

func (s Site) Live() bool {
	return s.Environment == LiveEnvironment
}

var hostname = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// SiteDomain reduces what a merchant types, such as "https://www.Shop.com/",
// to the host the ingest matches browser origins against: lower case,
// without scheme, port, path or "www.". It reports false for anything that
// is not a host name; internationalized names are entered in punycode.
func SiteDomain(typed string) (string, bool) {
	typed = strings.TrimSpace(typed)
	if !strings.Contains(typed, "://") {
		typed = "//" + typed
	}
	parsed, err := url.Parse(typed)
	if err != nil {
		return "", false
	}

	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	host = strings.TrimPrefix(host, "www.")
	if len(host) > 253 || !hostname.MatchString(host) {
		return "", false
	}

	return host, true
}

// Currencies are the ISO 4217 codes in use, the ones a shop can sell in.
var Currencies = strings.Fields(`
	AED AFN ALL AMD ANG AOA ARS AUD AWG AZN BAM BBD BDT BGN BHD BIF BMD BND BOB BRL BSD BTN BWP BYN BZD
	CAD CDF CHF CLP CNY COP CRC CUP CVE CZK DJF DKK DOP DZD EGP ERN ETB EUR FJD FKP GBP GEL GHS GIP GMD
	GNF GTQ GYD HKD HNL HTG HUF IDR ILS INR IQD IRR ISK JMD JOD JPY KES KGS KHR KMF KPW KRW KWD KYD KZT
	LAK LBP LKR LRD LSL LYD MAD MDL MGA MKD MMK MNT MOP MRU MUR MVR MWK MXN MYR MZN NAD NGN NIO NOK NPR
	NZD OMR PAB PEN PGK PHP PKR PLN PYG QAR RON RSD RUB RWF SAR SBD SCR SDG SEK SGD SHP SLE SOS SRD SSP
	STN SVC SYP SZL THB TJS TMT TND TOP TRY TTD TWD TZS UAH UGX USD UYU UZS VES VND VUV WST XAF XCD XCG
	XOF XPF YER ZAR ZMW ZWG
`)
