// Package connection walks a site's team through connecting the shop: the
// tracker on its pages, a live check that its events arrive and its signed
// orders, whichever system the shop runs on. A new site opens here, and the
// page stays reachable for a new storefront or a reinstall.
package connection

import (
	"context"
	"fmt"
	"html"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/analytics"
	"app/handlers/admin"
	"app/models"
	"app/pkg/brand"
	"app/services"
	"app/webhooks/shopify"
)

// Shop is how one shop system sends the site its orders.
type Shop struct {
	URL       string `json:"url"`
	Connected bool   `json:"connected"`
	// JWKS is the key set OrbCart's signatures are verified against.
	JWKS *string `json:"jwks,omitempty"`
	// Secret signs the messages of a shop that has no secret of its own. Only
	// admins see it, who set up the sending end.
	Secret string `json:"secret,omitempty"`
}

// Show renders the checklist. Whether events arrive loads deferred, so the
// page stands while ClickHouse is away, and the page polls the latest
// arrival alone until one comes in.
func Show(r *web.Request) *web.Response {
	scope := admin.From(r)
	site, err := model.Find[models.Site](r, scope.Site.ID)
	if err != nil {
		return web.Fail(err)
	}
	shops, err := shopsOf(r, site, scope.Manages())
	if err != nil {
		return web.Fail(err)
	}
	ingest := services.From(r).IngestURL
	clickhouse := services.From(r).Analytics
	today := scope.LastDays(1)

	return inertia.Render("Connect", inertia.Props{
		"domain":        site.Domain,
		"snippet":       Snippet(ingest, site.PublicKey),
		"storefrontEnv": variable("URL", ingest) + "\n" + variable("SITE", site.PublicKey),
		"orbcartEnv":    variable("WEBHOOK_URL", shops[models.OrbCart].URL),
		"shops":         shops,
		"shopifyApp":    shopify.AppConfig(shops[models.Shopify].URL),
		"tracking": inertia.Defer(func(ctx context.Context) (analytics.Tracking, error) {
			return clickhouse.Tracking(ctx, scope.Site.ID, today)
		}, "tracking").Rescue(),
		"arrival": inertia.Defer(func(ctx context.Context) (*analytics.Arrival, error) {
			return clickhouse.LastArrival(ctx, scope.Site.ID, scope.Now)
		}, "arrival").Rescue(),
	})
}

// Snippet is the script tag a shop puts on every page. Deferred, it never
// holds up the page it counts.
func Snippet(ingestURL, publicKey string) string {
	return fmt.Sprintf(`<script defer src="%s" data-site="%s"></script>`,
		html.EscapeString(ingestURL+brand.ScriptPath), html.EscapeString(publicKey))
}

// variable is a line of an .env file, as OrbCommerce's storefront and
// OrbCart read their settings for the product.
func variable(name, value string) string {
	return brand.EnvPrefix + name + "=" + value
}

// shopsOf lists every shop system with the site's connection to it, if any.
func shopsOf(ctx context.Context, site models.Site, manages bool) (map[models.ShopSystem]Shop, error) {
	endpoints, err := model.Query[models.WebhookEndpoint]().WhereEq("site_id", site.ID).Get(ctx)
	if err != nil {
		return nil, err
	}

	shops := make(map[models.ShopSystem]Shop, len(models.ShopSystems))
	for _, system := range models.ShopSystems {
		shops[system] = Shop{URL: urls.To(ctx, system.WebhookPath(site.PublicKey))}
	}
	for _, endpoint := range endpoints {
		shop := shops[endpoint.Provider]
		shop.Connected, shop.JWKS = true, endpoint.JWKSURL
		// Shopify made its secret, so the merchant finds it there.
		if manages && endpoint.Secret != nil && endpoint.Provider != models.Shopify {
			shop.Secret = endpoint.Secret.Value
		}
		shops[endpoint.Provider] = shop
	}

	return shops, nil
}
