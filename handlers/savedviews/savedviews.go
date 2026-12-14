// Package savedviews keeps a member's shortcuts to the screens of a site
// as they filtered them.
package savedviews

import (
	"fmt"
	"net/url"
	"regexp"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/admin"
	"app/models"
)

// MaxViews keeps the views menu a short list rather than a second navigation.
const MaxViews = 20

// The paths of the screens below /admin/{site}, the overview's being empty,
// and of the site's boards.
var screens = regexp.MustCompile(`^(|live|products|sales|customers|acquisition|pages|audience|health|boards(/[0-9]{1,18})?)$`)

// SavedViewForm names a screen, its filters as a query string and its
// period: Days for one that moves with the calendar (0 is today), From and
// To for fixed days, neither for the screen's default.
type SavedViewForm struct {
	Name  string     `json:"name"`
	Path  string     `json:"path"`
	Query string     `json:"query"`
	Days  *int       `json:"days"`
	From  *date.Date `json:"from"`
	To    *date.Date `json:"to"`
}

func (f *SavedViewForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(64)),
		rule.Field(&f.Path, rule.Regex(screens.String())),
		rule.Field(&f.Query, rule.Max(1024)),
		rule.Field(&f.Days, rule.Between(0, admin.MaxDays)),
		rule.Field(&f.From, rule.When(f.To != nil, rule.Required)),
		rule.Field(&f.To, rule.When(f.From != nil, rule.Required)),
	)
}

// Store saves the screen as the member sees it now.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[SavedViewForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.From != nil && (form.From.After(*form.To) || form.From.DaysUntil(*form.To) >= admin.MaxDays) {
		return web.Invalid("to", fmt.Sprintf("A view covers at most %d days.", admin.MaxDays))
	}
	filters, err := url.ParseQuery(form.Query)
	if err != nil {
		return web.Invalid("query", "The filters could not be read.")
	}

	site, user := admin.From(r).Site, models.CurrentUser(r)
	saved, err := views(site, user).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if saved >= MaxViews {
		return web.Invalid("name", fmt.Sprintf("Keep at most %d views; delete one first.", MaxViews))
	}

	filters.Del("from")
	filters.Del("to")
	view := models.SavedView{
		SiteID:     int64(site.ID),
		UserID:     user.ID,
		Name:       form.Name,
		Path:       form.Path,
		Query:      filters.Encode(),
		PeriodDays: form.Days,
	}
	if form.Days == nil {
		view.PeriodFrom, view.PeriodTo = form.From, form.To
	}
	if err := model.Create(r, &view); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Destroy deletes one of the member's own views; any other is a 404.
func Destroy(r *web.Request) *web.Response {
	view, err := views(admin.From(r).Site, models.CurrentUser(r)).FromRoute(r, "view")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &view); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func views(site admin.Site, user *models.User) *model.Builder[models.SavedView] {
	return model.Query[models.SavedView]().WhereEq("site_id", site.ID).WhereEq("user_id", user.ID)
}
