package events

import (
	"errors"
	"fmt"

	"github.com/ClickHouse/ch-go/proto"
)

// Table is the ClickHouse table Columns writes to.
const Table = "events"

var ErrSchemaMismatch = errors.New("events: native block does not match the events columns")

// Columns is a reusable column-oriented batch of events in ClickHouse's
// Native format. One flusher goroutine owns one Columns: Append, Input and
// Reset are not safe for concurrent use.
type Columns struct {
	siteID         proto.ColUInt32
	channel        *proto.ColLowCardinality[string]
	timestamp      *proto.ColDateTime64
	name           *proto.ColLowCardinality[string]
	sessionID      proto.ColUInt64
	visitStart     *proto.ColDateTime64
	firsts         proto.ColUInt16
	visitorID      proto.ColUInt64
	customerHash   proto.ColUInt64
	consent        proto.ColEnum8
	surface        proto.ColEnum8
	cartKey        proto.ColStr
	path           proto.ColStr
	sku            proto.ColStr
	variant        *proto.ColLowCardinality[string]
	category       *proto.ColLowCardinality[string]
	brand          *proto.ColLowCardinality[string]
	stock          proto.ColEnum8
	price          proto.ColInt32
	value          proto.ColInt64
	discount       proto.ColInt32
	shipping       proto.ColInt32
	tax            proto.ColInt32
	quantity       proto.ColInt16
	currency       proto.ColFixedStr
	coupon         *proto.ColLowCardinality[string]
	checkoutStep   *proto.ColLowCardinality[string]
	shippingMethod *proto.ColLowCardinality[string]
	payment        *proto.ColLowCardinality[string]
	express        proto.ColUInt8
	resumed        proto.ColUInt8
	lineSKUs       *proto.ColArr[string]
	lineVariants   *proto.ColArr[string]
	lineQuantities *proto.ColArr[int16]
	linePrices     *proto.ColArr[int32]
	country        proto.ColFixedStr
	region         *proto.ColLowCardinality[string]
	city           *proto.ColLowCardinality[string]
	asn            proto.ColUInt32
	asOrg          *proto.ColLowCardinality[string]
	device         proto.ColEnum8
	os             *proto.ColLowCardinality[string]
	osVersion      *proto.ColLowCardinality[string]
	browser        *proto.ColLowCardinality[string]
	browserVersion *proto.ColLowCardinality[string]
	language       *proto.ColLowCardinality[string]
	utmSource      *proto.ColLowCardinality[string]
	utmMedium      *proto.ColLowCardinality[string]
	utmCampaign    *proto.ColLowCardinality[string]
	utmContent     *proto.ColLowCardinality[string]
	utmTerm        proto.ColStr
	referrer       *proto.ColLowCardinality[string]
	acquisition    *proto.ColLowCardinality[string]
	clickID        *proto.ColLowCardinality[string]
	landingPath    proto.ColStr
	searchQuery    proto.ColStr
	searchResults  proto.ColUInt16
	searchQueryID  proto.ColStr
	vitals         proto.ColUInt8
	ttfb           proto.ColUInt16
	lcp            proto.ColUInt16
	inp            proto.ColUInt16
	cls            proto.ColUInt16
	rtt            proto.ColUInt16
	engaged        proto.ColUInt32
	scroll         proto.ColUInt8
	props          *proto.ColMap[string, string]

	columns []namedColumn
	input   proto.Input

	// Scratch space reused across rows, so appending allocates nothing
	// once the columns have grown to batch size.
	skus       []string
	variants   []string
	quantities []int16
	prices     []int32
}

