package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/welcome"
	"app/nexus"
)

// Web is the legacy demo surface used by the serve entrypoint.
func Web(route *routing.Router, cfg *config.Config) {
	nexus.RegisterRoutes(route)
	route.Get("/framework", welcome.Show)
	registerPrototypes(route, cfg)
	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}

// ResearchWeb is the local research shell. It deliberately excludes the legacy
// Nexus demo, which keeps its own session auth and prototype database.
func ResearchWeb(route *routing.Router, cfg *config.Config) {
	registerPrototypes(route, cfg)
	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}

func registerPrototypes(route *routing.Router, cfg *config.Config) {
	if cfg.App.Env == config.Local {
		route.Get("/prototype/inception-chat", func(*web.Request) *web.Response {
			return inertia.Render("InceptionChat", nil)
		})
	}
}
