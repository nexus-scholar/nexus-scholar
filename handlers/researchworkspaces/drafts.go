package researchworkspaces

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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

type draftInput struct {
	ExpectedRevision int             `json:"expected_revision"`
	ExpectedPresence string          `json:"-"`
	TemplateID       string          `json:"template_id"`
	TemplateVersion  string          `json:"template_version"`
	Snapshot         json.RawMessage `json:"snapshot"`
}

func (h Handler) registerDrafts(r *routing.Router) {
	const collection = "/api/v1/research/workspaces/{workspace}/drafts"
	r.Get(collection, h.protect(h.listDrafts))
	r.Limits(web.Limits{Body: 1 << 20}).Post(collection, h.protect(h.createDraft))
	r.Get(collection+"/{draft}", h.protect(h.showDraft))
	r.Limits(web.Limits{Body: 1 << 20}).Patch(collection+"/{draft}", h.protect(h.saveDraft))
}

func (h Handler) listDrafts(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	items, err := h.Store.ListDraftViews(r, actor, r.PathValue("workspace"))
	if err != nil {
		return draftError(err)
	}
	if items == nil {
		items = []workspace.DraftView{}
	}
	return response(map[string]any{"items": items})
}

func (h Handler) showDraft(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	draft, err := h.Store.GetDraftView(r, actor, r.PathValue("workspace"), r.PathValue("draft"))
	if err != nil {
		return draftError(err)
	}
	return response(draft)
}

func (h Handler) createDraft(r *web.Request) *web.Response {
	return h.writeDraft(r, false)
}

func (h Handler) saveDraft(r *web.Request) *web.Response {
	return h.writeDraft(r, true)
}

func (h Handler) writeDraft(r *web.Request, save bool) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return problem(http.StatusUnsupportedMediaType, "JSON_REQUIRED", "", "Send a JSON draft.")
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" || len(key) > 200 {
		return problem(http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REQUIRED", "Idempotency-Key", "Provide an idempotency key of at most 200 bytes.")
	}
	body, err := io.ReadAll(r.Body)
	input, parseErr := decodeDraftInput(body)
	if err != nil || parseErr != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid JSON draft.")
	}
	workspaceID := r.PathValue("workspace")
	var draft workspace.Draft
	if save {
		draft, err = h.Store.SaveDraft(r, actor, workspaceID, r.PathValue("draft"), key, input.ExpectedRevision, input.TemplateID, input.TemplateVersion, input.Snapshot)
	} else {
		draft, err = h.Store.CreateDraftWithExpected(r, actor, workspaceID, key, input.TemplateID, input.TemplateVersion, input.Snapshot, input.ExpectedPresence)
	}
	var stale *workspace.StaleDraftError
	if errors.As(err, &stale) {
		path := "/api/v1/research/workspaces/" + url.PathEscape(workspaceID) + "/drafts/" + url.PathEscape(r.PathValue("draft"))
		return response(map[string]any{"detail": map[string]any{"code": "STALE_DRAFT", "message": "Reload and compare the current draft.", "current_revision": stale.CurrentRevision, "reload_path": path}}).WithStatus(http.StatusConflict)
	}
	if err != nil {
		return draftError(err)
	}
	if !save {
		return response(draft).WithStatus(http.StatusCreated)
	}
	return response(draft)
}

func decodeDraftInput(body []byte) (draftInput, error) {
	var input draftInput
	d := json.NewDecoder(bytes.NewReader(body))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return input, fmt.Errorf("expected object")
	}
	seen := make(map[string]bool)
	fields := make(map[string]json.RawMessage)
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return input, err
		}
		key, ok := token.(string)
		if !ok || seen[key] {
			return input, fmt.Errorf("duplicate or invalid field")
		}
		switch key {
		case "expected_revision", "template_id", "template_version", "snapshot":
		default:
			return input, fmt.Errorf("unknown field")
		}
		seen[key] = true
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return input, err
		}
		fields[key] = value
	}
	if _, err = d.Token(); err != nil {
		return input, err
	}
	if err = d.Decode(new(any)); err != io.EOF {
		return input, fmt.Errorf("expected one object")
	}
	for key, target := range map[string]any{
		"expected_revision": &input.ExpectedRevision,
		"template_id":       &input.TemplateID,
		"template_version":  &input.TemplateVersion,
	} {
		if raw, ok := fields[key]; ok {
			if err = json.Unmarshal(raw, target); err != nil {
				return input, err
			}
		}
	}
	input.Snapshot = fields["snapshot"]
	if raw, ok := fields["expected_revision"]; ok {
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			input.ExpectedPresence = "null"
		} else {
			input.ExpectedPresence = fmt.Sprintf("%d", input.ExpectedRevision)
		}
	}
	return input, nil
}

func draftError(err error) *web.Response {
	var field *inception.Invalid
	if errors.As(err, &field) {
		return problem(http.StatusUnprocessableEntity, "INVALID_DRAFT", field.Field, field.Message)
	}
	if errors.Is(err, workspace.ErrNotFound) {
		return problem(http.StatusNotFound, "DRAFT_NOT_FOUND", "", "Workspace or draft not found.")
	}
	return storageError(err)
}
