package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/head"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/account"
	"app/handlers/acquisition"
	"app/handlers/admin"
	"app/handlers/alertchannels"
	"app/handlers/alerts"
	"app/handlers/apikeys"
	"app/handlers/audience"
	"app/handlers/boards"
	"app/handlers/connection"
	"app/handlers/content"
	"app/handlers/customers"
	"app/handlers/datasetimports"
	"app/handlers/datasets"
	"app/handlers/eventunits"
	"app/handlers/favicons"
	"app/handlers/health"
	"app/handlers/heartbeats"
	"app/handlers/home"
	"app/handlers/invitationacceptances"
	"app/handlers/invitationresends"
	"app/handlers/invitations"
	"app/handlers/landing"
	"app/handlers/layouts"
	"app/handlers/live"
	"app/handlers/members"
	"app/handlers/monitors"
	"app/handlers/orbcartendpoints"
	"app/handlers/passwords"
	"app/handlers/pausedmonitors"
	"app/handlers/products"
	"app/handlers/sales"
	"app/handlers/savedviews"
	"app/handlers/servers"
	"app/handlers/sessions"
	"app/handlers/settings"
	"app/handlers/setup"
	"app/handlers/shared"
	"app/handlers/sharelinks"
	"app/handlers/silences"
	"app/handlers/sites"
	"app/handlers/teamlayouts"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", landing.Show)
	route.Inertia("/demo", "Workspace").Middleware(landing.Only{})
	route.Get("/admin", home.Show).Middleware(auth.Authenticate{}, admin.Authorize{}).Name("dashboard")

	route.Prefix("/setup").Middleware(setup.FirstRun{}).Group(func(route *routing.Router) {
		route.Get("/", setup.Show)
		route.Post("/", setup.Store).Middleware(middleware.ThrottlePerMinute(5).WithBucket("setup"))
	})

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)
		route.Get("/two-factor-challenge", sessions.ShowChallenge).Name("two-factor.login")
		route.Post("/two-factor-challenge", sessions.PassChallenge)
		route.Get("/forgot-password", passwords.Request)
		route.Post("/forgot-password", passwords.Email)
		route.Get("/reset-password/{token}", passwords.Edit).Name("password.reset")
		route.Post("/reset-password", passwords.Update)
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Post("/logout", sessions.Destroy)
		route.Prefix("/account").Group(func(route *routing.Router) {
			route.Get("/", account.Show)
			route.Put("/profile", account.UpdateProfile)
			route.Put("/password", account.UpdatePassword)
			route.Delete("/sessions", account.SignOutOtherDevices)
			route.Post("/two-factor", account.StartTwoFactor)
			route.Post("/two-factor/confirm", account.ConfirmTwoFactor)
			route.Post("/two-factor/recovery-codes", account.RegenerateRecoveryCodes)
			route.Delete("/two-factor", account.DisableTwoFactor)
			route.Get("/api-keys", apikeys.Index).Name("api-keys")
			route.Post("/api-keys", apikeys.Store)
			route.Delete("/api-keys/{key}", apikeys.Destroy).Where("key", routing.Number)
		})
		route.Get("/sites/create", sites.Create)
		route.Post("/organizations/{organization}/sites", sites.Store).Where("organization", routing.Number)
	})

	// An invitation's link is its own permission: guests open it to create
	// their account, so only its signature is checked here.
	route.Prefix("/invitations/{invitation}").Where("invitation", routing.Number).
		Middleware(middleware.ValidateSignature{}).
		Group(func(route *routing.Router) {
			route.Get("/", invitations.Show).Name("invitations.show")
			route.Post("/", invitationacceptances.Store).
				Middleware(middleware.ThrottlePerMinute(10).WithBucket("invitations"))
		})

	// A share link is its own permission: no sign-in, read only, one site.
	// Other sites may frame it, and search engines are asked to stay out.
	route.Prefix("/share/{token}").Where("token", routing.AlphaNumeric).
		WithHead(head.Head{Robots: "noindex, nofollow"}).
		Without(middleware.SecurityHeaders{}).
		Middleware(web.MiddlewareFunc(shared.Headers)).
		Group(func(route *routing.Router) {
			route.Get("/{screen?}", shared.Show).Where("screen", routing.In(shared.Paths()...)).
				Middleware(middleware.ThrottlePerMinute(120).WithBucket("share"), shared.Authorize{})
			route.Get("/favicons/{host}", favicons.Show).
				Middleware(middleware.ThrottlePerMinute(600).WithBucket("share-favicons"), shared.Live{})
		})

	// Links from alert emails work without signing in; their signature is the permission.
	route.Prefix("/alerts/{alert}/silence/{silence}").
		Where("alert", routing.Number).Where("silence", routing.In(actions.SilenceKeys()...)).
		Middleware(middleware.ValidateSignature{}).
		Group(func(route *routing.Router) {
			route.Get("/", silences.Show).Name("alerts.silence")
			route.Post("/", silences.Confirm)
		})

	route.Prefix("/admin/{site}").Where("site", routing.Number).
		Middleware(auth.Authenticate{}, admin.Authorize{}).
		Group(func(route *routing.Router) {
			route.Get("/", home.Show)
			route.Put("/layout", layouts.Update)
			route.Delete("/layout", layouts.Destroy)
			route.Put("/team-layout", teamlayouts.Update).Middleware(admin.Manage{})
			route.Post("/views", savedviews.Store)
			route.Delete("/views/{view}", savedviews.Destroy).Where("view", routing.Number)
			route.Get("/live", live.Index)
			route.Get("/favicons/{host}", favicons.Show)
			route.Get("/products", products.Index)
			route.Get("/sales", sales.Index)
			route.Get("/customers", customers.Index)
			route.Get("/acquisition", acquisition.Index)
			route.Get("/pages", content.Index)
			route.Get("/audience", audience.Index)
			route.Get("/health", health.Index)
			route.Get("/servers", servers.Index)
			route.Get("/alerts", alerts.Index)
			route.Post("/alerts/{alert}/silence", silences.Store).Where("alert", routing.Number)
			route.Delete("/alerts/{alert}/silence", silences.Destroy).Where("alert", routing.Number)
			route.Get("/boards", boards.Index)
			route.Get("/boards/{board}", boards.Show).Where("board", routing.Number)
			route.Get("/data", datasets.Index)
			route.Middleware(admin.Manage{}).Group(func(route *routing.Router) {
				route.Post("/data/{dataset}/imports", datasetimports.Store).Where("dataset", routing.In(datasets.Names()...))
				route.Delete("/data/{dataset}", datasets.Destroy).Where("dataset", routing.In(datasets.Names()...))
				route.Post("/boards", boards.Store)
				route.Put("/boards/{board}", boards.Update).Where("board", routing.Number)
				route.Delete("/boards/{board}", boards.Destroy).Where("board", routing.Number)
				route.Put("/event-units", eventunits.Update)
				route.Get("/sharing", sharelinks.Index)
				route.Post("/share-links", sharelinks.Store)
				route.Delete("/share-links/{link}", sharelinks.Destroy).Where("link", routing.Number)
				route.Post("/servers", servers.Store)
				route.Delete("/servers/{server}", servers.Destroy).Where("server", routing.Number)
				route.Post("/alert-channels", alertchannels.Store)
				route.Put("/alert-channels/{channel}", alertchannels.Update).Where("channel", routing.Number)
				route.Delete("/alert-channels/{channel}", alertchannels.Destroy).Where("channel", routing.Number)
				route.Post("/alert-channels/{channel}/test", alertchannels.Test).Where("channel", routing.Number)
			})
			route.Post("/monitors", monitors.Store)
			route.Put("/monitors/{monitor}", monitors.Update).Where("monitor", routing.Number)
			route.Delete("/monitors/{monitor}", monitors.Destroy).Where("monitor", routing.Number)
			route.Post("/monitors/{monitor}/pause", pausedmonitors.Store).Where("monitor", routing.Number)
			route.Delete("/monitors/{monitor}/pause", pausedmonitors.Destroy).Where("monitor", routing.Number)
			route.Post("/heartbeats", heartbeats.Store)
			route.Put("/heartbeats/{heartbeat}", heartbeats.Update).Where("heartbeat", routing.Number)
			route.Delete("/heartbeats/{heartbeat}", heartbeats.Destroy).Where("heartbeat", routing.Number)
			route.Get("/settings", settings.Show)
			route.Get("/connect", connection.Show)
			route.Get("/team", members.Index)
			route.Middleware(admin.Manage{}).Group(func(route *routing.Router) {
				route.Put("/settings", settings.Update)
				route.Put("/orbcart", orbcartendpoints.Update)
				route.Put("/members/{member}", members.Update).Where("member", routing.Number)
				route.Delete("/members/{member}", members.Destroy).Where("member", routing.Number)
				route.Post("/invitations", invitations.Store)
				route.Delete("/invitations/{invitation}", invitations.Destroy).Where("invitation", routing.Number)
				route.Post("/invitations/{invitation}/resend", invitationresends.Store).Where("invitation", routing.Number)
			})
		})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
