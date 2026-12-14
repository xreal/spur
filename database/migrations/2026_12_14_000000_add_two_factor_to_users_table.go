package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// The secret and the recovery codes are encrypted, as either one signs in.
// two_factor_last_step holds the time step of the last accepted code, so a
// code someone watched being typed can't be used again in its 30 seconds.
func addTwoFactorToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Text("two_factor_secret").Nullable()
		table.Text("two_factor_recovery_codes").Nullable()
		table.Timestamp("two_factor_confirmed_at").Nullable()
		table.BigInteger("two_factor_last_step").Nullable()
	})
}
