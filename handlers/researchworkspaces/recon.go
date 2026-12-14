package researchworkspaces

import (
	"errors"
	"net/http"
	"strings"

	"app/internal/localauth"
	"app/internal/workspace"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func (h Handler) registerRecon(r *routing.Router) {
	const base = "/api/v1/research/workspaces/{workspace}/recon"
	r.Limits(web.Limits{Body: 16 << 10}).Post(base+"/sessions", h.protect(h.storeReconSession))
	r.Get(base+"/sessions/{session}", h.protect(h.showReconSession))
	r.Limits(web.Limits{Body: 8 << 10}).Post(base+"/sessions/{session}/distillations", h.protect(h.storeReconDistillation))
	r.Limits(web.Limits{Body: 8 << 10}).Post(base+"/sessions/{session}/bindings", h.protect(h.storeReconBinding))
	r.Get(base+"/sessions/{session}/bindings", h.protect(h.showReconBinding))
}

type reconSessionInput struct {
	DraftID        string `json:"draft_id"`
	DraftRevision  int    `json:"draft_revision"`
	DiscoveryRunID string `json:"discovery_run_id"`
}

func (h Handler) storeReconSession(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	body, failure := commandBody(r)
	if failure != nil {
		return failure
	}
	var input reconSessionInput
	if decodeCommand(body, map[string]any{
		"draft_id": &input.DraftID, "draft_revision": &input.DraftRevision, "discovery_run_id": &input.DiscoveryRunID,
	}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid recon session request.")
	}
	if strings.TrimSpace(input.DraftID) == "" || input.DraftRevision < 1 || strings.TrimSpace(input.DiscoveryRunID) == "" {
		return problem(http.StatusUnprocessableEntity, "INVALID_RECON", "draft_revision", "Provide a draft, its revision and a completed discovery run.")
	}
	session, err := h.Store.FreezeReconSession(r, actor, r.PathValue("workspace"), input.DraftID, input.DraftRevision, input.DiscoveryRunID)
	if err != nil {
		return reconError(err)
	}
	status := http.StatusCreated
	if session.Replayed {
		status = http.StatusOK
	}
	resp := response(session).WithStatus(status)
	if session.Replayed {
		resp = resp.WithHeader("X-Idempotency-Replayed", "true")
	}
	return resp
}

func (h Handler) showReconSession(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	session, err := h.Store.GetReconSession(r, actor, r.PathValue("workspace"), r.PathValue("session"))
	if err != nil {
		return reconError(err)
	}
	return response(session)
}

func (h Handler) storeReconDistillation(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	session, err := h.Store.DistillReconSession(r, actor, r.PathValue("workspace"), r.PathValue("session"))
	if err != nil {
		return reconError(err)
	}
	return response(session)
}

type reconBindingInput struct {
	Direction      string `json:"direction"`
	Own            string `json:"own"`
	Skip           bool   `json:"skip"`
	AcceptThinPool bool   `json:"accept_thin_pool"`
	BaseUpdatedAt  string `json:"base_updated_at"`
}

func (h Handler) storeReconBinding(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	body, failure := commandBody(r)
	if failure != nil {
		return failure
	}
	var input reconBindingInput
	if decodeCommand(body, map[string]any{
		"direction": &input.Direction, "own": &input.Own, "skip": &input.Skip,
		"accept_thin_pool": &input.AcceptThinPool, "base_updated_at": &input.BaseUpdatedAt,
	}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid recon binding request.")
	}
	if len(input.BaseUpdatedAt) > 200 {
		return problem(http.StatusUnprocessableEntity, "INVALID_RECON", "base_updated_at", "Use at most 200 bytes for the base token.")
	}
	binding, err := h.Store.BindReconDirection(r, actor, r.PathValue("workspace"), r.PathValue("session"), workspace.BindReconInput{
		Direction: input.Direction, Own: input.Own, Skip: input.Skip,
		AcceptThinPool: input.AcceptThinPool, BaseUpdatedAt: input.BaseUpdatedAt,
	})
	if err != nil {
		return reconError(err)
	}
	return response(binding).WithStatus(http.StatusCreated)
}

func (h Handler) showReconBinding(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	binding, err := h.Store.GetReconBinding(r, actor, r.PathValue("workspace"), r.PathValue("session"))
	if err != nil {
		return reconError(err)
	}
	return response(binding)
}

func reconError(err error) *web.Response {
	var invalid *workspace.ReconInvalid
	var stale *workspace.StaleDraftError
	var staleBinding *workspace.StaleBindingError
	var thinPool *workspace.ThinPoolError
	var unknown *workspace.DirectionUnknownError
	switch {
	case errors.As(err, &invalid):
		return problem(http.StatusUnprocessableEntity, "INVALID_RECON", invalid.Field, invalid.Message)
	case errors.As(err, &stale):
		return problem(http.StatusConflict, "STALE_DRAFT", "draft_revision", "Reload and compare the current draft.")
	case errors.As(err, &staleBinding):
		return staleBindingError(staleBinding)
	case errors.As(err, &thinPool):
		return thinPoolError(thinPool)
	case errors.As(err, &unknown):
		return response(map[string]any{"detail": map[string]any{
			"code": "DIRECTION_UNKNOWN", "field": "direction", "message": unknown.Error(),
			"details": map[string]any{"directions": unknown.Directions},
		}}).WithStatus(http.StatusUnprocessableEntity)
	case errors.Is(err, workspace.ErrReconNoDirection):
		return problem(http.StatusUnprocessableEntity, "NO_DIRECTION", "direction", "Choose one of the proposed directions, write your own, or go on without one.")
	case errors.Is(err, workspace.ErrReconSessionActive):
		return problem(http.StatusConflict, "RECON_SESSION_ACTIVE", "", "A current recon session already exists for this draft revision.")
	case errors.Is(err, workspace.ErrReconSessionSuperseded):
		return problem(http.StatusConflict, "RECON_SESSION_SUPERSEDED", "", "This recon session is no longer current; use the latest session of the draft revision.")
	case errors.Is(err, workspace.ErrReconPoolStale):
		return problem(http.StatusConflict, "RECON_POOL_STALE", "", "The frozen pool no longer matches its fingerprint; create a new recon session.")
	case errors.Is(err, workspace.ErrConflict):
		return problem(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "", "The operation conflicts with an existing request.")
	case errors.Is(err, workspace.ErrNotFound):
		return problem(http.StatusNotFound, "RESOURCE_NOT_FOUND", "", "Workspace, recon session or discovery run not found.")
	default:
		return storageError(err)
	}
}

func staleBindingError(err *workspace.StaleBindingError) *web.Response {
	detail := map[string]any{
		"code": "STALE_BINDING", "field": "direction", "reason_code": err.Code,
		"message": "The direction no longer matches the current draft and pool. Choose the direction again.",
	}
	if len(err.Changes) > 0 {
		detail["changes"] = err.Changes
	}
	return response(map[string]any{"detail": detail}).WithStatus(http.StatusConflict)
}

func thinPoolError(err *workspace.ThinPoolError) *web.Response {
	return response(map[string]any{"detail": map[string]any{
		"code": "POOL_TOO_SMALL", "field": "accept_thin_pool",
		"message": "The pool is thin and its directions are often fragments. Widen the search, or confirm that you accept a thin pool.",
		"details": map[string]int{"n_docs": err.NDocs, "floor": err.Floor},
	}}).WithStatus(http.StatusConflict)
}
