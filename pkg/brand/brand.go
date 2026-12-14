// Package brand holds every string that carries the product's working
// codename, so renaming the product is a change to this file.
package brand

const (
	Name = "Spur"
	Slug = "spur"

	// Repository is where the source, releases and image live.
	Repository = "https://github.com/xreal/spur"

	// VisitorCookie is the first-party Tier 2 cookie, set only after consent.
	VisitorCookie = Slug + "_vid"

	// AttributePrefix marks the tracker's declarative HTML bindings.
	AttributePrefix = "data-" + Slug + "-"

	// ScriptPath is where the ingest serves the tracker; a one-letter name
	// gives blocklists nothing to match.
	ScriptPath = "/s.js"

	// EnvPrefix starts the variables a shop's own servers read, such as
	// OrbCommerce's storefront finding the ingest.
	EnvPrefix = "SPUR_"

	// HeaderPrefix starts every header the edge proxy signs for ingest.
	HeaderPrefix = "X-" + Name + "-"

	// UptimeAgent is the User-Agent of uptime probes, so a shop's firewall
	// can tell them apart and let them through.
	UptimeAgent = "Mozilla/5.0 (compatible; " + Name + "-Uptime/1.0)"

	// WebhookAgent is the User-Agent of the alerts posted to a merchant's
	// own webhook.
	WebhookAgent = Name + "-Webhooks/1.0"

	// FaviconAgent fetches the icons of the sites that refer visitors.
	FaviconAgent = Name + "-Favicons/1.0"

	// TokenPrefix starts every API key, so a leaked one is recognizable in
	// a repository or a log and secret scanners can look for it.
	TokenPrefix = Slug + "_"
)
