package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/api"
	"app/handlers/mcp"
	"app/handlers/pings"
	"app/handlers/serverwindows"
)

// Bare routes skip the web and API groups: no session, no CSRF check, no
// prefix. Webhooks prove themselves with the provider's signature, MCP
// clients with an API key, server agents with their server's token, and a
// job's address is its own permission. The security headers left the global
// stack so share links can be framed, and come back here.
func Bare(route *routing.Router, cfg *config.Config) {
	route = route.Middleware(middleware.SecurityHeaders{})

	Webhooks(route, cfg)
	route.JSON().Middleware(auth.Via(api.User), api.Throttle{}).Post("/mcp", mcp.Handle).Limits(web.Limits{Body: mcp.MaxBody})
	route.JSON().Middleware(middleware.ThrottlePerMinute(120).WithBucket("agent")).
		Post("/agent/v1/windows", serverwindows.Store).Limits(serverwindows.Limits)

	// curl sends a GET and most libraries a POST: a crontab may do either.
	route.Prefix("/ping/{token}").Where("token", routing.AlphaNumeric).
		Middleware(middleware.ThrottlePerMinute(600).WithBucket("ping")).
		Group(func(route *routing.Router) {
			getOrPost := []string{http.MethodGet, http.MethodPost}
			route.Match(getOrPost, "/", pings.Store)
			route.Match(getOrPost, "/start", pings.Start)
			route.Match(getOrPost, "/fail", pings.Fail)
		})
}
