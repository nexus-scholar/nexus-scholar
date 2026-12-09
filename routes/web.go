package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/welcome"
	"app/nexus"
)

func Web(route *routing.Router, cfg *config.Config) {
	nexus.RegisterRoutes(route)
	route.Get("/framework", welcome.Show)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
