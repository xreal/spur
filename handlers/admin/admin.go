// Package admin resolves what every admin screen reports on: one of the
// signed-in member's sites and the period chosen for it.
package admin

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/analytics"
	"app/models"
)

// The period picker offers up to 90 days ending today at the latest; a
// period it could not have produced falls back to the last 30 completed
// days, the default.
const (
	defaultDays = 30
	MaxDays     = 90
)

type Site struct {
	ID             uint32 `json:"id"`
	Name           string `json:"name"`
	OrganizationID int64  `json:"-"`
	Currency       string `json:"currency"`
	Timezone       string `json:"-"`
	Role           Role   `json:"-"`
}

// Role is what a member may do on the sites of their organization.
type Role string

const (
	Admin  Role = "admin"
	Member Role = "member"
)

// Scope is the site a screen reports on and the period in the site's own
// days. Now is the request's time in the site's zone. Compare only says
// whether the screen shows earlier periods. Asked says that the link named
// the period, rather than leaving it to the screen. Member is who the
// screen is for; it is zero on a share link, which reads as nobody in
// particular.
type Scope struct {
	Site    Site
	Period  analytics.Period
	Asked   bool
	Today   date.Date
	Now     time.Time
	Compare bool
	Member  int64
}

// Manages reports whether the member decides where the site's alerts go
// and how the team's overview looks.
func (s Scope) Manages() bool {
	return s.Site.Role == Admin
}

// Shared reports whether a share link opened the screen rather than a
// member: it shows what the team shares and nothing of anyone's own.
func (s Scope) Shared() bool {
	return s.Member == 0
}

// LastDays is the n days up to now, today's hours so far included, for
// reports that always look back from the present.
func (s Scope) LastDays(n int) analytics.Period {
	return analytics.LastDays(s.Today, n).AsOf(s.Now)
}

type contextKey struct{}

// Authorize admits a member to the site that {site} names, or to their
// first one where the route names none. Any other site is a 404, so a
// stranger can't tell it from one that doesn't exist. It runs again on
// every partial reload, so a revoked membership stops deferred reads too.
// A member without any site starts by adding one.
type Authorize struct{}

func (Authorize) Handle(r *web.Request, next web.Next) *web.Response {
	member := models.CurrentUser(r).ID
	sites, err := MemberSites(r, member)
	if err != nil {
		return web.Fail(err)
	}
	if len(sites) == 0 && r.PathValue("site") == "" {
		return web.Redirect("/sites/create")
	}

	site, ok := chosenSite(r, sites)
	if !ok {
		return web.Abort(404)
	}

	scope, err := ScopeFor(r, site)
	if err != nil {
		return web.Fail(err)
	}
	scope.Member = member

	Share(r, scope, "/admin/"+strconv.FormatUint(uint64(site.ID), 10))
	inertia.Share(r, "sites", sites)
	inertia.Share(r, "views", inertia.Lazy(func(ctx context.Context) ([]View, error) {
		return savedViews(ctx, site, member, scope.Today)
	}))

	return next(With(r, scope))
}

// Share hands a screen the scope it reports on, and base, the URL its
// sibling screens live under.
func Share(r *web.Request, scope Scope, base string) {
	inertia.Share(r, "site", scope.Site)
	inertia.Share(r, "manages", scope.Manages())
	inertia.Share(r, "period", scope.Period)
	inertia.Share(r, "today", scope.Today)
	inertia.Share(r, "compare", scope.Compare)
	inertia.Share(r, "base", base)
}

// ScopeFor reads a screen's period and comparison from its link. A link
// is read leniently: a malformed or impossible period shows the default
// rather than failing the page.
func ScopeFor(r *web.Request, site Site) (Scope, error) {
	scope, err := ScopeOf(r, site, requestedPeriod(r))
	scope.Compare = comparing(r)

	return scope, err
}

// ScopeOf places a report on site in the site's own days as of now: the
// period asked for, or the last 30 completed days when it asks for none or
// for one the period picker could not have offered.
func ScopeOf(ctx context.Context, site Site, asked PeriodQuery) (Scope, error) {
	zone, err := time.LoadLocation(site.Timezone)
	if err != nil {
		return Scope{}, err
	}

	now := date.Now(ctx).In(zone)
	today := date.Of(now)
	period, ok := asked.Period(today)
	if !ok {
		period = analytics.LastDays(today.AddDays(-1), defaultDays)
	}

	return Scope{Site: site, Period: period.AsOf(now), Asked: ok, Today: today, Now: now, Compare: true}, nil
}

