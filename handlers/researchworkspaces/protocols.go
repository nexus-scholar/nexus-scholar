package researchworkspaces

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"app/internal/inception"
	"app/internal/localauth"
	"app/internal/workspace"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func (h Handler) registerProtocols(r *routing.Router) {
	const draft = "/api/v1/research/workspaces/{workspace}/drafts/{draft}"
	r.Limits(web.Limits{Body: 16 << 10}).Post(draft+"/previews", h.protect(h.createPreview))
	r.Limits(web.Limits{Body: 16 << 10}).Post(draft+"/confirmations", h.protect(h.confirmDraft))
	r.Get("/api/v1/research/workspaces/{workspace}/reviews/{review}/protocols/1", h.protect(h.showProtocol))
}

func (h Handler) createPreview(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	body, failure := commandBody(r)
	if failure != nil {
		return failure
	}
	var input previewInput
	if decodeCommand(body, map[string]any{"expected_revision": &input.ExpectedRevision}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid JSON preview request.")
	}
	if input.ExpectedRevision < 1 {
		return problem(http.StatusUnprocessableEntity, "INVALID_PREVIEW", "expected_revision", "Provide a positive draft revision.")
	}
	preview, err := h.Store.CreatePreview(r, actor, r.PathValue("workspace"), r.PathValue("draft"), input.ExpectedRevision)
	if err != nil {
		return protocolError(r, err)
	}
	return response(preview).WithStatus(http.StatusCreated)
}

func (h Handler) confirmDraft(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	body, failure := commandBody(r)
	if failure != nil {
		return failure
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" || len(key) > 200 {
		return problem(http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REQUIRED", "Idempotency-Key", "Provide an idempotency key of at most 200 bytes.")
	}
	var input confirmationInput
	if decodeCommand(body, map[string]any{"preview_id": &input.PreviewID, "fingerprint": &input.Fingerprint, "acknowledgments": &input.Acknowledgments}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid JSON confirmation request.")
	}
	receipt, err := h.Store.ConfirmDraft(r, actor, r.PathValue("workspace"), r.PathValue("draft"), key, input.PreviewID, input.Fingerprint, input.Acknowledgments)
	if err != nil {
		return protocolError(r, err)
	}
	return response(receipt).WithStatus(http.StatusCreated)
}

func (h Handler) showProtocol(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	protocol, err := h.Store.GetProtocol(r, actor, r.PathValue("workspace"), r.PathValue("review"))
	if err != nil {
		return protocolError(r, err)
	}
	return response(protocol)
}

func commandBody(r *web.Request) ([]byte, *web.Response) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return nil, problem(http.StatusUnsupportedMediaType, "JSON_REQUIRED", "", "Send a JSON request.")
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid JSON request.")
	}
	return body, nil
}

func protocolError(r *web.Request, err error) *web.Response {
	var stale *workspace.StaleDraftError
	if errors.As(err, &stale) {
		path := "/api/v1/research/workspaces/" + url.PathEscape(r.PathValue("workspace")) + "/drafts/" + url.PathEscape(r.PathValue("draft"))
		return response(map[string]any{"detail": map[string]any{"code": "STALE_DRAFT", "message": "Reload and compare the current draft.", "current_revision": stale.CurrentRevision, "reload_path": path}}).WithStatus(http.StatusConflict)
	}
	var staleBinding *workspace.StaleBindingError
	if errors.As(err, &staleBinding) {
		return staleBindingError(staleBinding)
	}
	var invalid *inception.Invalid
	switch {
	case errors.As(err, &invalid):
		return problem(http.StatusUnprocessableEntity, "INVALID_PROTOCOL", invalid.Field, invalid.Message)
	case errors.Is(err, workspace.ErrNotFound):
		return problem(http.StatusNotFound, "RESOURCE_NOT_FOUND", "", "Workspace or resource not found.")
	case errors.Is(err, workspace.ErrExpiredPreview):
		return problem(http.StatusConflict, "EXPIRED_PREVIEW", "", "Create a new preview.")
	case errors.Is(err, workspace.ErrPreviewMismatch):
		return problem(http.StatusConflict, "PREVIEW_MISMATCH", "", "The confirmation does not match the preview.")
	case errors.Is(err, workspace.ErrAlreadyConfirmed):
		return problem(http.StatusConflict, "ALREADY_CONFIRMED", "", "This draft has already been confirmed.")
	default:
		return storageError(err)
	}
}
