package commands

import (
	"context"
	"flag"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/models"
)

// ChangePassword sets a user's password from the server, for installations
// that send no email and so no reset link.
type ChangePassword struct {
	change newPassword
}

type newPassword struct {
	Password string `json:"password"`
}

func (p *newPassword) Rules() validation.Rules {
	return validation.For(p, rule.Field(&p.Password, rule.Required, rule.Min(8), hash.Password))
}

func (*ChangePassword) Name() string { return "user:password" }

func (*ChangePassword) Description() string {
	return "Set a user's password, signing them out everywhere"
}

func (*ChangePassword) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "EMAIL", Description: "The email address the user signs in with", Required: true}}
}

func (c *ChangePassword) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.change.Password, "password", "", "The new `password`; leave it out to type it unseen")
}

func (c *ChangePassword) Run(ctx context.Context, out *console.Console) error {
	email := strings.ToLower(strings.TrimSpace(out.Args[0]))
	user, err := model.Query[models.User]().WhereEq("email", email).First(ctx)
	if db.IsNotFound(err) {
		out.Errorf("No user signs in with %s.", email)

		return console.Exit(1)
	}
	if err != nil {
		return err
	}

	if c.change.Password == "" {
		if c.change.Password, err = out.Secret(ctx, "Choose a new password (at least 8 characters)", console.Required()); err != nil {
			return err
		}
	}
	failed, err := validation.Validate(ctx, &c.change)
	if err != nil {
		return err
	}
	if len(failed) > 0 {
		for _, messages := range failed.All() {
			for _, message := range messages {
				out.Error(message)
			}
		}

		return console.Exit(1)
	}

	hashed, err := hash.Make(ctx, c.change.Password)
	if err != nil {
		return err
	}
	// Sessions and remember-me cookies carry a fingerprint of the hash, so
	// every device signed in with the old password is signed out...
	if err := model.Update(ctx, &user, db.Values{"password": hashed}); err != nil {
		return err
	}
	out.Successf("%s signs in with the new password now; every device signed in before is signed out.", user.Email)

	return nil
}
