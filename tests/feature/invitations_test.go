package feature_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/mails"
	"app/models"
	"app/tests"
)

type invitationScene struct {
	*laraveltest.Client
	t      *testing.T
	admin  *laraveltest.Client
	emails *mailtest.Fake
}

// inviting signs in an admin of site 2's team; the scene's own client is
// the guest who opens the emailed links.
func inviting(t *testing.T) invitationScene {
	client := tests.New(t)
	emails := mailtest.New(client)
	admin, _ := memberOfSecondSite(t, client)

	return invitationScene{Client: client, t: t, admin: admin, emails: emails}
}

// invite invites email and returns the link its email carries.
func (s invitationScene) invite(email, role string) string {
	s.t.Helper()
	s.admin.From("/admin/2/team").PostJSON("/admin/2/invitations", map[string]any{"email": email, "role": role}).
		AssertRedirectBackWithoutErrors()

	return s.lastLink()
}

func (s invitationScene) lastLink() string {
	s.t.Helper()
	queued := s.emails.Queued[mails.Invitation]()
	if len(queued) == 0 {
		s.t.Fatal("no invitation was emailed")
	}

	return queued[len(queued)-1].Mailable.URL
}

func (s invitationScene) invitation() models.Invitation {
	s.t.Helper()
	invitation, err := model.Query[models.Invitation]().OrderByDesc("id").First(s.Context())
	must(s.t, err)

	return invitation
}

func newAccount(name string) map[string]any {
	return map[string]any{"name": name, "password": "correct horse battery", "password_confirmation": "correct horse battery"}
}

func TestAnAdminInvitesByEmailWithASignedLink(t *testing.T) {
	scene := inviting(t)

	link := scene.invite("New.Colleague@Mine.test", "admin")

	scene.emails.AssertQueued(func(m mails.Invitation, email mail.QueuedEmail) bool {
		return email.HasTo("new.colleague@mine.test") && m.Team == "Member" && m.Role == "admin" && m.Days == 7 &&
			strings.Contains(email.Email.Subject, "Join Member")
	})
	if !strings.Contains(link, "/invitations/") || !strings.Contains(link, "signature=") {
		t.Fatalf("link %q is not a signed invitation link", link)
	}
	scene.admin.Get("/admin/2/team").
		AssertProp("invitations.0.email", "new.colleague@mine.test").
		AssertProp("invitations.0.role", "admin").
		AssertProp("invitations.0.expired", false)

	scene.admin.From("/admin/2/team").PostJSON("/admin/2/invitations", map[string]any{"email": "new.colleague@mine.test", "role": "member"}).
		AssertInvalid("email")
	scene.emails.AssertQueuedTimes[mails.Invitation](1)
}

func TestNobodyIsInvitedTwiceOrWhileOnTheTeam(t *testing.T) {
	scene := inviting(t)
	colleague := joinTeam(t, scene.Client, "member")

	scene.admin.From("/admin/2/team").PostJSON("/admin/2/invitations", map[string]any{"email": strings.ToUpper(colleague.Email), "role": "member"}).
		AssertInvalid("email")
	scene.admin.From("/admin/2/team").PostJSON("/admin/2/invitations", map[string]any{"email": "not an address", "role": "member"}).
		AssertInvalid("email")
	scene.admin.From("/admin/2/team").PostJSON("/admin/2/invitations", map[string]any{"email": "x@mine.test", "role": "owner"}).
		AssertInvalid("role")
	scene.AssertDatabaseEmpty("invitations")
	scene.emails.AssertNothingSent()
}

func TestAnInvitedGuestCreatesTheirAccountAndJoins(t *testing.T) {
	scene := inviting(t)
	link := scene.invite("new@mine.test", "member")

	scene.Get(link).AssertOK().AssertInertia("Invitation").
		AssertProp("state", "open").
		AssertProp("account", "new").
		AssertProp("email", "new@mine.test").
		AssertProp("team", "Member")
	scene.PostJSON(link, map[string]any{"name": "New", "password": "short", "password_confirmation": "short"}).AssertInvalid("password")
	scene.PostJSON(link, newAccount("New Colleague")).AssertRedirect("/admin")

	user, err := model.Query[models.User]().WhereEq("email", "new@mine.test").First(scene.Context())
	must(t, err)
	if user.Name != "New Colleague" || user.EmailVerifiedAt == nil || user.Password == "correct horse battery" {
		t.Fatalf("created %+v", user)
	}
	scene.AssertDatabaseHas("organization_user", db.Values{"organization_id": 2, "user_id": user.ID, "role": "member"})
	if scene.invitation().AcceptedAt == nil {
		t.Fatal("the invitation is still open")
	}

	// The new account is signed in, sees the team's site and no longer the form.
	scene.Get("/admin/2/team").AssertOK().AssertProp("you", user.ID)
	scene.Get(link).AssertOK().AssertProp("state", "accepted").AssertPropMissing("account")
	scene.PostJSON(link, newAccount("Again")).AssertRedirect(link)
	scene.AssertDatabaseCount("users", 2)
}

