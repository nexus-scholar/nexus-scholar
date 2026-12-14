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

func reconError(err error) *web.Response {
	var invalid *workspace.ReconInvalid
	var stale *workspace.StaleDraftError
	switch {
	case errors.As(err, &invalid):
		return problem(http.StatusUnprocessableEntity, "INVALID_RECON", invalid.Field, invalid.Message)
	case errors.As(err, &stale):
		return problem(http.StatusConflict, "STALE_DRAFT", "draft_revision", "Reload and compare the current draft.")
	case errors.Is(err, workspace.ErrReconSessionActive):
		return problem(http.StatusConflict, "RECON_SESSION_ACTIVE", "", "A current recon session already exists for this draft revision.")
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
