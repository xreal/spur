package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&CreateUser{},
	&DisableTwoFactor{},
	&ChangePassword{},
	&MigrateClickHouse{},
	&SnapshotDatabase{},
	&Stats{},
}
