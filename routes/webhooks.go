package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/orbcartevents"
	"app/handlers/ordermessages"
	"app/handlers/shopifyevents"
	"app/models"
)

// Webhooks are server-to-server: no session, no CSRF, no prefix. Each
// provider proves its deliveries with its own signature.
func Webhooks(route *routing.Router, cfg *config.Config) {
	route.Post("/webhooks/orbcart/{site}", orbcartevents.Store)
	route.Post("/webhooks/shopify/{site}", shopifyevents.Store)
	route.Post("/webhooks/shopware/{site}", ordermessages.StoreFrom(models.Shopware))
	route.Post("/webhooks/orders/{site}", ordermessages.StoreFrom(models.OtherShop))
}
