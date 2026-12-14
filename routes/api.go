package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/api"
)

// API is the public, read-only API for scripts and other tools, never for
// the app's own screens. Every request carries an API key.
func API(route *routing.Router, cfg *config.Config) {
	route.Prefix("/v1").Middleware(auth.Via(api.User), api.Throttle{}).Group(func(route *routing.Router) {
		route.Get("/sites", api.Sites)
		route.Get("/metrics", api.Metrics)
		route.Prefix("/sites/{site}").Where("site", routing.Number).Group(func(route *routing.Router) {
			for _, report := range api.Reports {
				route.Get("/"+report.Name, report.Serve)
			}
			route.Put("/datasets/{dataset}", api.ImportDataset)
			route.Delete("/datasets/{dataset}", api.ClearDataset)
		})
	})
}
