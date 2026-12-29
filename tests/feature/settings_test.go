package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/tests"
)

func TestTheSettingsShowTheSiteAndWhetherItsEventsArrive(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	admin, _ := memberOfSecondSite(t, client)

	admin.Get("/admin/2/settings").AssertOK().AssertInertia("Settings").
		AssertProp("details.publicKey", "mine").
		AssertProp("details.domain", "mine.test").
		AssertDeferredIn("tracking", "tracking").
		LoadDeferredProps().
		AssertProp("tracking.lastHour", nil)
	admin.Get("/admin/1/settings").AssertNotFound()
}

func TestMembersReadTheSettingsButOnlyAdminsChangeThem(t *testing.T) {
	client := tests.New(t)
	member, user := memberOfSecondSite(t, client)
	_, err := db.Table("organization_user").WhereEq("user_id", user.ID).Update(client.Context(), db.Values{"role": "member"})
	must(t, err)

	member.Get("/admin/2/settings").AssertOK().AssertProp("manages", false).AssertProp("details.name", "Mine")
	member.PutJSON("/admin/2/settings", siteDetails(map[string]any{"name": "Theirs"})).AssertForbidden()
	member.PutJSON("/admin/2/orbcart", map[string]any{"jwks": "https://mine.test/.well-known/jwks.json"}).AssertForbidden()
	client.AssertDatabaseHas("sites", db.Values{"id": 2, "name": "Mine"})
	client.AssertDatabaseEmpty("webhook_endpoints")
}

func TestAnAdminChangesTheDetailsAndKeepsTheKey(t *testing.T) {
	client := tests.New(t)
	admin, _ := memberOfSecondSite(t, client)

	admin.From("/admin/2/settings").PutJSON("/admin/2/settings", siteDetails(map[string]any{"name": "Mine, renamed", "domain": "www.mine.test", "consent_mode": "full"})).
		AssertRedirectBackWithoutErrors()
	site, err := model.Find[models.Site](client.Context(), 2)
	must(t, err)
	if site.Name != "Mine, renamed" || site.Domain != "mine.test" || site.ConsentMode != models.FullRecognition || site.PublicKey != "mine" {
		t.Fatalf("stored %+v", site)
	}

	admin.From("/admin/2/settings").PutJSON("/admin/2/settings", siteDetails(map[string]any{"domain": "other.test"})).AssertInvalid("domain")
	admin.PutJSON("/admin/1/settings", siteDetails(nil)).AssertNotFound()
}

func TestAnAdminConnectsOrbCartByItsKeySet(t *testing.T) {
	client := tests.New(t)
	admin, _ := memberOfSecondSite(t, client)
	jwks := "https://orbcart.mine.test/.well-known/jwks.json"

	admin.From("/admin/2/connect").PutJSON("/admin/2/orbcart", map[string]any{"jwks": jwks}).AssertRedirectBackWithoutErrors()
	admin.From("/admin/2/connect").PutJSON("/admin/2/orbcart", map[string]any{"jwks": jwks}).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseCount("webhook_endpoints", 1)
	client.AssertDatabaseHas("webhook_endpoints", db.Values{"site_id": 2, "provider": "orbcart", "jwks_url": jwks})
	admin.Get("/admin/2/connect").
		AssertProp("shops.orbcart.jwks", jwks).
		AssertProp("shops.orbcart.url", "http://example.com/webhooks/orbcart/mine")

	admin.From("/admin/2/connect").PutJSON("/admin/2/orbcart", map[string]any{"jwks": "ftp://orbcart.mine.test/jwks"}).AssertInvalid("jwks")
	services.From(client.Context()).PrivateJWKS = false
	for _, private := range []string{"http://127.0.0.1:8123/", "http://169.254.169.254/latest/meta-data", "http://localhost:8797/jwks", "http://clickhouse.internal/"} {
		admin.From("/admin/2/connect").PutJSON("/admin/2/orbcart", map[string]any{"jwks": private}).AssertInvalid("jwks")
	}
	admin.From("/admin/2/connect").PutJSON("/admin/2/orbcart", map[string]any{"jwks": nil}).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseEmpty("webhook_endpoints")
}
