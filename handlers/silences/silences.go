// Package silences quiets an alert for a while: from the signed links of
// its email, without signing in, or from the alerts screen.
package silences

import (
	"errors"
	"net/http"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/admin"
	"app/models"
)

// Show asks once before a link from an email silences its alert. Mail
// scanners open every link of a message, so opening one never acts.
func Show(r *web.Request) *web.Response {
	silence, known := actions.SilenceFor(r.PathValue("silence"))
	if !known {
		return web.Abort(http.StatusNotFound)
	}
	alert, site, err := linked(r)
	if err != nil {
		return web.Fail(err)
	}
	headline, detail := actions.DescribeAlert(alert, site.Name, site.zone)
	now := date.Now(r)

	props := inertia.Props{
		"site":     site.Name,
		"headline": headline,
		"detail":   detail,
		"silence":  silence,
		"until":    when(now.Add(silence.For), site.zone),
		"over":     alert.ResolvedAt != nil,
	}
	if alert.ResolvedAt == nil && alert.Silenced(now) {
		props["silencedUntil"] = when(*alert.SilencedUntil, site.zone)
	}

	return inertia.Render("Silence", props)
}

// Confirm silences the alert of a signed link and shows the page again.
func Confirm(r *web.Request) *web.Response {
	silence, known := actions.SilenceFor(r.PathValue("silence"))
	if !known {
		return web.Abort(http.StatusNotFound)
	}
	alert, _, err := linked(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.SilenceAlert(r, alert.ID, silence); err != nil && !errors.Is(err, actions.ErrAlertOver) {
		return web.Fail(err)
	}

	return web.Redirect(r.FullURL())
}

type silenceForm struct {
	Silence string `json:"silence"`
}

func (f *silenceForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Silence, rule.Required, rule.In(actions.SilenceKeys()...)))
}

// Store silences an alert of the site from the alerts screen. Every member
// may: silencing changes when the team hears, not where.
func Store(r *web.Request) *web.Response {
	alert, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[silenceForm]()
	if err != nil {
		return web.Fail(err)
	}
	silence, _ := actions.SilenceFor(form.Silence)

	return settled(actions.SilenceAlert(r, alert.ID, silence))
}

func Destroy(r *web.Request) *web.Response {
	alert, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	return settled(actions.ResumeAlert(r, alert.ID))
}

func settled(err error) *web.Response {
	if errors.Is(err, actions.ErrAlertOver) {
		return web.Invalid("silence", "This alert is already over.")
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func find(r *web.Request) (models.Alert, error) {
	return model.Query[models.Alert]().WhereEq("site_id", admin.From(r).Site.ID).FromRoute(r, "alert")
}

type site struct {
	Name     string `db:"name"`
	Timezone string `db:"timezone"`
	zone     *time.Location
}

func linked(r *web.Request) (models.Alert, site, error) {
	alert, err := model.Query[models.Alert]().FromRoute(r, "alert")
	if err != nil {
		return models.Alert{}, site{}, err
	}
	shop, err := db.Table("sites").WhereEq("id", alert.SiteID).Select("name", "timezone").First[site](r)
	if err != nil {
		return models.Alert{}, site{}, err
	}
	shop.zone, err = time.LoadLocation(shop.Timezone)

	return alert, shop, err
}

func when(at time.Time, zone *time.Location) string {
	return at.In(zone).Format("Mon, 2 Jan 15:04 MST")
}
