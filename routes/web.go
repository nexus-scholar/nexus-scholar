package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/welcome"
)

// Web is the framework starter surface used by the serve entrypoint.
func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/framework", welcome.Show)
	ResearchWeb(route, cfg)
}

// ResearchWeb is the local research shell shared by the launcher and serve.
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
