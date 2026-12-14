package routes

import (
	"app/handlers/researchworkspaces"
	"app/internal/ai"
	"app/internal/localauth"

	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// Research registers the local-only surface on a web router with sessions and
// CSRF enabled. The launcher supplies the process-bound security boundary and
// the AI gateway the settings surface reports on.
func Research(route *routing.Router, boundary *localauth.Boundary, store researchworkspaces.Store, aiGateway *ai.Gateway) {
	route.Get("/research/launch", boundary.LaunchPage)
	route.Post("/research/launch/exchange", boundary.Exchange)
	route.Get("/research/reopen", boundary.ReopenPage)
	route.Post("/research/reopen/exchange", boundary.ReopenExchange)
	route.Get("/research", func(r *web.Request) *web.Response {
		return boundary.Handle(r, func(*web.Request) *web.Response {
			return inertia.Render("Research", nil)
		})
	})
	researchworkspaces.Handler{Store: store, Security: boundary, AI: aiGateway}.Register(route)
}
