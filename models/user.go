package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/mail"
	"go.laravel.com/model"
)

type User struct {
	model.Model

	ID                     int64                      `json:"id"`
	Name                   string                     `json:"name"`
	Email                  string                     `json:"email"`
	EmailVerifiedAt        *time.Time                 `json:"email_verified_at"`
	Password               string                     `json:"-"`
	RememberToken          *string                    `json:"-"`
	TwoFactorSecret        *crypt.Encrypted[string]   `json:"-"`
	TwoFactorRecoveryCodes *crypt.Encrypted[[]string] `json:"-"`
	TwoFactorConfirmedAt   *time.Time                 `json:"-"`
	TwoFactorLastStep      *int64                     `json:"-"`
	CreatedAt              time.Time                  `json:"created_at"`
	UpdatedAt              time.Time                  `json:"updated_at"`
}

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

func (u User) AuthPassword() string {
	return u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

func (u User) MailAddress() mail.Address {
	return mail.Address{Name: u.Name, Email: u.Email}
}

// HasTwoFactor reports whether signing in asks for a code as well as the
// password. A secret the user never confirmed with a code doesn't count.
func (u User) HasTwoFactor() bool {
	return u.TwoFactorSecret != nil && u.TwoFactorConfirmedAt != nil
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