func TestAnExistingAccountSignsInBeforeJoining(t *testing.T) {
	scene := inviting(t)
	existing := scene.Create(factories.User)
	link := scene.invite(strings.ToUpper(existing.Email), "admin")
	guest := scene.WithoutRedirects()

	guest.Get(link).AssertRedirect("/login")
	guest.PostJSON(link, newAccount("Impostor")).AssertUnauthorized()

	signedIn := scene.ActingAs(&existing)
	signedIn.Get(link).AssertOK().AssertProp("account", "yours")
	signedIn.PostJSON(link, nil).AssertRedirect("/admin")
	scene.AssertDatabaseHas("organization_user", db.Values{"organization_id": 2, "user_id": existing.ID, "role": "admin"})
	scene.AssertDatabaseCount("users", 2)
}

func TestAnotherAccountCannotTakeTheInvitation(t *testing.T) {
	scene := inviting(t)
	link := scene.invite("new@mine.test", "admin")
	other := scene.Create(factories.User)
	as := scene.ActingAs(&other)

	as.Get(link).AssertOK().AssertProp("account", "other").AssertProp("signedInAs", other.Email)
	as.PostJSON(link, nil).AssertForbidden()
	scene.AssertDatabaseMissing("organization_user", db.Values{"user_id": other.ID})
	if scene.invitation().AcceptedAt != nil {
		t.Fatal("another account accepted the invitation")
	}
}

func TestAnExpiredInvitationSaysSoUntilItIsSentAgain(t *testing.T) {
	scene := inviting(t)
	link := scene.invite("new@mine.test", "member")
	scene.Travel(8 * 24 * time.Hour)

	scene.Get(link).AssertOK().AssertProp("state", "expired").AssertPropMissing("account")
	scene.PostJSON(link, newAccount("Late")).AssertRedirect(link)
	scene.AssertDatabaseCount("users", 1)
	scene.admin.Get("/admin/2/team").AssertProp("invitations.0.expired", true)

	scene.admin.From("/admin/2/team").PostJSON("/admin/2/invitations/"+strconv.FormatInt(scene.invitation().ID, 10)+"/resend", nil).
		AssertRedirectBackWithoutErrors()
	scene.emails.AssertQueuedTimes[mails.Invitation](2)
	scene.Get(scene.lastLink()).AssertOK().AssertProp("state", "open")
}

func TestATamperedLinkIsRefused(t *testing.T) {
	scene := inviting(t)
	link := scene.invite("new@mine.test", "member")
	other := scene.invite("other@mine.test", "admin")
	otherID := strconv.FormatInt(scene.invitation().ID, 10)

	forged := strings.Replace(link, "/invitations/"+strconv.FormatInt(scene.invitation().ID-1, 10), "/invitations/"+otherID, 1)
	if forged == link || forged == other {
		t.Fatalf("could not forge %q", link)
	}
	scene.Get(forged).AssertForbidden()
	scene.PostJSON(forged, newAccount("Forger")).AssertForbidden()
	scene.Get(strings.Split(link, "?")[0]).AssertForbidden()
	scene.AssertDatabaseCount("users", 1)
}

func TestAWithdrawnInvitationSaysSo(t *testing.T) {
	scene := inviting(t)
	link := scene.invite("new@mine.test", "member")

	scene.admin.From("/admin/2/team").DeleteJSON("/admin/2/invitations/"+strconv.FormatInt(scene.invitation().ID, 10), nil).AssertRedirectBackWithoutErrors()

	scene.Get(link).AssertOK().AssertInertia("Invitation").AssertProp("state", "withdrawn").AssertPropMissing("email")
	scene.PostJSON(link, newAccount("Late")).AssertRedirect(link)
	scene.AssertDatabaseCount("users", 1)
}

func TestAnotherTeamsInvitationIsNotFound(t *testing.T) {
	scene := inviting(t)
	must(t, db.Table("invitations").Insert(scene.Context(), db.Values{
		"id": 9, "organization_id": 1, "email": "theirs@other.test", "role": "member", "expires_at": "2099-01-01 00:00:00",
	}))

	scene.admin.PostJSON("/admin/2/invitations/9/resend", nil).AssertNotFound()
	scene.admin.DeleteJSON("/admin/2/invitations/9", nil).AssertNotFound()
	scene.AssertDatabaseCount("invitations", 1)
	scene.emails.AssertNothingSent()
}

func TestAcceptingIsRateLimited(t *testing.T) {
	scene := inviting(t)
	link := scene.invite("new@mine.test", "member")

	for range 10 {
		scene.PostJSON(link, map[string]any{"name": "Guess"}).AssertInvalid("password")
	}
	scene.PostJSON(link, newAccount("Eleventh")).AssertStatus(http.StatusTooManyRequests)
	scene.AssertDatabaseCount("users", 1)
}
