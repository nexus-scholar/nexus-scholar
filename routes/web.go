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

func Web(route *routing.Router, cfg *config.Config) {
	nexus.RegisterRoutes(route)
	route.Get("/framework", welcome.Show)
	if cfg.App.Env == config.Local {
		route.Get("/prototype/inception-chat", func(*web.Request) *web.Response {
			return inertia.Render("InceptionChat", nil)
		})
	}

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
