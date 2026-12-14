// Package favicons serves the icons of the sites that send a shop its
// visits to the screens that list them, from the app's own disk.
package favicons

import (
	"errors"
	"log/slog"
	"net/http"

	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/favicon"
	"app/services"
)

// Show answers with {host}'s icon, or a 404 for a host without one, which
// the screen replaces with the host's initial. Browsers keep either answer
// for a while; a failed fetch only briefly, so the next page view retries.
func Show(r *web.Request) *web.Response {
	host, ok := favicon.Host(r.PathValue("host"))
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	icon, err := services.From(r).Favicons.Find(r, host)
	if errors.Is(err, favicon.ErrNone) {
		return web.Abort(http.StatusNotFound).WithHeader("Cache-Control", "private, max-age=86400")
	}
	if errors.Is(err, favicon.ErrUnavailable) {
		slog.WarnContext(r, "favicon fetch failed", "host", host, "err", err)

		return web.Abort(http.StatusBadGateway).WithHeader("Cache-Control", "no-store")
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.DiskFile(storage.From(r), icon.Path).
		WithHeader("Content-Type", icon.Type).
		WithHeader("Cache-Control", "private, max-age=604800")
}
