package api

import (
	"context"

	"go.laravel.com/web"

	"app/handlers/admin"
	"app/models"
)

// Site is a site as the API names it: what every figure belongs to, the
// currency its money counts in and the zone its days start in.
type Site struct {
	ID       uint32     `json:"id"`
	Name     string     `json:"name"`
	Currency string     `json:"currency"`
	Timezone string     `json:"timezone"`
	Role     admin.Role `json:"role"`
}

// Sites lists the sites the key's user is a member of.
func Sites(r *web.Request) *web.Response {
	sites, err := ListSites(r, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}

	return JSON(map[string]any{"data": sites})
}

// ListSites lists the shops a user is a member of, with the role they hold there.
func ListSites(ctx context.Context, userID int64) ([]Site, error) {
	member, err := admin.MemberSites(ctx, userID)
	if err != nil {
		return nil, err
	}

	sites := make([]Site, len(member))
	for i, site := range member {
		sites[i] = siteOf(site)
	}

	return sites, nil
}

func siteOf(site admin.Site) Site {
	return Site{ID: site.ID, Name: site.Name, Currency: site.Currency, Timezone: site.Timezone, Role: site.Role}
}
