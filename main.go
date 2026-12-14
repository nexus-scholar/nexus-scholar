package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	laravel "go.laravel.com"

	"app/bootstrap"
	"app/internal/ai"
	"app/internal/assistance"
	"app/internal/desktop"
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

// launch runs the research app. A second launch reopens the UI of the instance
// that holds the data root's lock instead of failing on it. Without a browser
// it binds NEXUS_RESEARCH_PORT (default 18749) and prints a one-time launch URL
// instead.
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
		if errors.Is(err, instance.ErrAlreadyRunning) && instance.Reopen(root, localauth.OpenBrowser) == nil {
			fmt.Println("Nexus Scholar is already running; opened its UI in your browser.")
			return nil
		}
		return err
	}
	defer guard.Release()
	defer func() { _ = instance.RemoveRecord(root) }()
	store, err := workspace.Open(root)
	if err != nil {
		return err
	}
	defer store.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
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
	if !open {
		port := os.Getenv("NEXUS_RESEARCH_PORT")
		if port == "" {
			port = "18749"
		}
		return localauth.ServeLocal(ctx, "127.0.0.1:"+port, actor, handler)
	}

	ready := make(chan *localauth.Boundary, 1)
	serveErr := make(chan error, 1)
	go func() {
		err := localauth.Serve(ctx, actor, handler, func(boundary *localauth.Boundary) {
			ready <- boundary
		})
		serveErr <- err
		cancel()
	}()
	var boundary *localauth.Boundary
	select {
	case boundary = <-ready:
	case err := <-serveErr:
		return err
	}
	record := instance.Record{PID: os.Getpid(), URL: boundary.ReopenURL(), StartedAt: time.Now().UTC()}
	if err := instance.WriteRecord(root, record); err != nil {
		fmt.Fprintln(os.Stderr, "Nexus could not record the running instance:", err)
	}
	actions := desktop.Actions{
		Open: func() error {
			token, err := boundary.IssueLaunch()
			if err != nil {
				return err
			}
			return localauth.OpenBrowser(boundary.URL() + "/research/launch#" + token)
		},
		Quit: cancel,
	}
	if err := desktop.Run(ctx, "Nexus Scholar", actions); err != nil && !errors.Is(err, desktop.ErrUnavailable) {
		fmt.Fprintln(os.Stderr, "Nexus tray unavailable:", err)
	}

	return <-serveErr
}
