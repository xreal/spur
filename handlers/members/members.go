// Package members shows who sees a site: everyone on its organization's
// team, and to admins the invitations still open, with their links. Admins change roles and
// remove members, but never the last admin, so a team always has someone
// who can invite.
package members

import (
	"context"
	"errors"
	"net/http"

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

type Member struct {
	ID    int64      `json:"id"`
	Name  string     `json:"name"`
	Email string     `json:"email"`
	Role  admin.Role `json:"role"`
}

// Invitation is an open invitation as admins see it, with the link its
// email carries; an expired one stays listed so it can be sent again.
type Invitation struct {
	models.Invitation
	Expired bool   `json:"expired"`
	Link    string `json:"link"`
}

func Index(r *web.Request) *web.Response {
	scope := admin.From(r)
	organization := scope.Site.OrganizationID
	team, err := db.Table("organizations").WhereEq("id", organization).Value[string](r, "name")
	if err != nil {
		return web.Fail(err)
	}
	members, err := db.Table("users").
		Join("organization_user", "organization_user.user_id", "=", "users.id").
		WhereEq("organization_user.organization_id", organization).
		Select("users.id", "users.name", "users.email", "organization_user.role").
		OrderBy("users.name").OrderBy("users.id").
		Get[Member](r)
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{"team": team, "members": members, "you": models.CurrentUser(r).ID}
	if scope.Manages() {
		props["invitations"], err = openInvitations(r, organization)
		if err != nil {
			return web.Fail(err)
		}
		props["sendsEmail"] = actions.SendsEmail(r)
	}

	return inertia.Render("Team", props)
}

type roleForm struct {
	Role admin.Role `json:"role"`
}

func (f *roleForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Role, rule.Required, rule.In(admin.Admin, admin.Member)))
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[roleForm]()
	if err != nil {
		return web.Fail(err)
	}

	err = changeMembership(r, func(ctx context.Context, m membership) error {
		if form.Role == admin.Member && m.lastAdmin() {
			return errLastAdmin
		}
		_, err := m.row.Update(ctx, db.Values{"role": form.Role})

		return err
	})
	if errors.Is(err, errLastAdmin) {
		return web.Invalid("role", "The team needs an admin. Make someone else an admin first.")
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Destroy removes a member from the organization, and so from all of its
// sites. Whoever removes themselves lands where their remaining sites are.
func Destroy(r *web.Request) *web.Response {
	err := changeMembership(r, func(ctx context.Context, m membership) error {
		if m.lastAdmin() {
			return errLastAdmin
		}
		_, err := m.row.Delete(ctx)

		return err
	})
	if errors.Is(err, errLastAdmin) {
		return web.Invalid("member", "The last admin can't leave the team. Make someone else an admin first.")
	}
	if err != nil {
		return web.Fail(err)
	}

	if member, _ := r.PathInt("member"); member == models.CurrentUser(r).ID {
		return web.Redirect("/admin")
	}

	return web.Back()
}

var errLastAdmin = errors.New("members: the last admin stays")

// membership is the organization_user row a route names, with the
// organization's admins as they stand.
type membership struct {
	row    *db.Query
	user   int64
	admins []int64
}

func (m membership) lastAdmin() bool {
	return len(m.admins) == 1 && m.admins[0] == m.user
}

var notFound = &web.Error{Status: http.StatusNotFound}

// changeMembership runs change in a transaction that holds the
// organization's admins, so two admins demoting each other at once can't
// leave the team without one. A member of another organization is a 404.
func changeMembership(r *web.Request, change func(ctx context.Context, m membership) error) error {
	user, err := r.PathInt("member")
	if err != nil {
		return notFound
	}
	organization := admin.From(r).Site.OrganizationID

	return db.Transaction(r, func(ctx context.Context) error {
		admins, err := db.Table("organization_user").
			WhereEq("organization_id", organization).
			WhereEq("role", admin.Admin).
			LockForUpdate().
			Pluck[int64](ctx, "user_id")
		if err != nil {
			return err
		}
		row := db.Table("organization_user").WhereEq("organization_id", organization).WhereEq("user_id", user)
		belongs, err := row.Exists(ctx)
		if err != nil {
			return err
		}
		if !belongs {
			return notFound
		}

		return change(ctx, membership{row: row, user: user, admins: admins})
	})
}

func openInvitations(r *web.Request, organization int64) ([]Invitation, error) {
	open, err := model.Query[models.Invitation]().
		WhereEq("organization_id", organization).
		WhereNull("accepted_at").
		OrderByDesc("created_at").OrderByDesc("id").
		Get(r)
	if err != nil {
		return nil, err
	}

	now := date.Now(r)
	invitations := make([]Invitation, len(open))
	for i, invitation := range open {
		link, err := actions.InvitationLink(r, invitation)
		if err != nil {
			return nil, err
		}
		invitations[i] = Invitation{Invitation: invitation, Expired: invitation.Expired(now), Link: link}
	}

	return invitations, nil
}
