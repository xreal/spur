package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/orbcartevents"
)

// Webhooks are server-to-server: no session, no CSRF, no prefix. Each
// provider proves its deliveries with its own signature.
func Webhooks(route *routing.Router, cfg *config.Config) {
	route.Post("/webhooks/orbcart/{site}", orbcartevents.Store)
}
