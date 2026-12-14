package commands

import (
	"context"
	"flag"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/actions"
	"app/models"
)

// CreateUser adds a user from the command line: for installations set up
// by script, and for a second admin before anyone can invite them.
type CreateUser struct {
	user newUser
	team string
}

type newUser struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (u *newUser) Rules() validation.Rules {
	return validation.For(u,
		rule.Field(&u.Name, rule.Required, rule.Max(255)),
		rule.Field(&u.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]()),
		rule.Field(&u.Password, rule.Required, rule.Min(8), hash.Password),
	)
}

func (*CreateUser) Name() string { return "user:create" }

func (*CreateUser) Description() string { return "Create a user, optionally as an admin of a team" }

func (c *CreateUser) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.user.Name, "name", "", "The user's `name`")
	flags.StringVar(&c.user.Email, "email", "", "The user's email `address`")
	flags.StringVar(&c.user.Password, "password", "", "The user's `password`; leave it out to type it unseen")
	flags.StringVar(&c.team, "team", "", "Make the user an admin of this `team`, founding it if there is none")
}

func (c *CreateUser) Run(ctx context.Context, out *console.Console) error {
	if err := c.ask(ctx, out); err != nil {
		return err
	}
	c.user.Email = strings.ToLower(strings.TrimSpace(c.user.Email))

	failed, err := validation.Validate(ctx, &c.user)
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

	user, err := actions.CreateUser(ctx, c.user.Name, c.user.Email, c.user.Password)
	if err != nil {
		return err
	}
	if c.team == "" {
		out.Successf("Created %s.", user.Email)

		return nil
	}
	if err := actions.JoinTeam(ctx, user.ID, c.team); err != nil {
		return err
	}
	out.Successf("Created %s as an admin of %s.", user.Email, c.team)

	return nil
}

// ask prompts for what the flags left out; the password never echoes.
func (c *CreateUser) ask(ctx context.Context, out *console.Console) (err error) {
	if c.user.Name == "" {
		if c.user.Name, err = out.Ask(ctx, "What is the user's name?", console.Required()); err != nil {
			return err
		}
	}
	if c.user.Email == "" {
		if c.user.Email, err = out.Ask(ctx, "What is their email address?", console.Required()); err != nil {
			return err
		}
	}
	if c.user.Password == "" {
		c.user.Password, err = out.Secret(ctx, "Choose a password (at least 8 characters)", console.Required())
	}

	return err
}
