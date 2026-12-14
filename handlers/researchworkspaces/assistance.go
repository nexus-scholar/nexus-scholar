package researchworkspaces

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"app/internal/inception"
	"app/internal/localauth"
	"app/internal/workspace"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func (h Handler) registerAssistance(r *routing.Router) {
	const collection = "/api/v1/research/workspaces/{workspace}/drafts/{draft}/assistance-runs"
	const prompts = "/api/v1/research/workspaces/{workspace}/drafts/{draft}/assistance-prompts"
	r.Limits(web.Limits{Body: 64 << 10}).Post(collection, h.protect(h.createAssistanceRun))
	r.Limits(web.Limits{Body: 64 << 10}).Post(prompts, h.protect(h.renderAssistancePrompt))
	r.Get(collection, h.protect(h.listAssistanceRuns))
	r.Get(collection+"/{run}", h.protect(h.showAssistanceRun))
	r.Limits(web.Limits{Body: 16 << 10}).Post(collection+"/{run}/cancellations", h.protect(h.cancelAssistanceRun))
	r.Limits(web.Limits{Body: 64 << 10}).Post(collection+"/{run}/decisions", h.protect(h.applyAssistanceDecisions))
	r.Limits(web.Limits{Body: inception.MaxAssistanceOutputBytes + (64 << 10)}).Post(collection+"/import", h.protect(h.importAssistanceRun))
}

func assistanceKey(r *web.Request) (string, *web.Response) {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" || len(key) > 200 {
		return "", problem(http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REQUIRED", "Idempotency-Key", "Provide an idempotency key of at most 200 bytes.")
	}
	return key, nil
}

func (h Handler) createAssistanceRun(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	key, failure := assistanceKey(r)
	if failure != nil {
		return failure
	}
	body, failure := commandBody(r)
	if failure != nil {
		return failure
	}
	var input workspace.AssistanceRunInput
	if decodeCommand(body, map[string]any{"brief": &input.Brief, "selected_fields": &input.SelectedFields, "locked_fields": &input.LockedFields, "evidence_ids": &input.EvidenceIDs}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid assistance run request.")
	}
	run, err := h.Store.CreateAssistanceRun(r, actor, r.PathValue("workspace"), r.PathValue("draft"), key, input)
	if err != nil {
		return assistanceError(r, err)
	}
	return response(run).WithStatus(http.StatusCreated)
}

func (h Handler) renderAssistancePrompt(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	body, failure := commandBody(r)
	if failure != nil {
		return failure
	}
	var input workspace.AssistanceRunInput
	if decodeCommand(body, map[string]any{"brief": &input.Brief, "selected_fields": &input.SelectedFields, "locked_fields": &input.LockedFields, "evidence_ids": &input.EvidenceIDs}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid assistance prompt request.")
	}
	prompt, err := h.Store.RenderAssistancePrompt(r, actor, r.PathValue("workspace"), r.PathValue("draft"), input)
	if err != nil {
		return assistanceError(r, err)
	}
	return response(prompt)
}

func (h Handler) importAssistanceRun(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	key, failure := assistanceKey(r)
	if failure != nil {
		return failure
	}
	body, failure := commandBody(r)
	if failure != nil {
		return failure
	}
	var input workspace.AssistanceImportInput
	if decodeCommand(body, map[string]any{"provider_label": &input.ProviderLabel, "output": &input.Output}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid assistance import request.")
	}
	run, err := h.Store.ImportAssistanceRun(r, actor, r.PathValue("workspace"), r.PathValue("draft"), key, input)
	if err != nil {
		return assistanceError(r, err)
	}
	return response(run).WithStatus(http.StatusCreated)
}

func (h Handler) listAssistanceRuns(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	items, err := h.Store.ListAssistanceRuns(r, actor, r.PathValue("workspace"), r.PathValue("draft"))
	if err != nil {
		return assistanceError(r, err)
	}
	if items == nil {
		items = []workspace.AssistanceRun{}
	}
	return response(map[string]any{"items": items})
}

func (h Handler) showAssistanceRun(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	run, err := h.Store.GetAssistanceRun(r, actor, r.PathValue("workspace"), r.PathValue("draft"), r.PathValue("run"))
	if err != nil {
		return assistanceError(r, err)
	}
	return response(run)
}

