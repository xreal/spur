package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/api"
	"app/handlers/mcp"
)

// Bare routes skip the web and API groups: no session, no CSRF check, no
// prefix. Webhooks prove themselves with the provider's signature, MCP
// clients with an API key. The security headers left the global stack so
// share links can be framed, and come back here.
func Bare(route *routing.Router, cfg *config.Config) {
	route = route.Middleware(middleware.SecurityHeaders{})

	Webhooks(route, cfg)
	route.JSON().Middleware(auth.Via(api.User), api.Throttle{}).Post("/mcp", mcp.Handle).Limits(web.Limits{Body: mcp.MaxBody})
}
