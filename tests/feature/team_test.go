package feature_test

import (
	"fmt"
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/handlers/members"
	"app/models"
	"app/tests"
)

// joinTeam adds a new user to organization 2, the team of site "Mine".
func joinTeam(t *testing.T, client *laraveltest.Client, role string) models.User {
	t.Helper()
	user := client.Create(factories.User)
	must(t, db.Table("organization_user").Insert(client.Context(), db.Values{"organization_id": 2, "user_id": user.ID, "role": role}))

	return user
}

func memberURL(user models.User) string {
	return fmt.Sprintf("/admin/2/members/%d", user.ID)
}

func TestTheTeamIsEveryoneOnTheSitesOrganization(t *testing.T) {
	client := tests.New(t)
	admin, you := memberOfSecondSite(t, client)
	colleague := joinTeam(t, client, "member")
	stranger := client.Create(factories.User)
	must(t, db.Table("organization_user").Insert(client.Context(), db.Values{"organization_id": 1, "user_id": stranger.ID, "role": "admin"}))

	team := admin.Get("/admin/2/team").AssertOK().AssertInertia("Team").
		AssertProp("team", "Member").
		AssertProp("you", you.ID).
		AssertProp("invitations", []any{}).
		Prop[[]members.Member]("members")

	slices.SortFunc(team, func(a, b members.Member) int { return int(a.ID - b.ID) })
	want := []members.Member{
		{ID: you.ID, Name: you.Name, Email: you.Email, Role: "admin"},
		{ID: colleague.ID, Name: colleague.Name, Email: colleague.Email, Role: "member"},
	}
	if !slices.Equal(team, want) {
		t.Fatalf("team %+v, want %+v", team, want)
	}
}

func TestMembersSeeTheTeamButOnlyAdminsManageIt(t *testing.T) {
	client := tests.New(t)
	_, admin := memberOfSecondSite(t, client)
	member := joinTeam(t, client, "member")
	must(t, db.Table("invitations").Insert(client.Context(), db.Values{
		"id": 7, "organization_id": 2, "email": "new@mine.test", "role": "member", "expires_at": "2099-01-01 00:00:00",
	}))
	as := client.ActingAs(&member)

	as.Get("/admin/2/team").AssertOK().AssertProp("manages", false).AssertPropMissing("invitations")
	as.PutJSON(memberURL(admin), map[string]any{"role": "member"}).AssertForbidden()
	as.DeleteJSON(memberURL(admin), nil).AssertForbidden()
	as.PostJSON("/admin/2/invitations", map[string]any{"email": "x@mine.test", "role": "admin"}).AssertForbidden()
	as.PostJSON("/admin/2/invitations/7/resend", nil).AssertForbidden()
	as.DeleteJSON("/admin/2/invitations/7", nil).AssertForbidden()

	client.AssertDatabaseCount("organization_user", 2)
	client.AssertDatabaseHas("organization_user", db.Values{"user_id": admin.ID, "role": "admin"})
	client.AssertDatabaseCount("invitations", 1)
}

func TestAnAdminChangesRolesAndRemovesMembers(t *testing.T) {
	client := tests.New(t)
	as, _ := memberOfSecondSite(t, client)
	colleague := joinTeam(t, client, "member")

	as.From("/admin/2/team").PutJSON(memberURL(colleague), map[string]any{"role": "admin"}).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseHas("organization_user", db.Values{"user_id": colleague.ID, "role": "admin"})
	as.From("/admin/2/team").PutJSON(memberURL(colleague), map[string]any{"role": "owner"}).AssertInvalid("role")

	as.From("/admin/2/team").DeleteJSON(memberURL(colleague), nil).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseMissing("organization_user", db.Values{"user_id": colleague.ID})
}

func TestTheLastAdminCanNeitherStepDownNorLeave(t *testing.T) {
	client := tests.New(t)
	as, you := memberOfSecondSite(t, client)

	as.From("/admin/2/team").PutJSON(memberURL(you), map[string]any{"role": "member"}).
		AssertInvalidMessage("role", "The team needs an admin. Make someone else an admin first.")
	as.From("/admin/2/team").DeleteJSON(memberURL(you), nil).AssertInvalid("member")
	client.AssertDatabaseHas("organization_user", db.Values{"user_id": you.ID, "role": "admin"})

	successor := joinTeam(t, client, "admin")
	as.From("/admin/2/team").PutJSON(memberURL(successor), map[string]any{"role": "member"}).AssertRedirectBackWithoutErrors()
	as.From("/admin/2/team").PutJSON(memberURL(successor), map[string]any{"role": "admin"}).AssertRedirectBackWithoutErrors()
	as.From("/admin/2/team").DeleteJSON(memberURL(you), nil).AssertRedirect("/admin")
	client.AssertDatabaseMissing("organization_user", db.Values{"user_id": you.ID})
}

func TestAnotherTeamsMemberIsNotFound(t *testing.T) {
	client := tests.New(t)
	as, _ := memberOfSecondSite(t, client)
	stranger := client.Create(factories.User)
	must(t, db.Table("organization_user").Insert(client.Context(), db.Values{"organization_id": 1, "user_id": stranger.ID, "role": "member"}))

	as.PutJSON(memberURL(stranger), map[string]any{"role": "admin"}).AssertNotFound()
	as.DeleteJSON(memberURL(stranger), nil).AssertNotFound()
	as.Get("/admin/1/team").AssertNotFound()
	client.AssertDatabaseHas("organization_user", db.Values{"user_id": stranger.ID, "role": "member"})
}

func TestAdminsCopyAnInvitationsLinkWhereTheServerSendsNoEmail(t *testing.T) {
	scene := inviting(t)
	scene.admin.From("/admin/2/team").PostJSON("/admin/2/invitations", map[string]any{"email": "new@mine.test", "role": "member"}).
		AssertRedirectBackWithoutErrors().
		AssertSessionHas("status", "Invitation created for new@mine.test. Copy its link below and send it yourself.")

	scene.admin.Get("/admin/2/team").AssertOK().
		AssertProp("sendsEmail", false).
		AssertProp("invitations.0.link", scene.lastLink())
	member := joinTeam(t, scene.Client, "member")
	scene.ActingAs(&member).Get("/admin/2/team").AssertOK().AssertPropMissing("invitations").AssertPropMissing("sendsEmail")

	scene.NewBrowser().Get(scene.lastLink()).AssertOK().AssertInertia("Invitation").AssertProp("email", "new@mine.test")
}
