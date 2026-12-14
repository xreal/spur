package actions

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/models"
)

// CreateUser stores a new user with their password hashed.
func CreateUser(ctx context.Context, name, email, password string) (models.User, error) {
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return models.User{}, err
	}

	user := models.User{Name: name, Email: email, Password: hashed}

	return user, model.Create(ctx, &user)
}

// JoinTeam makes the user an admin of the organization called team, and
// founds the organization when there is none of that name yet.
func JoinTeam(ctx context.Context, userID int64, team string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		organizationID, err := db.Table("organizations").WhereEq("name", team).OrderBy("id").Value[int64](ctx, "id")
		if db.IsNotFound(err) {
			now := date.Now(ctx)
			organizationID, err = db.Table("organizations").InsertGetID(ctx, db.Values{"name": team, "created_at": now, "updated_at": now})
		}
		if err != nil {
			return err
		}

		_, err = db.Table("organization_user").Upsert(ctx,
			[]db.Values{{"organization_id": organizationID, "user_id": userID, "role": "admin"}},
			[]string{"user_id", "organization_id"}, []string{"role"})

		return err
	})
}
