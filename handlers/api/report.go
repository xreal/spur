// Package api owns the public, read-only API: the REST endpoints under
// /api/v1 and the reads the MCP tools call. Both go through Report, so a
// script and an assistant always get the same figures for the same ask.
package api

import (
	"context"
	"net/http"
	"time"

	"go.laravel.com/web"

	"app/analytics"
	"app/handlers/admin"
	"app/models"
)

// Report is one read of a site. REST serves it at /api/v1/sites/{site}/
// followed by Name, MCP as the tool Tool; both resolve the site and period
// the same way and hand Read the rest of the ask as Input.
type Report struct {
	Name        string
	Tool        string
	Description string
	Params      []Param
	// Now marks a report on the present moment, which takes no period.
	Now  bool
	Read func(ctx context.Context, scope admin.Scope, in Input) (any, error)
}

// Param is an input a report takes besides the site and period, as the
// MCP tool schema and the README describe it.
type Param struct {
	Name        string
	Type        string // a JSON Schema type: string, integer or boolean
	Description string
	Enum        []string
}

// Answer is every report's envelope: the site it read, the period in the
// site's days or the moment it read, and the figures. Money is in minor
// units of Site.Currency throughout.
type Answer struct {
	Site   Site              `json:"site"`
	Period *analytics.Period `json:"period,omitempty"`
	Now    *time.Time        `json:"now,omitempty"`
	Data   any               `json:"data"`
}

// ErrNoSite answers for a site the key's user is no member of, so it can't
// be told from one that doesn't exist.
var ErrNoSite = web.Errorf(http.StatusNotFound, "No such site.")

// Serve answers the report over REST, for the site {site} names.
func (rep Report) Serve(r *web.Request) *web.Response {
	var period admin.PeriodQuery
	if !rep.Now {
		asked, err := r.Query[admin.PeriodQuery]()
		if err != nil {
			return web.Fail(err)
		}
		period = asked
	}
	site, err := r.PathInt("site")
	if err != nil {
		return web.Fail(ErrNoSite)
	}

	answer, err := rep.Answer(r, models.CurrentUser(r).ID, site, period, InputOf(r.URL.Query()))
	if err != nil {
		return web.Fail(err)
	}

	return JSON(answer)
}

// Answer reads the report on one of the user's sites.
func (rep Report) Answer(ctx context.Context, userID, siteID int64, period admin.PeriodQuery, in Input) (Answer, error) {
	if rep.Now {
		period = admin.PeriodQuery{}
	}
	scope, err := ScopeFor(ctx, userID, siteID, period)
	if err != nil {
		return Answer{}, err
	}

	data, err := rep.Read(ctx, scope, in)
	if err != nil {
		return Answer{}, err
	}

	answer := Answer{Site: siteOf(scope.Site), Data: data}
	if rep.Now {
		answer.Now = &scope.Now
	} else {
		answer.Period = &scope.Period
	}

	return answer, nil
}

// ScopeFor scopes a read to one of the user's sites. Unlike a screen's
// link, a period the picker could not have offered is an error here: a
// client that asked for a year should hear so, not get 30 days.
func ScopeFor(ctx context.Context, userID, siteID int64, period admin.PeriodQuery) (admin.Scope, error) {
	sites, err := admin.MemberSites(ctx, userID)
	if err != nil {
		return admin.Scope{}, err
	}
	site, ok := admin.SiteIn(sites, siteID)
	if !ok {
		return admin.Scope{}, ErrNoSite
	}

	scope, err := admin.ScopeOf(ctx, site, period)
	if err != nil {
		return admin.Scope{}, err
	}
	if _, ok := period.Period(scope.Today); period.Asked() && !ok {
		return admin.Scope{}, Invalid("from", admin.PeriodRule)
	}
	scope.Member = userID

	return scope, nil
}

// Reports are the reads of a site, in the order the docs and tools list
// them. Routes and MCP tools are made from this list alone.
var Reports = []Report{Summary, Sources, Pages, Searches, Events, Audience, Products, Sales, Live, Metric}
