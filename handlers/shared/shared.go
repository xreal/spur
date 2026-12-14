// Package shared opens the screens a share link names to anyone holding
// it: the same pages members see, read only, for that one site.
package shared

import (
	"cmp"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/handlers/acquisition"
	"app/handlers/admin"
	"app/handlers/audience"
	"app/handlers/content"
	"app/handlers/customers"
	"app/handlers/home"
	"app/handlers/products"
	"app/handlers/sales"
	"app/models"
)

// screens are the handlers behind models.ShareableScreens. Each reads
// only admin.From, which Authorize fills from the link.
var screens = map[models.Screen]web.Handler{
	models.OverviewScreen:    home.Show,
	models.AcquisitionScreen: acquisition.Index,
	models.PagesScreen:       content.Index,
	models.AudienceScreen:    audience.Index,
	models.ProductsScreen:    products.Index,
	models.SalesScreen:       sales.Index,
	models.CustomersScreen:   customers.Index,
}

// Show renders the screen {screen} names, the overview without one.
func Show(r *web.Request) *web.Response {
	return screens[screen(r)](r)
}

// Authorize admits whoever holds a live link to the screens it shares. An
// unknown, revoked or expired token, or a screen the link leaves out, is a
// 404 like any page that doesn't exist. A signed-in member sees what the
// link shows too, never their own arrangement or views.
type Authorize struct{}

func (Authorize) Handle(r *web.Request, next web.Next) *web.Response {
	link, refused := liveLink(r)
	if refused != nil {
		return refused
	}
	if !link.Shares(screen(r)) {
		return web.Abort(404)
	}

	site, err := admin.FindSite(r, link.SiteID)
	if err != nil {
		return web.Fail(err)
	}
	scope, err := admin.ScopeFor(r, site)
	if err != nil {
		return web.Fail(err)
	}

	admin.Share(r, scope, "/share/"+link.Token)
	inertia.Share(r, "sites", []admin.Site{site})
	inertia.Share(r, "views", []admin.View{})
	inertia.Share(r, "shared", paths(link.Screens.V))

	return next(admin.With(r, scope))
}

// Live admits whoever holds a live link, whichever screens it shares, to
// what those screens load beside their page, such as the icons of the
// sites that refer visitors.
type Live struct{}

func (Live) Handle(r *web.Request, next web.Next) *web.Response {
	if _, refused := liveLink(r); refused != nil {
		return refused
	}

	return next(r)
}

// liveLink finds the link {token} names, refusing an unknown, revoked or
// expired one.
func liveLink(r *web.Request) (models.ShareLink, *web.Response) {
	link, err := model.Query[models.ShareLink]().WhereEq("token", r.PathValue("token")).First(r)
	if err != nil {
		return link, web.Fail(err)
	}
	if link.Expired(date.Now(r)) {
		return link, web.Abort(404)
	}

	return link, nil
}

func screen(r *web.Request) models.Screen {
	return cmp.Or(models.Screen(r.PathValue("screen")), models.OverviewScreen)
}

// Headers asks search engines to leave a shared screen out, on top of the
// page's robots meta tag, and keeps browsers from sniffing its type. It
// sends no X-Frame-Options: a shared screen may be framed anywhere.
func Headers(r *web.Request, next web.Next) *web.Response {
	return next(r).
		WithHeader("X-Robots-Tag", "noindex, nofollow").
		WithHeader("X-Content-Type-Options", "nosniff")
}

// Paths are the {screen} segments a share route takes; the overview has
// none.
func Paths() []string {
	var paths []string
	for _, screen := range models.ShareableScreens {
		if screen != models.OverviewScreen {
			paths = append(paths, screen.Path())
		}
	}

	return paths
}

func paths(screens []models.Screen) []string {
	paths := make([]string, len(screens))
	for i, screen := range screens {
		paths[i] = screen.Path()
	}

	return paths
}
