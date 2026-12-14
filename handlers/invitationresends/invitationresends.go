// Package invitationresends sends an open invitation again, with seven
// fresh days to accept it.
package invitationresends

import (
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/invitations"
)

func Store(r *web.Request) *web.Response {
	invitation, err := invitations.Open(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.RenewInvitation(r, invitation); err != nil {
		return web.Fail(err)
	}

	if !actions.SendsEmail(r) {
		return web.Back().With("status", "The link for "+invitation.Email+" works for seven days again. Copy it and send it yourself.")
	}

	return web.Back().With("status", "Invitation sent to "+invitation.Email+" again.")
}
