package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSitesTables(ctx context.Context) error {
	err := schema.Create(ctx, "organizations", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "sites", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("organization_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("domain").Unique()
		table.String("public_key").Length(64).Unique()
		table.Char("currency").Length(3).Default("EUR")
		table.Enum("consent_mode", "cookieless", "consent", "full").Default("consent")
		table.SmallInteger("retention_days").Default(90)
		table.Timestamps()
	})
}
