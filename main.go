package main

import (
	"context"
	"errors"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/web"

	"app/bootstrap"
	"app/services"
)

// main mirrors laravel.Run, adding one step: closing the app's own services
// (the ClickHouse pool) before Laravel closes its pools.
func main() {
	app, err := laravel.New(bootstrap.Options())
	if err == nil {
		ctx := context.Background()
		err = app.Run(ctx)
		_ = services.From(app.Context(ctx)).Close()
		_ = app.Close()
	}

	exit(err)
}

func exit(err error) {
	if err == nil {
		return
	}

	code := 1
	if exit, ok := errors.AsType[*console.ExitError](err); ok {
		code, err = exit.Code, exit.Err
	}
	if err != nil {
		console.New(nil, os.Stdout, os.Stderr).Error(err.Error())
	}
	if panicked, ok := errors.AsType[*web.PanicError](err); ok {
		_, _ = os.Stderr.Write(panicked.Stack)
	}
	os.Exit(code)
}
