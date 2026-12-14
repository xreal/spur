package feature_test

import (
	"regexp"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func siteDetails(changes map[string]any) map[string]any {
	details := map[string]any{
		"name":           "Second shop",
		"domain":         "https://www.Second-Shop.test/de/",
		"currency":       "chf",
		"timezone":       "Europe/Zurich",
		"consent_mode":   "cookieless",
		"retention_days": 60,
		"environment":    "live",
	}
	for key, value := range changes {
		details[key] = value
	}

	return details
}

func TestASignedInMemberWithoutSitesStartsByAddingOne(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	must(t, db.Table("organizations").Insert(client.Context(), db.Values{"id": 3, "name": "Fresh"}))
	must(t, db.Table("organization_user").Insert(client.Context(), db.Values{"organization_id": 3, "user_id": user.ID, "role": "admin"}))
	admin := client.ActingAs(&user)

	admin.Get("/admin").AssertRedirect("/sites/create").AssertInertia("SiteCreate").
		AssertProp("organizations", []map[string]any{{"id": 3, "name": "Fresh"}}).
		AssertProp("hasSites", false)
	admin.Get("/admin/3").AssertNotFound()
}

func TestAnAdminAddsASiteWithAFreshKeyAndLandsOnConnectingIt(t *testing.T) {
	client := tests.New(t)
	admin, _ := memberOfSecondSite(t, client)

	admin.PostJSON("/organizations/2/sites", siteDetails(nil)).AssertRedirectContains("/connect")

	site, err := model.Query[models.Site]().WhereEq("domain", "second-shop.test").First(client.Context())
	must(t, err)
	if site.OrganizationID != 2 || site.Currency != "CHF" || site.Timezone != "Europe/Zurich" || site.ConsentMode != models.Cookieless || site.RetentionDays != 60 || site.Environment != "live" {
		t.Fatalf("stored %+v", site)
	}
	if !regexp.MustCompile(`^pk_[a-z2-7]{26}$`).MatchString(site.PublicKey) {
		t.Fatalf("public key %q is not one the ingest gets as a fresh, unguessable key", site.PublicKey)
	}

	admin.PostJSON("/organizations/2/sites", siteDetails(map[string]any{"domain": "third.test"})).AssertRedirectContains("/connect")
	third, err := model.Query[models.Site]().WhereEq("domain", "third.test").First(client.Context())
	must(t, err)
	if third.PublicKey == site.PublicKey {
		t.Fatal("two sites share a public key")
	}
}

func TestOnlyAdminsAddSitesAndOnlyToTheirOwnTeam(t *testing.T) {
	client := tests.New(t)
	admin, user := memberOfSecondSite(t, client)

	admin.PostJSON("/organizations/1/sites", siteDetails(nil)).AssertNotFound()

	_, err := db.Table("organization_user").WhereEq("user_id", user.ID).Update(client.Context(), db.Values{"role": "member"})
	must(t, err)
	admin.Get("/sites/create").AssertOK().AssertProp("organizations", []any{}).AssertProp("onTeam", true).AssertProp("hasSites", true)
	admin.PostJSON("/organizations/2/sites", siteDetails(nil)).AssertNotFound()
	client.AssertDatabaseCount("sites", 2)

	client.Get("/sites/create").AssertRedirect("/login")
}

func TestASiteNeedsDetailsTheIngestAndReportsCanUse(t *testing.T) {
	client := tests.New(t)
	admin, _ := memberOfSecondSite(t, client)

	for field, value := range map[string]any{
		"domain":         "not a domain",
		"currency":       "EURO",
		"timezone":       "Mars/Olympus",
		"consent_mode":   "always",
		"retention_days": 365,
		"environment":    "Live shop",
		"name":           "",
	} {
		admin.From("/sites/create").PostJSON("/organizations/2/sites", siteDetails(map[string]any{field: value})).AssertInvalid(field)
	}
	admin.From("/sites/create").PostJSON("/organizations/2/sites", siteDetails(map[string]any{"domain": "https://www.MINE.test"})).
		AssertInvalidMessage("domain", "Another site already counts mine.test.")
	client.AssertDatabaseCount("sites", 2)
}
