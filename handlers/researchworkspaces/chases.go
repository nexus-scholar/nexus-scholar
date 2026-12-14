package researchworkspaces

import (
	"errors"
	"net/http"

	"app/internal/citations"
	"app/internal/discovery"
	"app/internal/localauth"
	"app/internal/workspace"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func (h Handler) registerChases(r *routing.Router) {
	const base = "/api/v1/research/workspaces/{workspace}/discovery/chases"
	r.Limits(web.Limits{Body: 64 << 10}).Post(base, h.protect(h.storeChase))
	r.Get(base, h.protect(h.indexChases))
	r.Get(base+"/{chase}", h.protect(h.showChase))
	r.Limits(web.Limits{Body: 8 << 10}).Post(base+"/{chase}/cancellations", h.protect(h.cancelChase))
	r.Get(base+"/{chase}/candidates", h.protect(h.indexChaseCandidates))
	r.Get(base+"/{chase}/edges", h.protect(h.indexChaseEdges))
}

func (h Handler) storeChase(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	key, failure := assistanceKey(r)
	if failure != nil {
		return failure
	}
	options, failure := chaseOptions(r)
	if failure != nil {
		return failure
	}
	run, err := h.Store.StartChaseAsync(r, actor, r.PathValue("workspace"), key, options)
	if err != nil {
		return chaseError(err)
	}
	status := http.StatusAccepted
	if run.Replayed && run.Status != discovery.RunRunning {
		status = http.StatusOK
	}
	resp := response(run).WithStatus(status)
	if run.Replayed {
		resp = resp.WithHeader("X-Idempotency-Replayed", "true")
	}
	return resp
}

func (h Handler) indexChases(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	runs, err := h.Store.ListChases(r, actor, r.PathValue("workspace"), r.URL.Query().Get("scope_id"))
	if err != nil {
		return chaseError(err)
	}
	if runs == nil {
		runs = []workspace.ChaseRun{}
	}
	return response(map[string]any{"items": runs})
}

func (h Handler) showChase(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	withContent := r.URL.Query().Get("content") != "0" && r.URL.Query().Get("content") != "false"
	var run workspace.ChaseRun
	var err error
	if withContent {
		run, err = h.Store.GetChaseRun(r, actor, r.PathValue("workspace"), r.PathValue("chase"))
	} else {
		run, err = h.Store.GetChaseRunSummary(r, actor, r.PathValue("workspace"), r.PathValue("chase"))
	}
	if err != nil {
		return chaseError(err)
	}
	return response(run)
}

func (h Handler) cancelChase(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	run, err := h.Store.CancelChase(r, actor, r.PathValue("workspace"), r.PathValue("chase"))
	if err != nil {
		return chaseError(err)
	}
	return response(run)
}

func (h Handler) indexChaseCandidates(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	offset, limit, failure := pagingQuery(r)
	if failure != nil {
		return failure
	}
	candidates, total, err := h.Store.ListChaseCandidates(r, actor, r.PathValue("workspace"), r.PathValue("chase"), offset, limit)
	if err != nil {
		return chaseError(err)
	}
	if candidates == nil {
		candidates = []citations.Candidate{}
	}
	return response(map[string]any{"items": candidates, "total": total, "offset": offset, "limit": limit})
}

func (h Handler) indexChaseEdges(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	offset, limit, failure := pagingQuery(r)
	if failure != nil {
		return failure
	}
	edges, total, err := h.Store.ListChaseEdges(r, actor, r.PathValue("workspace"), r.PathValue("chase"), offset, limit)
	if err != nil {
		return chaseError(err)
	}
	if edges == nil {
		edges = []citations.Edge{}
	}
	return response(map[string]any{"items": edges, "total": total, "offset": offset, "limit": limit})
}

func chaseOptions(r *web.Request) (workspace.ChaseOptions, *web.Response) {
	body, failure := commandBody(r)
	if failure != nil {
		return workspace.ChaseOptions{}, failure
	}
	var options workspace.ChaseOptions
	if decodeCommand(body, map[string]any{
		"scope": &options.Scope, "seeds": &options.Seeds, "providers": &options.Providers,
		"directions": &options.Directions, "from_year": &options.FromYear, "to_year": &options.ToYear,
		"per_leg_cap": &options.PerLegCap, "limit": &options.Limit, "page_size": &options.PageSize,
	}) != nil {
		return workspace.ChaseOptions{}, problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid citation chase request.")
	}
	return options, nil
}

func chaseError(err error) *web.Response {
	var invalid *workspace.ChaseInvalid
	switch {
	case errors.As(err, &invalid):
		return problem(http.StatusUnprocessableEntity, "INVALID_CHASE", invalid.Field, invalid.Message)
	case errors.Is(err, workspace.ErrChaseRunActive):
		return problem(http.StatusConflict, "CHASE_RUN_ACTIVE", "", "A citation chase with this key is still active.")
	case errors.Is(err, workspace.ErrChaseRunNotRunning):
		return problem(http.StatusConflict, "RUN_NOT_RUNNING", "", "This citation chase is no longer running.")
	case errors.Is(err, workspace.ErrConflict):
		return problem(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "", "The operation conflicts with an existing request.")
	case errors.Is(err, workspace.ErrNotFound):
		return problem(http.StatusNotFound, "RESOURCE_NOT_FOUND", "", "Workspace, scope or citation chase not found.")
	default:
		return storageError(err)
	}
}