func (h Handler) cancelAssistanceRun(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	body, failure := commandBody(r)
	if failure != nil {
		return failure
	}
	if len(strings.TrimSpace(string(body))) > 0 && strings.TrimSpace(string(body)) != "{}" && decodeCommand(body, map[string]any{}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid cancellation request.")
	}
	run, err := h.Store.CancelAssistanceRun(r, actor, r.PathValue("workspace"), r.PathValue("draft"), r.PathValue("run"))
	if err != nil {
		return assistanceError(r, err)
	}
	return response(run)
}

func (h Handler) applyAssistanceDecisions(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	key, failure := assistanceKey(r)
	if failure != nil {
		return failure
	}
	body, failure := commandBody(r)
	if failure != nil {
		return failure
	}
	cmd, err := inception.DecodeDecisionCommand(body)
	if err != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid decision command.")
	}
	receipt, err := h.Store.ApplyAssistanceDecisions(r, actor, r.PathValue("workspace"), r.PathValue("draft"), r.PathValue("run"), key, cmd)
	if err != nil {
		return assistanceError(r, err)
	}
	return response(receipt)
}

func assistanceError(r *web.Request, err error) *web.Response {
	var stale *workspace.StaleDraftError
	if errors.As(err, &stale) {
		path := "/api/v1/research/workspaces/" + url.PathEscape(r.PathValue("workspace")) + "/drafts/" + url.PathEscape(r.PathValue("draft"))
		return response(map[string]any{"detail": map[string]any{"code": "STALE_DRAFT", "message": "Reload and compare the current draft.", "current_revision": stale.CurrentRevision, "reload_path": path}}).WithStatus(http.StatusConflict)
	}
	var invalid *inception.Invalid
	switch {
	case errors.As(err, &invalid):
		return problem(http.StatusUnprocessableEntity, "INVALID_ASSISTANCE", invalid.Field, invalid.Message)
	case errors.Is(err, inception.ErrProposalBlocked):
		return problem(http.StatusUnprocessableEntity, "PROPOSAL_BLOCKED", "", "A blocked proposal cannot be applied.")
	case errors.Is(err, inception.ErrStaleBaseRevision):
		return problem(http.StatusConflict, "STALE_DRAFT", "", "The decision is based on a stale draft revision.")
	case errors.Is(err, workspace.ErrAssistanceRunCancelled):
		return problem(http.StatusConflict, "RUN_CANCELLED", "", "This assistance run was cancelled; its proposals cannot be applied.")
	case errors.Is(err, workspace.ErrAssistanceRunFailed):
		return problem(http.StatusConflict, "RUN_FAILED", "", "This assistance run failed; its proposals cannot be applied.")
	case errors.Is(err, workspace.ErrAssistanceRunNotReady):
		return problem(http.StatusConflict, "RUN_NOT_READY", "", "This assistance run has not finished.")
	case errors.Is(err, workspace.ErrAssistanceRunAlreadyDecided):
		return problem(http.StatusConflict, "RUN_ALREADY_DECIDED", "", "This assistance run has already been decided; start a new run to decide its proposals again.")
	case errors.Is(err, workspace.ErrAssistanceImportTooLarge):
		return problem(http.StatusRequestEntityTooLarge, "INVALID_PROVIDER_OUTPUT", "output", "The pasted response exceeds the maximum size; paste a shorter response.")
	case errors.Is(err, workspace.ErrAssistanceImportMalformed):
		return problem(http.StatusUnprocessableEntity, "INVALID_PROVIDER_OUTPUT", "output", "The pasted response does not contain one valid JSON response object. Paste the model response again.")
	case errors.Is(err, workspace.ErrAssistanceRunConflict):
		return problem(http.StatusConflict, "ASSISTANCE_RUN_CONFLICT", "", "An active assistance run already exists for this draft, or the run cannot be changed.")
	case errors.Is(err, workspace.ErrConflict):
		return problem(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "", "The operation conflicts with an existing request.")
	case errors.Is(err, workspace.ErrNotFound):
		return problem(http.StatusNotFound, "RESOURCE_NOT_FOUND", "", "Workspace or resource not found.")
	default:
		return storageError(err)
	}
}