func NewColumns() *Columns {
	c := &Columns{
		channel:        lowCardinality(),
		timestamp:      new(proto.ColDateTime64).WithPrecision(proto.PrecisionSecond),
		name:           lowCardinality(),
		visitStart:     new(proto.ColDateTime64).WithPrecision(proto.PrecisionSecond),
		variant:        lowCardinality(),
		category:       lowCardinality(),
		brand:          lowCardinality(),
		coupon:         lowCardinality(),
		checkoutStep:   lowCardinality(),
		shippingMethod: lowCardinality(),
		payment:        lowCardinality(),
		lineSKUs:       proto.NewArray[string](new(proto.ColStr)),
		lineVariants:   proto.NewArray[string](lowCardinality()),
		lineQuantities: proto.NewArray[int16](new(proto.ColInt16)),
		linePrices:     proto.NewArray[int32](new(proto.ColInt32)),
		region:         lowCardinality(),
		city:           lowCardinality(),
		asOrg:          lowCardinality(),
		os:             lowCardinality(),
		osVersion:      lowCardinality(),
		browser:        lowCardinality(),
		browserVersion: lowCardinality(),
		language:       lowCardinality(),
		utmSource:      lowCardinality(),
		utmMedium:      lowCardinality(),
		utmCampaign:    lowCardinality(),
		utmContent:     lowCardinality(),
		referrer:       lowCardinality(),
		acquisition:    lowCardinality(),
		clickID:        lowCardinality(),
		props:          proto.NewMap[string, string](lowCardinality(), new(proto.ColStr)),
	}
	c.currency.SetSize(3)
	c.country.SetSize(2)

	c.columns = []namedColumn{
		{"site_id", &c.siteID},
		{"channel", c.channel},
		{"timestamp", c.timestamp},
		{"event_name", c.name},
		{"session_id", &c.sessionID},
		{"visit_start", c.visitStart},
		{"visit_firsts", &c.firsts},
		{"visitor_id", &c.visitorID},
		{"customer_hash", &c.customerHash},
		{"consent_level", proto.Alias(&c.consent, "Enum8('anonymous' = 0, 'full' = 1)")},
		{"surface", proto.Alias(&c.surface, "Enum8('storefront' = 0, 'agent' = 1)")},
		{"cart_key", &c.cartKey},
		{"path", &c.path},
		{"sku", &c.sku},
		{"variant", c.variant},
		{"category", c.category},
		{"brand", c.brand},
		{"stock", proto.Alias(&c.stock, "Enum8('unknown' = 0, 'in_stock' = 1, 'out_of_stock' = 2)")},
		{"price_cents", &c.price},
		{"value_cents", &c.value},
		{"discount_cents", &c.discount},
		{"shipping_cents", &c.shipping},
		{"tax_cents", &c.tax},
		{"quantity", &c.quantity},
		{"currency", &c.currency},
		{"coupon_code", c.coupon},
		{"checkout_step", c.checkoutStep},
		{"shipping_method", c.shippingMethod},
		{"payment_method", c.payment},
		{"express_checkout", &c.express},
		{"resumed_cart", &c.resumed},
		{"line_skus", c.lineSKUs},
		{"line_variants", c.lineVariants},
		{"line_quantities", c.lineQuantities},
		{"line_prices", c.linePrices},
		{"country", &c.country},
		{"region", c.region},
		{"city", c.city},
		{"asn", &c.asn},
		{"as_org", c.asOrg},
		{"device", proto.Alias(&c.device, "Enum8('unknown' = 0, 'desktop' = 1, 'mobile' = 2, 'tablet' = 3)")},
		{"os", c.os},
		{"os_version", c.osVersion},
		{"browser", c.browser},
		{"browser_version", c.browserVersion},
		{"language", c.language},
		{"utm_source", c.utmSource},
		{"utm_medium", c.utmMedium},
		{"utm_campaign", c.utmCampaign},
		{"utm_content", c.utmContent},
		{"utm_term", &c.utmTerm},
		{"referrer_domain", c.referrer},
		{"acquisition", c.acquisition},
		{"click_id", c.clickID},
		{"landing_path", &c.landingPath},
		{"search_query", &c.searchQuery},
		{"search_results", &c.searchResults},
		{"search_query_id", &c.searchQueryID},
		{"vitals_mask", &c.vitals},
		{"ttfb_ms", &c.ttfb},
		{"lcp_ms", &c.lcp},
		{"inp_ms", &c.inp},
		{"cls_milli", &c.cls},
		{"rtt_ms", &c.rtt},
		{"engaged_ms", &c.engaged},
		{"scroll_depth", &c.scroll},
		{"props", c.props},
	}
	for _, col := range c.columns {
		c.input = append(c.input, proto.InputColumn{Name: col.name, Data: col.data})
	}

	return c
}

type namedColumn struct {
	name string
	data proto.Column
}

func lowCardinality() *proto.ColLowCardinality[string] {
	return new(proto.ColStr).LowCardinality()
}

