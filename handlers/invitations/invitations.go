// Package invitations lets admins invite people to their team by email and
// withdraw an invitation, and shows the page its signed link opens.
package invitations

import (
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/admin"
	"app/models"
)

type invitationForm struct {
	Email string     `json:"email" transform:"lowercase"`
	Role  admin.Role `json:"role"`
}

func (f *invitationForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Max(255), rule.Email),
		rule.Field(&f.Role, rule.Required, rule.In(admin.Admin, admin.Member)),
	)
}

// Store invites an address that is neither on the team nor invited yet; an
// open invitation is sent again from the list instead.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[invitationForm]()
	if err != nil {
		return web.Fail(err)
	}
	organization := admin.From(r).Site.OrganizationID

	onTeam, err := db.Table("users").
		Join("organization_user", "organization_user.user_id", "=", "users.id").
		WhereEq("organization_user.organization_id", organization).
		WhereRaw("lower(users.email) = ?", form.Email).
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if onTeam {
		return web.Invalid("email", form.Email+" is already on the team.")
	}
	invited, err := model.Query[models.Invitation]().
		WhereEq("organization_id", organization).
		WhereEq("email", form.Email).
		WhereNull("accepted_at").
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if invited {
		return web.Invalid("email", form.Email+" is invited already. Send that invitation again instead.")
	}

	inviter := models.CurrentUser(r).ID
	invitation := models.Invitation{
		OrganizationID: organization,
		Email:          form.Email,
		Role:           string(form.Role),
		InvitedBy:      &inviter,
		ExpiresAt:      date.Now(r).Add(models.InvitationLifetime),
	}
	if err := model.Create(r, &invitation); err != nil {
		return web.Fail(err)
	}
	if err := actions.SendInvitation(r, invitation); err != nil {
		return web.Fail(err)
	}

	if !actions.SendsEmail(r) {
		return web.Back().With("status", "Invitation created for "+form.Email+". Copy its link below and send it yourself.")
	}

	return web.Back().With("status", "Invitation sent to "+form.Email+".")
}

// Destroy withdraws an open invitation; its link then says so.
func Destroy(r *web.Request) *web.Response {
	invitation, err := Open(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &invitation); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Open finds the open invitation the route names among the site's team's.
func Open(r *web.Request) (models.Invitation, error) {
	return model.Query[models.Invitation]().
		WhereEq("organization_id", admin.From(r).Site.OrganizationID).
		WhereNull("accepted_at").
		FromRoute(r, "invitation")
}

// State is what an invitation link can still do.
type State string

const (
	Withdrawn State = "withdrawn"
	Accepted  State = "accepted"
	Expired   State = "expired"
	Pending   State = "open"
)

// Account is who opened an open invitation: a guest whose address has no
// account yet, a guest whose address has one and signs in first, its own
// account, or another one signed in.
type Account string

const (
	NewAccount      Account = "new"
	ExistingAccount Account = "existing"
	YourAccount     Account = "yours"
	OtherAccount    Account = "other"
)

// Show is the page an invitation's link opens. A guest whose address
// already has an account signs in first and comes back here.
func Show(r *web.Request) *web.Response {
	invitation, state, err := Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if state == Withdrawn {
		return inertia.Render("Invitation", inertia.Props{"state": state})
	}
	team, inviter, err := actions.InvitationSenders(r, invitation)
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{"state": state, "team": team, "inviter": inviter, "email": invitation.Email, "role": invitation.Role}
	if state != Pending {
		return inertia.Render("Invitation", props)
	}
	account, err := Opener(r, invitation)
	if err != nil {
		return web.Fail(err)
	}
	if account == ExistingAccount {
		r.Session().Flash("status", "Sign in as "+invitation.Email+" to join "+team+".")
		return web.Fail(auth.ErrUnauthenticated)
	}
	props["account"] = account
	if account == OtherAccount {
		props["signedInAs"] = models.CurrentUser(r).Email
	}

	return inertia.Render("Invitation", props)
}

// Find reads the invitation a signed link names and what it can still do.
// A missing one was withdrawn: the signature proves it existed.
func Find(r *web.Request) (models.Invitation, State, error) {
	invitation, err := model.Query[models.Invitation]().FromRoute(r, "invitation")
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return models.Invitation{}, Withdrawn, nil
	}
	if err != nil {
		return models.Invitation{}, "", err
	}

	switch {
	case invitation.Accepted():
		return invitation, Accepted, nil
	case invitation.Expired(date.Now(r)):
		return invitation, Expired, nil
	}

	return invitation, Pending, nil
}

// Opener tells who opened an open invitation.
func Opener(r *web.Request, invitation models.Invitation) (Account, error) {
	user := models.CurrentUser(r)
	switch {
	case user == nil:
		registered, err := db.Table("users").WhereRaw("lower(email) = ?", invitation.Email).Exists(r)
		if err != nil || registered {
			return ExistingAccount, err
		}

		return NewAccount, nil
	case strings.EqualFold(user.Email, invitation.Email):
		return YourAccount, nil
	}

	return OtherAccount, nil
}
