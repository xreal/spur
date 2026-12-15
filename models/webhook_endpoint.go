package models

import (
	"time"

	"go.laravel.com/crypt"
)

// ShopSystem is where a site's orders come from. Its value is also the last
// part of the webhook's path.
type ShopSystem string

const (
	OrbCart  ShopSystem = "orbcart"
	Shopify  ShopSystem = "shopify"
	Shopware ShopSystem = "shopware"
	// OtherShop sends the plain order message from code of its own.
	OtherShop ShopSystem = "orders"
)

var ShopSystems = []ShopSystem{OrbCart, Shopify, Shopware, OtherShop}

// WebhookPath is where the system posts the orders of the site with the key.
func (s ShopSystem) WebhookPath(publicKey string) string {
	return "/webhooks/" + string(s) + "/" + publicKey
}

// WebhookEndpoint lets one shop system send a site its orders. OrbCart signs
// them with a key of its JWKS, every other system with a shared Secret.
type WebhookEndpoint struct {
	ID        int64
	SiteID    int64
	Provider  ShopSystem
	Secret    *crypt.Encrypted[string]
	JWKSURL   *string `db:"jwks_url"`
	CreatedAt *time.Time
	UpdatedAt *time.Time
}