// Append adds one normalized event as a row.
func (c *Columns) Append(e *Event) {
	c.siteID.Append(e.SiteID)
	c.channel.Append(e.Channel)
	c.timestamp.Append(e.Timestamp)
	c.name.Append(string(e.Name))
	c.sessionID.Append(e.SessionID)
	c.visitStart.Append(e.VisitStart)
	c.firsts.Append(uint16(e.Firsts))
	c.visitorID.Append(e.VisitorID)
	c.customerHash.Append(e.CustomerHash)
	c.consent.Append(proto.Enum8(e.Consent))
	c.surface.Append(proto.Enum8(e.Surface))
	c.cartKey.Append(e.CartKey)
	c.path.Append(e.Path)
	c.sku.Append(e.SKU)
	c.variant.Append(e.Variant)
	c.category.Append(e.Category)
	c.brand.Append(e.Brand)
	c.stock.Append(proto.Enum8(e.Stock))
	c.price.Append(e.PriceCents)
	c.value.Append(e.ValueCents)
	c.discount.Append(e.Discount)
	c.shipping.Append(e.Shipping)
	c.tax.Append(e.Tax)
	c.quantity.Append(e.Quantity)
	appendFixed(&c.currency, e.Currency)
	c.coupon.Append(e.CouponCode)
	c.checkoutStep.Append(e.CheckoutStep)
	c.shippingMethod.Append(e.ShippingMethod)
	c.payment.Append(e.Payment)
	c.express.Append(flag(e.Express))
	c.resumed.Append(flag(e.ResumedCart))
	c.appendLines(e.Lines)
	appendFixed(&c.country, e.Country)
	c.region.Append(e.Region)
	c.city.Append(e.City)
	c.asn.Append(e.ASN)
	c.asOrg.Append(e.ASOrg)
	c.device.Append(proto.Enum8(e.Device))
	c.os.Append(e.OS)
	c.osVersion.Append(e.OSVersion)
	c.browser.Append(e.Browser)
	c.browserVersion.Append(e.BrowserVersion)
	c.language.Append(e.Language)
	c.utmSource.Append(e.UTMSource)
	c.utmMedium.Append(e.UTMMedium)
	c.utmCampaign.Append(e.UTMCampaign)
	c.utmContent.Append(e.UTMContent)
	c.utmTerm.Append(e.UTMTerm)
	c.referrer.Append(e.ReferrerDomain)
	c.acquisition.Append(string(e.Acquisition))
	c.clickID.Append(e.ClickID)
	c.landingPath.Append(e.LandingPath)
	c.searchQuery.Append(e.SearchQuery)
	c.searchResults.Append(e.SearchResults)
	c.searchQueryID.Append(e.SearchQueryID)
	c.vitals.Append(uint8(e.Vitals))
	c.ttfb.Append(e.TTFBMillis)
	c.lcp.Append(e.LCPMillis)
	c.inp.Append(e.INPMillis)
	c.cls.Append(e.CLSMilli)
	c.rtt.Append(e.RTTMillis)
	c.engaged.Append(e.EngagedMillis)
	c.scroll.Append(e.ScrollDepth)
	c.props.Append(e.Props)
}

func (c *Columns) appendLines(lines []Line) {
	c.skus, c.variants, c.quantities, c.prices = c.skus[:0], c.variants[:0], c.quantities[:0], c.prices[:0]
	for _, line := range lines {
		c.skus = append(c.skus, line.SKU)
		c.variants = append(c.variants, line.Variant)
		c.quantities = append(c.quantities, line.Quantity)
		c.prices = append(c.prices, line.PriceCents)
	}

	c.lineSKUs.Append(c.skus)
	c.lineVariants.Append(c.variants)
	c.lineQuantities.Append(c.quantities)
	c.linePrices.Append(c.prices)
}

// appendFixed pads or cuts s to the column's FixedString width; ClickHouse
// stores an absent code as zero bytes.
func appendFixed(col *proto.ColFixedStr, s string) {
	var buf [8]byte
	copy(buf[:col.Size], s)
	col.Append(buf[:col.Size])
}

func flag(b bool) uint8 {
	if b {
		return 1
	}

	return 0
}

func (c *Columns) Rows() int {
	return c.siteID.Rows()
}

// Input is the column set ch-go streams in an INSERT; Input().Into(Table)
// renders the matching statement.
func (c *Columns) Input() proto.Input {
	return c.input
}

func (c *Columns) Reset() {
	for _, col := range c.columns {
		col.data.Reset()
	}
}

// EncodeNative writes the batch as a self-describing Native block: the row
// count, then each column's name, type, state and data. The disk WAL stores
// spilled batches in this form.
func (c *Columns) EncodeNative(buf *proto.Buffer) error {
	buf.PutInt(c.Rows())
	for _, col := range c.columns {
		buf.PutString(col.name)
		buf.PutString(string(col.data.Type()))
		if v, ok := col.data.(proto.Preparable); ok {
			if err := v.Prepare(); err != nil {
				return fmt.Errorf("events: prepare %s: %w", col.name, err)
			}
		}
		if v, ok := col.data.(proto.StateEncoder); ok {
			v.EncodeState(buf)
		}
		col.data.EncodeColumn(buf)
	}

	return nil
}

// DecodeNative replaces the batch with a block written by EncodeNative. A
// block from a different schema version fails with ErrSchemaMismatch.
func (c *Columns) DecodeNative(r *proto.Reader) error {
	c.Reset()

	rows, err := r.Int()
	if err != nil {
		return fmt.Errorf("events: rows: %w", err)
	}

	for _, col := range c.columns {
		name, err := r.Str()
		if err != nil {
			return fmt.Errorf("events: column name: %w", err)
		}
		kind, err := r.Str()
		if err != nil {
			return fmt.Errorf("events: column type: %w", err)
		}
		if name != col.name || kind != string(col.data.Type()) {
			return fmt.Errorf("%w: got %s %s, want %s %s", ErrSchemaMismatch, name, kind, col.name, col.data.Type())
		}

		if v, ok := col.data.(proto.StateDecoder); ok {
			if err := v.DecodeState(r); err != nil {
				return fmt.Errorf("events: %s state: %w", name, err)
			}
		}
		if err := col.data.DecodeColumn(r, rows); err != nil {
			return fmt.Errorf("events: %s: %w", name, err)
		}
	}

	return nil
}
