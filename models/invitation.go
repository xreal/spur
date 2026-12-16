package models

import (
	"time"

	"go.laravel.com/mail"
	"go.laravel.com/model"
)

// InvitationLifetime is how long an invitation can be accepted, counted
// again from every resend.
const InvitationLifetime = 7 * 24 * time.Hour

// Invitation lets one email address join an organization in Role. Its
// emailed link is signed; ExpiresAt and AcceptedAt decide whether it still
// works. InvitedBy is nil once the inviter has left.
type Invitation struct {
	model.Model

	ID             int64      `json:"id"`
	OrganizationID int64      `json:"-"`
	Email          string     `json:"email"`
	Role           string     `json:"role"`
	InvitedBy      *int64     `json:"-"`
	ExpiresAt      time.Time  `json:"expiresAt"`
	AcceptedAt     *time.Time `json:"-"`
	CreatedAt      time.Time  `json:"-"`
	UpdatedAt      time.Time  `json:"-"`
}

func (i Invitation) Expired(now time.Time) bool {
	return !now.Before(i.ExpiresAt)
}

func (i Invitation) Accepted() bool {
	return i.AcceptedAt != nil
}

func (i Invitation) MailAddress() mail.Address {
	return mail.Address{Email: i.Email}
}
