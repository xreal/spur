// Package invitationacceptances joins the team an invitation is for. A
// guest whose address has no account yet creates it here, with the
// invitation's address, which the emailed link has just verified.
package invitationacceptances

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/invitations"
	"app/models"
)

type newAccount struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

func (f *newAccount) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Password, rule.Required, rule.Password, hash.Password, rule.Confirmed),
	)
}

// Store accepts the invitation of a signed link. One that is no longer
// open sends the visitor back to its page, which says why.
func Store(r *web.Request) *web.Response {
	invitation, state, err := invitations.Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if state != invitations.Pending {
		return web.Redirect(r.FullURL())
	}
	account, err := invitations.Opener(r, invitation)
	if err != nil {
		return web.Fail(err)
	}

	switch account {
	case invitations.ExistingAccount:
		return web.Fail(auth.ErrUnauthenticated)
	case invitations.OtherAccount:
		return web.Abortf(http.StatusForbidden, "This invitation is for %s.", invitation.Email)
	case invitations.NewAccount:
		return register(r, invitation)
	}

	err = actions.AcceptInvitation(r, invitation, models.CurrentUser(r).ID)
	if errors.Is(err, actions.ErrInvitationTaken) {
		return web.Redirect(r.FullURL())
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/admin")
}

func register(r *web.Request, invitation models.Invitation) *web.Response {
	form, err := r.Validate[newAccount]()
	if err != nil {
		return web.Fail(err)
	}
	password, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}

	user := models.User{Name: form.Name, Email: invitation.Email, Password: password, EmailVerifiedAt: new(date.Now(r))}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Create(ctx, &user); err != nil {
			return err
		}

		return actions.AcceptInvitation(ctx, invitation, user.ID)
	})
	if errors.Is(err, actions.ErrInvitationTaken) {
		return web.Redirect(r.FullURL())
	}
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/admin")
}
