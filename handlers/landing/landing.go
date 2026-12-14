// Package landing presents the product on the one host that markets it:
// the landing page and the demo. A merchant's own installation has
// neither, so its root opens the dashboard.
package landing

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/pkg/brand"
	"app/services"
)

func Show(r *web.Request) *web.Response {
	if !services.From(r).Landing {
		return web.RedirectRoute("dashboard")
	}

	return inertia.Render("Landing", inertia.Props{"repository": brand.Repository})
}

// Only lets a request through on the host that presents the product.
type Only struct{}

func (Only) Handle(r *web.Request, next web.Next) *web.Response {
	if !services.From(r).Landing {
		return web.Abort(http.StatusNotFound)
	}

	return next(r)
}
