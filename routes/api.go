package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/internal/version"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", versionInfo)
}

func versionInfo(*web.Request) *web.Response {
	return web.JSON(map[string]string{
		"app":     version.Version,
		"commit":  version.Commit,
		"laravel": laravel.Version,
	})
}
