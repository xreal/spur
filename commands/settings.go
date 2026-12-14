package commands

import (
	"context"

	laravel "go.laravel.com"
)

// Settings are what the operations commands read from the environment.
// The app's own ClickHouse pool reads one site's rollups at a time, while
// these commands migrate the whole database and count across every site.
type Settings struct {
	ClickHouseURL string
}

func settings(ctx context.Context) Settings {
	return laravel.ServicesOf[Settings](ctx)
}
