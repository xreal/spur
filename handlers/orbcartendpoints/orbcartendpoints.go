// Package orbcartendpoints connects a site to OrbCart's order webhooks by
// the JWKS their signatures are checked against. Without one the site
// takes no OrbCart orders.
package orbcartendpoints

import (
	"context"
	"net/url"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/admin"
	"app/publicnet"
	"app/services"
)

const provider = "orbcart"

type endpointForm struct {
	JWKS *string `json:"jwks"`
}

// OrbCart's test environment serves its JWKS from localhost over http, so
// both schemes are allowed; a private host only where the install allows it.
func (f *endpointForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.JWKS, rule.Max(2048), rule.URLSchemes("https", "http"), reachableJWKS))
}

var reachableJWKS = rule.Func(func(ctx context.Context, field validation.Field) error {
	address, err := url.Parse(field.String())
	if err != nil || services.From(ctx).PrivateJWKS || publicnet.IsPublicHost(address.Hostname()) {
		return nil
	}

	return field.Fail("OrbCart's keys must come from an address on the public internet.")
})

// Update saves the JWKS URL, or disconnects OrbCart when it is cleared.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[endpointForm]()
	if err != nil {
		return web.Fail(err)
	}

	endpoints := db.Table("webhook_endpoints")
	site := admin.From(r).Site.ID
	if form.JWKS == nil {
		_, err = endpoints.WhereEq("site_id", site).WhereEq("provider", provider).Delete(r)
	} else {
		now := date.Now(r)
		_, err = endpoints.Upsert(r,
			[]db.Values{{"site_id": site, "provider": provider, "jwks_url": *form.JWKS, "created_at": now, "updated_at": now}},
			[]string{"site_id", "provider"},
			[]string{"jwks_url", "updated_at"},
		)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("status", "OrbCart connection saved.")
}
