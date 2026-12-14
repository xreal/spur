package seeders

import (
	"context"

	"go.laravel.com/db"
)

// orbcartDemo connects the OrbCommerce demo shop (Clay & Crema) running
// locally: `pnpm dev` there serves the shop on :5173 and OrbCart's test
// environment on :8797. Safe to run again.
func orbcartDemo(ctx context.Context) error {
	if _, err := db.Table("organizations").InsertOrIgnore(ctx, db.Values{"id": 1, "name": "Clay & Crema"}); err != nil {
		return err
	}

	_, err := db.Table("sites").InsertOrIgnore(ctx, db.Values{
		"id": 1, "organization_id": 1, "name": "Clay & Crema (demo)", "domain": "localhost",
		"public_key": "pk_demo_claycrema", "currency": "EUR", "timezone": "Europe/Berlin", "consent_mode": "cookieless", "environment": "test",
	})
	if err != nil {
		return err
	}

	_, err = db.Table("webhook_endpoints").InsertOrIgnore(ctx, db.Values{
		"site_id": 1, "provider": "orbcart", "jwks_url": "http://localhost:8797/.well-known/jwks.json",
	})
	if err != nil {
		return err
	}

	users, err := db.Table("users").WhereEq("email", "test@example.com").Pluck[int64](ctx, "id")
	for _, user := range users {
		if _, err := db.Table("organization_user").InsertOrIgnore(ctx, db.Values{"user_id": user, "organization_id": 1, "role": "admin"}); err != nil {
			return err
		}
	}

	return err
}
