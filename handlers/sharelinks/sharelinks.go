// Package sharelinks lets an admin open some screens of a site to people
// outside the team, read only, and take that back.
package sharelinks

import (
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/admin"
	"app/models"
)

// MaxLinks keeps the links of a site a list an admin can still review.
const MaxLinks = 20

// Lifetimes are the days a new link may live; 0 keeps it until revoked.
var Lifetimes = []int{0, 7, 30, 90, 365}

// Link is a share link as the screen lists it, with the address to copy.
type Link struct {
	ID        int64           `json:"id"`
	URL       string          `json:"url"`
	Screens   []models.Screen `json:"screens"`
	ExpiresAt *time.Time      `json:"expiresAt"`
	CreatedAt time.Time       `json:"createdAt"`
}

type LinkForm struct {
	Screens []models.Screen `json:"screens"`
	Days    int             `json:"days"`
}

func (f *LinkForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Screens, rule.Required, rule.Distinct, rule.Each(rule.In(models.ShareableScreens...))),
		rule.Field(&f.Days, rule.In(Lifetimes...)),
	)
}

func Index(r *web.Request) *web.Response {
	site := admin.From(r).Site
	stored, err := links(site).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	listed := make([]Link, len(stored))
	for i, link := range stored {
		listed[i] = Link{
			ID:        link.ID,
			URL:       urls.To(r, "/share/"+link.Token),
			Screens:   link.Screens.V,
			ExpiresAt: link.ExpiresAt,
			CreatedAt: link.CreatedAt,
		}
	}

	return inertia.Render("Sharing", inertia.Props{
		"links":     listed,
		"screens":   models.ShareableScreens,
		"lifetimes": Lifetimes,
		"maxLinks":  MaxLinks,
	})
}

// Store makes a link to the screens chosen, open until revoked or for the
// days chosen.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[LinkForm]()
	if err != nil {
		return web.Fail(err)
	}

	site := admin.From(r).Site
	count, err := links(site).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if count >= MaxLinks {
		return web.Invalid("screens", fmt.Sprintf("A site has at most %d share links; revoke one first.", MaxLinks))
	}

	link := models.ShareLink{
		SiteID:    int64(site.ID),
		Token:     models.NewShareToken(),
		Screens:   db.NewJSON(form.Screens),
		CreatedBy: &models.CurrentUser(r).ID,
	}
	if form.Days > 0 {
		link.ExpiresAt = new(date.Now(r).AddDate(0, 0, form.Days))
	}
	if err := model.Create(r, &link); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Destroy revokes a link: whoever holds it gets a 404 from then on.
func Destroy(r *web.Request) *web.Response {
	link, err := links(admin.From(r).Site).FromRoute(r, "link")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &link); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func links(site admin.Site) *model.Builder[models.ShareLink] {
	return model.Query[models.ShareLink]().WhereEq("site_id", site.ID)
}
