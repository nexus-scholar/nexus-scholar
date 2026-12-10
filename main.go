package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"

	laravel "go.laravel.com"

	"app/bootstrap"
	"app/internal/localauth"
	"app/internal/workspace"
)

func main() {
	if len(os.Args) > 1 {
		laravel.Run(bootstrap.Options())
		return
	}
	if err := launch(); err != nil {
		fmt.Fprintln(os.Stderr, "Nexus launch failed:", err)
		os.Exit(1)
	}
}

func launch() error {
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	root := os.Getenv("NEXUS_DATA_ROOT")
	if root == "" {
		root = filepath.Join(dir, "NexusScholar")
	}
	store, err := workspace.Open(root)
	if err != nil {
		return err
	}
	defer store.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		return err
	}
	var app *laravel.App
	defer func() {
		if app != nil {
			_ = app.Close()
		}
	}()
	return localauth.Serve(ctx, actor, func(boundary *localauth.Boundary) (http.Handler, error) {
		var err error
		app, err = laravel.New(bootstrap.ResearchOptions(boundary, store))
		return app, err
	})
}
