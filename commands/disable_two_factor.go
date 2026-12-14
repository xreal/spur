package commands

import (
	"context"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
)

// DisableTwoFactor is the way back in for someone who lost their phone
// and their recovery codes: whoever runs the server vouches for them.
type DisableTwoFactor struct{}

func (*DisableTwoFactor) Name() string { return "user:disable-2fa" }

func (*DisableTwoFactor) Description() string {
	return "Let a locked-out user sign in with their password alone"
}

func (*DisableTwoFactor) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "EMAIL", Description: "The email address the user signs in with", Required: true}}
}

func (*DisableTwoFactor) Run(ctx context.Context, out *console.Console) error {
	email := strings.ToLower(strings.TrimSpace(out.Args[0]))
	user, err := model.Query[models.User]().WhereEq("email", email).First(ctx)
	if db.IsNotFound(err) {
		out.Errorf("No user signs in with %s.", email)

		return console.Exit(1)
	}
	if err != nil {
		return err
	}

	if err := actions.DisableTwoFactor(ctx, user.ID); err != nil {
		return err
	}
	out.Successf("%s signs in with their password alone now. Ask them to turn two-factor sign-in on again.", user.Email)

	return nil
}