// With carries scope to the screen handlers, which read it with From.
func With(r *web.Request, scope Scope) *web.Request {
	return r.WithContext(context.WithValue(r.Context(), contextKey{}, scope))
}

// Manage lets only admins through; a member gets a 403, as they can see
// the screen the action belongs to.
type Manage struct{}

func (Manage) Handle(r *web.Request, next web.Next) *web.Response {
	if !From(r).Manages() {
		return web.Abort(403)
	}

	return next(r)
}

// From returns the scope Authorize, or a share link, admitted the request
// to. Calling it on a route without either is a programming error, not a
// missing site.
func From(ctx context.Context) Scope {
	scope, ok := ctx.Value(contextKey{}).(Scope)
	if !ok {
		panic("admin.From needs a request that passed admin.Authorize")
	}

	return scope
}

// View is a member's saved view as the screens link to it.
type View struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Href string `json:"href"`
}

func savedViews(ctx context.Context, site Site, userID int64, today date.Date) ([]View, error) {
	saved, err := model.Query[models.SavedView]().
		WhereEq("site_id", site.ID).
		WhereEq("user_id", userID).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	views := make([]View, len(saved))
	for i, view := range saved {
		views[i] = View{ID: view.ID, Name: view.Name, Href: view.Link(site.ID, today)}
	}

	return views, nil
}

// MemberSites lists the sites of the user's organizations, oldest first,
// with the user's role in each.
func MemberSites(ctx context.Context, userID int64) ([]Site, error) {
	return db.Table("sites").
		Join("organization_user", "organization_user.organization_id", "=", "sites.organization_id").
		WhereEq("organization_user.user_id", userID).
		Select("sites.id", "sites.name", "sites.organization_id", "sites.currency", "sites.timezone", "organization_user.role").
		OrderBy("sites.id").
		Get[Site](ctx)
}

// FindSite loads one site as the screens show it, with no role: whoever
// reads it this way is no member.
func FindSite(ctx context.Context, id int64) (Site, error) {
	return db.Table("sites").
		WhereEq("id", id).
		Select("id", "name", "currency", "timezone").
		First[Site](ctx)
}

func chosenSite(r *web.Request, sites []Site) (Site, bool) {
	if len(sites) == 0 {
		return Site{}, false
	}
	if r.PathValue("site") == "" {
		return sites[0], true
	}

	id, err := r.PathInt("site")
	if err != nil {
		return Site{}, false
	}

	return SiteIn(sites, id)
}

// SiteIn finds the site with id among sites.
func SiteIn(sites []Site, id int64) (Site, bool) {
	index := slices.IndexFunc(sites, func(s Site) bool { return int64(s.ID) == id })
	if index < 0 {
		return Site{}, false
	}

	return sites[index], true
}

// PeriodQuery is the period a link or an API client asks for, in the
// site's days. Asking for none means the default.
type PeriodQuery struct {
	From *date.Date `json:"from"`
	To   *date.Date `json:"to"`
}

// PeriodRule says which periods the picker offers, for clients that ask
// for another.
var PeriodRule = fmt.Sprintf("A period runs from a day to the same or a later one, ends today at the latest and spans at most %d days.", MaxDays)

// Asked reports whether the query names any day at all.
func (q PeriodQuery) Asked() bool {
	return q.From != nil || q.To != nil
}

// Period is the period q asks for, if the picker could have offered it on
// today.
func (q PeriodQuery) Period(today date.Date) (analytics.Period, bool) {
	if q.From == nil || q.To == nil {
		return analytics.Period{}, false
	}

	period := analytics.Period{From: *q.From, To: *q.To}
	if period.From.After(period.To) || period.To.After(today) || period.Days() > MaxDays {
		return analytics.Period{}, false
	}

	return period, true
}

func requestedPeriod(r *web.Request) PeriodQuery {
	query, err := r.Query[PeriodQuery]()
	if err != nil {
		return PeriodQuery{}
	}

	return query
}

type compareQuery struct {
	Compare string `json:"compare"`
}

// The comparison is on unless the link turns it off; a malformed period
// in the same link doesn't take that choice with it.
func comparing(r *web.Request) bool {
	query, err := r.Query[compareQuery]()

	return err != nil || query.Compare != "off"
}
