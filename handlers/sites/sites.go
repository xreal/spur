// Package sites lets an admin add a shop to their organization. The new
// site gets its public key here and opens on its connection page, where
// the tracker snippet waits to be copied.
package sites

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/admin"
	"app/models"
)

// Details are what a merchant says about their shop, when adding it and
// on its settings.
type Details struct {
	Name          string             `json:"name"`
	Domain        string             `json:"domain"`
	Currency      string             `json:"currency" transform:"uppercase"`
	Timezone      string             `json:"timezone"`
	ConsentMode   models.ConsentMode `json:"consent_mode"`
	RetentionDays int                `json:"retention_days"`
	Environment   string             `json:"environment" transform:"lowercase"`
}

// Rules check the domain as the ingest will match it, so "www.shop.com"
// and "shop.com" are taken by the same site; the site being edited may
// keep its own.
func (f *Details) Rules(r *web.Request) (validation.Rules, error) {
	editing, _ := r.PathInt("site")

	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Domain, rule.Required, rule.Max(255), rule.Bail, freeDomain(editing)),
		rule.Field(&f.Currency, rule.Required, rule.In(models.Currencies...)),
		rule.Field(&f.Timezone, rule.Required, rule.Max(64), rule.Bail, zone),
		rule.Field(&f.ConsentMode, rule.Required, rule.In(models.Cookieless, models.ConsentRequired, models.FullRecognition)),
		rule.Field(&f.RetentionDays, rule.Required, rule.Between(models.MinRetentionDays, models.MaxRetentionDays)),
		rule.Field(&f.Environment, rule.Required, rule.Max(64), rule.Regex(`^[a-z0-9][a-z0-9_-]*$`)),
	), nil
}

// Fill copies the details onto a site; Rules already made sure the domain
// reduces to a host.
func (f Details) Fill(site *models.Site) {
	site.Name = f.Name
	site.Domain, _ = models.SiteDomain(f.Domain)
	site.Currency = f.Currency
	site.Timezone = f.Timezone
	site.ConsentMode = f.ConsentMode
	site.RetentionDays = f.RetentionDays
	site.Environment = f.Environment
}

// Options are the choices the site form offers.
func Options() inertia.Props {
	return inertia.Props{
		"currencies": models.Currencies,
		"retention":  map[string]int{"min": models.MinRetentionDays, "max": models.MaxRetentionDays},
	}
}

func freeDomain(editing int64) validation.Rule {
	return rule.Func(func(ctx context.Context, field validation.Field) error {
		host, ok := models.SiteDomain(field.String())
		if !ok {
			return field.Fail("Enter the shop's domain, such as shop.com.")
		}
		taken, err := db.Table("sites").WhereEq("domain", host).WhereNe("id", editing).Exists(ctx)
		if err != nil {
			return err
		}
		if taken {
			return field.Fail("Another site already counts " + host + ".")
		}

		return nil
	})
}

var zone = rule.Func(func(_ context.Context, field validation.Field) error {
	name := field.String()
	if _, err := time.LoadLocation(name); err != nil || name == "Local" {
		return field.Fail("Choose a time zone such as Europe/Berlin.")
	}

	return nil
})

// Organization is a team the member may add a site to.
type Organization struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Create asks for the new site's details. Only admins add sites; anyone
// else learns who can.
func Create(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	organizations, err := administered(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	onTeam, err := db.Table("organization_user").WhereEq("user_id", user.ID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}

	sites, err := admin.MemberSites(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	props := Options()
	props["organizations"] = organizations
	props["onTeam"] = onTeam
	props["hasSites"] = len(sites) > 0

	return inertia.Render("SiteCreate", props)
}

// Store adds a site to the organization in the URL, which the member must
// administer; any other is a 404, as for sites.
func Store(r *web.Request) *web.Response {
	organization, err := r.PathInt("organization")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	admits, err := administers(r, models.CurrentUser(r).ID, organization)
	if err != nil {
		return web.Fail(err)
	}
	if !admits {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[Details]()
	if err != nil {
		return web.Fail(err)
	}

	site := models.Site{OrganizationID: organization, PublicKey: models.NewPublicKey()}
	form.Fill(&site)
	if err := model.Create(r, &site); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(fmt.Sprintf("/admin/%d/connect", site.ID))
}

func administered(ctx context.Context, userID int64) ([]Organization, error) {
	return db.Table("organizations").
		Join("organization_user", "organization_user.organization_id", "=", "organizations.id").
		WhereEq("organization_user.user_id", userID).
		WhereEq("organization_user.role", admin.Admin).
		Select("organizations.id", "organizations.name").
		OrderBy("organizations.name").
		Get[Organization](ctx)
}

func administers(ctx context.Context, userID, organizationID int64) (bool, error) {
	return db.Table("organization_user").
		WhereEq("user_id", userID).
		WhereEq("organization_id", organizationID).
		WhereEq("role", admin.Admin).
		Exists(ctx)
}
