package feature_test

import (
	"testing"

	"go.laravel.com/db"

	"app/tests"
)

func TestAdminScreensAdmitMembersOnlyToTheirOwnSites(t *testing.T) {
	client := tests.New(t)
	client.Get("/admin/2").AssertRedirect("/login")

	member, _ := memberOfSecondSite(t, client)
	member.Get("/admin/1").AssertNotFound()
	member.Get("/admin/3").AssertNotFound()
	member.Get("/admin/mine").AssertNotFound()
	member.Get("/admin").AssertOK().AssertProp("site", map[string]any{"id": 2, "name": "Mine", "currency": "CHF"})
}

func TestAMemberWithoutSitesIsAskedToAddOne(t *testing.T) {
	client := tests.New(t)
	member, user := memberOfSecondSite(t, client)
	_, err := db.Table("organization_user").WhereEq("user_id", user.ID).Delete(client.Context())
	must(t, err)

	member.Get("/admin").AssertRedirect("/sites/create").AssertProp("onTeam", false)
	member.Get("/admin/2").AssertNotFound()
}

func TestTheComparisonStaysOnUnlessTheLinkTurnsItOff(t *testing.T) {
	client := tests.New(t)
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2").AssertProp("compare", true)
	member.Get("/admin/2?compare=on").AssertProp("compare", true)
	member.Get("/admin/2?from=2026-12-01&to=2026-12-07&compare=off").AssertProp("compare", false)
	member.Get("/admin/2?from=not-a-date&compare=off").AssertProp("compare", false)
}
