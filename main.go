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
	"app/internal/ai"
	"app/internal/assistance"
	"app/internal/instance"
	"app/internal/localauth"
	"app/internal/providers"
	"app/internal/workspace"
)

func main() {
	if len(os.Args) > 1 {
		if os.Args[1] == "research:serve" {
			if err := launch(false); err != nil {
				fmt.Fprintln(os.Stderr, "Nexus research server failed:", err)
				os.Exit(1)
			}
			return
		}
		laravel.Run(bootstrap.Options())
		return
	}
	if err := launch(true); err != nil {
		fmt.Fprintln(os.Stderr, "Nexus launch failed:", err)
		os.Exit(1)
	}
}

// launch runs the research app. Without a browser it binds NEXUS_RESEARCH_PORT
// (default 18749) and prints a one-time launch URL instead.
func launch(open bool) error {
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	root := os.Getenv("NEXUS_DATA_ROOT")
	if root == "" {
		root = filepath.Join(dir, "NexusScholar")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	guard, err := instance.Acquire(root)
	if err != nil {
		return err
	}
	defer guard.Release()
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
	store.SetDiscoveryProviders(providers.New(providers.Config{
		Live: os.Getenv("NEXUS_DISCOVERY") == "live",
		OpenAlexAPIKey: func() string {
			key, _ := store.ResolveAPIKey(ctx, "openalex")
			return key
		},
		SemanticScholarAPIKey: func() string {
			key, _ := store.ResolveAPIKey(ctx, "semantic_scholar")
			return key
		},
		ContactEmail: func() string { return store.ContactEmail(ctx) },
	}))
	aiGateway := ai.NewGateway(ai.GatewayConfig{Connections: store})
	store.SetAssistanceProvider(assistance.NewGatewayProvider(aiGateway))
	var app *laravel.App
	defer func() {
		if app != nil {
			_ = app.Close()
		}
	}()
	handler := func(boundary *localauth.Boundary) (http.Handler, error) {
		var err error
		app, err = laravel.New(bootstrap.ResearchOptions(boundary, store, aiGateway))
		return app, err
	}
	if open {
		return localauth.Serve(ctx, actor, handler)
	}
	port := os.Getenv("NEXUS_RESEARCH_PORT")
	if port == "" {
		port = "18749"
	}
	return localauth.ServeLocal(ctx, "127.0.0.1:"+port, actor, handler)
}
