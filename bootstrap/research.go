package bootstrap

import (
	"net/http"

	"app/internal/ai"
	"app/internal/localauth"
	"app/internal/workspace"
	"app/routes"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/routing"
)

// ResearchOptions constructs the same isolated web application as the launcher.
func ResearchOptions(boundary *localauth.Boundary, store *workspace.Store, aiGateway *ai.Gateway) laravel.Options {
	options := Options()
	options.Routes = laravel.Routes{Web: func(router *routing.Router, cfg *config.Config) {
		routes.ResearchWeb(router, cfg)
		routes.Research(router, boundary, store, aiGateway)
	}, API: routes.API, Channels: routes.Channels, Health: "/up"}
	options.Configure = func(cfg *config.Config, _ *config.Env) {
		cfg.App.URL = boundary.URL()
		cfg.App.Key = crypt.GenerateKey(cfg.App.Cipher)
		cfg.App.PreviousKeys = nil
		cfg.Session.Driver = "memory"
		cfg.Session.HTTPOnly = true
		cfg.Session.SameSite = http.SameSiteStrictMode
		cfg.Session.Domain = ""
		cfg.App.Debug = false
	}
	return options
}
