package feature_test

import (
	"net/url"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/services"
	"app/tests"
)


func TestAnAdminSharesChosenScreensAndRevokesTheLink(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	admin, _ := memberOfSecondSite(t, client)

	admin.From("/admin/2/sharing").Post("/admin/2/share-links", url.Values{"screens[]": {"overview", "sales"}, "days": {"7"}}).AssertOK().
		AssertInertia("Sharing").
		AssertProp("links.0.screens", []string{"overview", "sales"})
	link, err := model.Query[models.ShareLink]().WhereEq("site_id", 2).First(client.Context())
	must(t, err)
	if link.ExpiresAt == nil || link.ExpiresAt.Sub(client.Now()) < 6*24*time.Hour {
		t.Fatalf("a 7-day link expires at %v", link.ExpiresAt)
	}
	share := "/share/" + link.Token

	client.Get(share).AssertOK().AssertInertia("Home").
		AssertProp("site", map[string]any{"id": 2, "name": "Mine", "currency": "CHF"}).
		AssertProp("base", share).
		AssertProp("shared", []string{"", "sales"}).
		AssertProp("manages", false).
		AssertProp("views", []any{}).
		AssertProp("monitors", []any{}).
		AssertPropMissing("live").
		AssertPropMissing("mobileVitals").
		AssertHeader("X-Robots-Tag", "noindex, nofollow").
		AssertHeaderMissing("X-Frame-Options").
		AssertMeta("robots", "noindex, nofollow")
	client.Get(share + "/sales?from=2026-12-01&to=2026-12-07").AssertOK().AssertInertia("Sales").
		AssertProp("period", map[string]any{"from": "2026-12-01", "to": "2026-12-07"}).
		LoadDeferredGroups("pulse").AssertProp("pulse.currency", "CHF")
	client.Get(share + "/acquisition").AssertNotFound()
	client.Get(share + "/live").AssertNotFound()
	client.Get(share + "/health").AssertNotFound()

	admin.From("/admin/2/sharing").Delete("/admin/2/share-links/" + strconv.FormatInt(link.ID, 10)).AssertOK()
	client.Get(share).AssertNotFound()
	client.Get(share + "/sales").AssertNotFound()
}

func TestASharedScreenOffersNoWayToWrite(t *testing.T) {
	client := tests.New(t)
	admin, _ := memberOfSecondSite(t, client)
	link := models.ShareLink{SiteID: 2, Token: models.NewShareToken(), Screens: db.NewJSON(models.ShareableScreens)}
	must(t, model.Create(client.Context(), &link))
	share := "/share/" + link.Token

	client.Get("/admin/2").AssertRedirect("/login")
	for _, write := range []*webtest.Response{
		client.PutJSON(share+"/layout", map[string]any{"widgets": []any{}}),
		client.PostJSON(share+"/views", map[string]any{"name": "Mine"}),
		client.PostJSON(share, map[string]any{}),
		client.DeleteJSON(share, nil),
	} {
		if write.Status != 404 && write.Status != 405 {
			t.Fatalf("a write to a share link answered %d", write.Status)
		}
	}

	// A member opening the link sees what the link shows, not their own arrangement.
	admin.Get(share).AssertOK().AssertProp("board.source", "default").AssertProp("monitors", []any{})
}

func TestAnExpiredOrUnknownLinkIsNotFound(t *testing.T) {
	client := tests.New(t)
	memberOfSecondSite(t, client)
	link := models.ShareLink{SiteID: 2, Token: models.NewShareToken(), Screens: db.NewJSON(models.ShareableScreens), ExpiresAt: new(client.Now().Add(time.Hour))}
	must(t, model.Create(client.Context(), &link))

	client.Get("/share/" + link.Token).AssertOK()
	client.Get("/share/UNKNOWNTOKEN").AssertNotFound()
	client.Travel(time.Hour)
	client.Get("/share/" + link.Token).AssertNotFound()
}

func TestOnlyAdminsManageShareLinks(t *testing.T) {
	client := tests.New(t)
	_, owner := memberOfSecondSite(t, client)
	_, err := db.Table("organization_user").WhereEq("user_id", owner.ID).Update(client.Context(), db.Values{"role": "member"})
	must(t, err)
	member := client.ActingAs(&owner)

	member.Get("/admin/2/sharing").AssertForbidden()
	member.PostJSON("/admin/2/share-links", map[string]any{"screens": []string{"overview"}}).AssertForbidden()
	member.Get("/admin/1/sharing").AssertNotFound()
	client.AssertDatabaseCount("share_links", 0)
}

func TestALinkSharesOnlyScreensThatMayBeShared(t *testing.T) {
	client := tests.New(t)
	admin, _ := memberOfSecondSite(t, client)

	admin.PostJSON("/admin/2/share-links", map[string]any{"screens": []string{"health"}}).AssertInvalid("screens.0")
	admin.PostJSON("/admin/2/share-links", map[string]any{"screens": []string{}}).AssertInvalid("screens")
	admin.PostJSON("/admin/2/share-links", map[string]any{"screens": []string{"sales"}, "days": 3}).AssertInvalid("days")
	client.AssertDatabaseCount("share_links", 0)
}

func TestOnlyShareLinksMayBeFramedByOtherSites(t *testing.T) {
	client := tests.New(t)
	admin, user := memberOfSecondSite(t, client)
	link := models.ShareLink{SiteID: 2, Token: models.NewShareToken(), Screens: db.NewJSON(models.ShareableScreens)}
	must(t, model.Create(client.Context(), &link))

	client.Get("/share/"+link.Token).AssertOK().AssertHeaderMissing("X-Frame-Options").AssertHeader("X-Content-Type-Options", "nosniff")
	admin.Get("/admin/2").AssertOK().AssertHeader("X-Frame-Options", "SAMEORIGIN")
	client.Get("/").AssertOK().AssertHeader("X-Frame-Options", "SAMEORIGIN")
	client.Get("/no-such-page").AssertNotFound().AssertHeader("X-Frame-Options", "SAMEORIGIN")
	client.WithToken(apiKeyOf(t, client, user)).Get("/api/v1/sites").AssertOK().AssertHeader("X-Frame-Options", "SAMEORIGIN")
	client.PostJSON("/mcp", rpc(1, "ping", nil)).AssertUnauthorized().AssertHeader("X-Frame-Options", "SAMEORIGIN")
}

func TestShareLinksAreRateLimitedPerVisitor(t *testing.T) {
	client := tests.New(t)
	memberOfSecondSite(t, client)
	link := models.ShareLink{SiteID: 2, Token: models.NewShareToken(), Screens: db.NewJSON(models.ShareableScreens)}
	must(t, model.Create(client.Context(), &link))

	for range 120 {
		client.Get("/share/" + link.Token).AssertOK()
	}
	client.Get("/share/" + link.Token).AssertTooManyRequests()
	client.Get("/share/GUESSEDTOKEN").AssertTooManyRequests()
	client.WithIP("203.0.113.7").Get("/share/" + link.Token).AssertOK()
}
