package mails

import (
	"context"
	"fmt"

	"go.laravel.com/mail"

	"app/pkg/brand"
)

// Invitation asks someone to join a team. URL is the signed link that
// accepts it, for Days from now.
type Invitation struct {
	Team    string
	Inviter string
	Role    string
	URL     string
	Days    int
}

func (m Invitation) Build(context.Context) mail.Message {
	return mail.Message{
		Subject: fmt.Sprintf("Join %s on %s", m.Team, brand.Name),
		View:    "mails.invitation",
		Data:    m,
	}
}

func (m Invitation) Product() string {
	return brand.Name
}
