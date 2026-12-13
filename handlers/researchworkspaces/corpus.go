package researchworkspaces

import (
	"errors"
	"io"
	"net/http"

	"app/internal/corpus"
	"app/internal/localauth"
	"app/internal/workspace"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func (h Handler) registerCorpus(r *routing.Router) {
	const base = "/api/v1/research/workspaces/{workspace}/reviews/{review}/corpus"
	r.Limits(web.Limits{Uploads: workspace.MaxCorpusSourceBytes + (1 << 20), Files: 1, Fields: 8}).
		Post(base+"/sources", h.protect(h.stageCorpusSource))
	r.Get(base+"/sources", h.protect(h.listCorpusSources))
	r.Get(base+"/preview", h.protect(h.previewCorpus))
	r.Limits(web.Limits{Body: 8 << 10}).Post(base+"/discovery-runs", h.protect(h.stageDiscoveryRun))
	r.Limits(web.Limits{Body: 16 << 10}).Post(base+"/accept", h.protect(h.acceptCorpus))
	r.Get(base+"/snapshot", h.protect(h.showCorpusSnapshot))
}

func (h Handler) stageCorpusSource(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	key, failure := assistanceKey(r)
	if failure != nil {
		return failure
	}
	var form struct {
		File  *web.Upload `json:"file"`
		Label string      `json:"label"`
	}
	if err := r.BindInto(&form); err != nil {
		return problem(http.StatusBadRequest, "INVALID_UPLOAD", "", "Send the corpus file and label as multipart form data.")
	}
	if form.File == nil {
		return problem(http.StatusUnprocessableEntity, "CORPUS_FILE_REQUIRED", "file", "Choose a RIS or NBIB file to import.")
	}
	if form.File.Size <= 0 {
		return problem(http.StatusUnprocessableEntity, "CORPUS_FILE_REQUIRED", "file", "Choose a non-empty RIS or NBIB file to import.")
	}
	if form.File.Size > workspace.MaxCorpusSourceBytes {
		return problem(http.StatusRequestEntityTooLarge, "CORPUS_SOURCE_TOO_LARGE", "file", "The corpus file exceeds the 16 MiB limit.")
	}
	file, err := form.File.Open()
	if err != nil {
		return problem(http.StatusBadRequest, "INVALID_UPLOAD", "", "The uploaded corpus file could not be read.")
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, workspace.MaxCorpusSourceBytes+1))
	if err != nil {
		return problem(http.StatusBadRequest, "INVALID_UPLOAD", "", "The uploaded corpus file could not be read.")
	}
	if int64(len(content)) > workspace.MaxCorpusSourceBytes {
		return problem(http.StatusRequestEntityTooLarge, "CORPUS_SOURCE_TOO_LARGE", "file", "The corpus file exceeds the 16 MiB limit.")
	}
	source, err := h.Store.StageSource(r, actor, r.PathValue("workspace"), r.PathValue("review"), key, form.Label, form.File.Name, content)
	if err != nil {
		return corpusError(err)
	}
	return response(source).WithStatus(http.StatusCreated)
}

func (h Handler) listCorpusSources(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	items, err := h.Store.ListCorpusSources(r, actor, r.PathValue("workspace"), r.PathValue("review"))
	if err != nil {
		return corpusError(err)
	}
	if items == nil {
		items = []workspace.CorpusSource{}
	}
	return response(map[string]any{"items": items})
}

func (h Handler) previewCorpus(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	preview, err := h.Store.PreviewCorpus(r, actor, r.PathValue("workspace"), r.PathValue("review"))
	if err != nil {
		return corpusError(err)
	}
	return response(preview)
}

func (h Handler) stageDiscoveryRun(r *web.Request) *web.Response {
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
	var input struct {
		DiscoveryRunID string `json:"discovery_run_id"`
		Label          string `json:"label"`
	}
	if decodeCommand(body, map[string]any{"discovery_run_id": &input.DiscoveryRunID, "label": &input.Label}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid discovery handoff request.")
	}
	if input.DiscoveryRunID == "" {
		return problem(http.StatusUnprocessableEntity, "DISCOVERY_RUN_REQUIRED", "discovery_run_id", "Provide the discovery run to stage.")
	}
	source, err := h.Store.StageDiscoveryRun(r, actor, r.PathValue("workspace"), r.PathValue("review"), input.DiscoveryRunID, key, input.Label)
	if err != nil {
		return corpusError(err)
	}
	return response(source).WithStatus(http.StatusCreated)
}

