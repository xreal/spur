package actions

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/mails"
	"app/models"
)

// SendInvitation emails the invitation's signed link. The signature only
// proves the link is ours; whether it still works is the invitation's own
// ExpiresAt, so an expired one opens a page that says so.
func SendInvitation(ctx context.Context, invitation models.Invitation) error {
	link, err := InvitationLink(ctx, invitation)
	if err != nil {
		return err
	}
	team, inviter, err := InvitationSenders(ctx, invitation)
	if err != nil {
		return err
	}

	return mail.To(invitation).Queue(ctx, mails.Invitation{
		Team:    team,
		Inviter: inviter,
		Role:    invitation.Role,
		URL:     link,
		Days:    int(models.InvitationLifetime / (24 * time.Hour)),
	})
}

// InvitationLink is the signed link an invitation's email carries. Admins
// may copy it too, to send it themselves where the server sends no email.
func InvitationLink(ctx context.Context, invitation models.Invitation) (string, error) {
	return urls.SignedRoute(ctx, "invitations.show", "invitation", invitation.ID)
}

// SendsEmail reports whether email leaves this server; the log mailer,
// the default of a fresh install, only writes it to the log.
func SendsEmail(ctx context.Context) bool {
	return config.From(ctx).Mail.Mailer != "log"
}

// RenewInvitation gives an open invitation its full lifetime again and
// sends it once more.
func RenewInvitation(ctx context.Context, invitation models.Invitation) error {
	err := model.Update(ctx, &invitation, db.Values{"expires_at": date.Now(ctx).Add(models.InvitationLifetime)})
	if err != nil {
		return err
	}

	return SendInvitation(ctx, invitation)
}

// InvitationSenders names the team an invitation is for and who sent it;
// the inviter is empty once they have left.
func InvitationSenders(ctx context.Context, invitation models.Invitation) (team, inviter string, err error) {
	team, err = db.Table("organizations").WhereEq("id", invitation.OrganizationID).Value[string](ctx, "name")
	if err != nil || invitation.InvitedBy == nil {
		return team, "", err
	}
	names, err := db.Table("users").WhereEq("id", *invitation.InvitedBy).Pluck[string](ctx, "name")
	if err != nil || len(names) == 0 {
		return team, "", err
	}

	return team, names[0], nil
}

// ErrInvitationTaken means the invitation was accepted in the meantime.
var ErrInvitationTaken = errors.New("invitation already accepted")

// AcceptInvitation adds the user to the invitation's organization in its
// role. Someone already on the team keeps the role they have.
func AcceptInvitation(ctx context.Context, invitation models.Invitation, userID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		accepted, err := db.Table("invitations").
			WhereEq("id", invitation.ID).
			WhereNull("accepted_at").
			Update(ctx, db.Values{"accepted_at": date.Now(ctx)})
		if err != nil {
			return err
		}
		if accepted == 0 {
			return ErrInvitationTaken
		}

		_, err = db.Table("organization_user").InsertOrIgnore(ctx, db.Values{
			"organization_id": invitation.OrganizationID,
			"user_id":         userID,
			"role":            invitation.Role,
		})

		return err
	})
}