func (h Handler) acceptCorpus(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	key, failure := assistanceKey(r)
	if failure != nil {
		return failure
	}
	body, failureResp := commandBody(r)
	if failureResp != nil {
		return failureResp
	}
	if len(body) > 0 && decodeCommand(body, map[string]any{}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid corpus acceptance request.")
	}
	snapshot, err := h.Store.AcceptCorpus(r, actor, r.PathValue("workspace"), r.PathValue("review"), key)
	if err != nil {
		return corpusError(err)
	}
	return response(snapshot).WithStatus(http.StatusCreated)
}

func (h Handler) showCorpusSnapshot(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	snapshot, err := h.Store.GetCorpusSnapshot(r, actor, r.PathValue("workspace"), r.PathValue("review"))
	if err != nil {
		return corpusError(err)
	}
	return response(snapshot)
}

func corpusError(err error) *web.Response {
	var invalid *workspace.CorpusInvalid
	switch {
	case errors.As(err, &invalid):
		return problem(http.StatusUnprocessableEntity, "INVALID_CORPUS", invalid.Field, invalid.Message)
	case errors.Is(err, workspace.ErrCorpusAlreadyAccepted):
		return problem(http.StatusConflict, "CORPUS_ALREADY_ACCEPTED", "", "The corpus for this review has already been accepted; staged sources are frozen.")
	case errors.Is(err, workspace.ErrCorpusReviewNotConfirmed):
		return problem(http.StatusConflict, "REVIEW_NOT_CONFIRMED", "", "Confirm the protocol for this review before importing a corpus.")
	case errors.Is(err, workspace.ErrCorpusNotAccepted):
		return problem(http.StatusNotFound, "CORPUS_NOT_ACCEPTED", "", "No corpus has been accepted for this review yet.")
	case errors.Is(err, workspace.ErrCorpusDiscoveryScope):
		return problem(http.StatusConflict, "DISCOVERY_SCOPE_MISMATCH", "", "This discovery run is not bound to the review's confirmed protocol.")
	case errors.Is(err, workspace.ErrCorpusDiscoveryNotReady):
		return problem(http.StatusConflict, "DISCOVERY_RUN_NOT_STAGEABLE", "", "Only a finished, non-cancelled discovery run can be staged.")
	case errors.Is(err, workspace.ErrCorpusDiscoveryEmpty):
		return problem(http.StatusUnprocessableEntity, "DISCOVERY_RUN_EMPTY", "", "The discovery run returned no records.")
	case errors.Is(err, workspace.ErrCorpusTooLarge):
		return problem(http.StatusRequestEntityTooLarge, "CORPUS_SOURCE_TOO_LARGE", "file", "The corpus file exceeds the 16 MiB limit.")
	case errors.Is(err, workspace.ErrCorpusEmpty):
		return problem(http.StatusUnprocessableEntity, "CORPUS_EMPTY", "", "Stage at least one corpus source before accepting.")
	case errors.Is(err, corpus.ErrInvalidUTF8):
		return problem(http.StatusUnprocessableEntity, "CORPUS_INVALID_ENCODING", "file", "The corpus file is not valid UTF-8.")
	case errors.Is(err, corpus.ErrFormatMismatch):
		return problem(http.StatusUnprocessableEntity, "CORPUS_FORMAT_MISMATCH", "file", "The file content does not match its extension; expected matching RIS or NBIB content.")
	case errors.Is(err, corpus.ErrInvalidFormat):
		return problem(http.StatusUnprocessableEntity, "CORPUS_INVALID_FORMAT", "file", "The file is not a recognised RIS or NBIB export.")
	case errors.Is(err, workspace.ErrConflict):
		return problem(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "", "The operation conflicts with an existing request.")
	case errors.Is(err, workspace.ErrNotFound):
		return problem(http.StatusNotFound, "RESOURCE_NOT_FOUND", "", "Workspace or resource not found.")
	default:
		return storageError(err)
	}
}
