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

func (h Handler) registerScreening(r *routing.Router) {
	const base = "/api/v1/research/workspaces/{workspace}/reviews/{review}/corpus"
	r.Limits(web.Limits{Body: 16 << 10}).Post(base+"/screening-batches", h.protect(h.createScreeningBatch))
	r.Get(base+"/screening-batches/{batch}", h.protect(h.showScreeningBatch))
	r.Limits(web.Limits{Body: 16 << 10}).Post(base+"/screening-batches/{batch}/studies/{study}/votes", h.protect(h.castScreeningVote))
	r.Limits(web.Limits{Body: 16 << 10}).Post(base+"/screening-batches/{batch}/studies/{study}/adjudications", h.protect(h.adjudicateScreening))
	r.Limits(web.Limits{Body: 16 << 10}).Post(base+"/screening-batches/{batch}/collect", h.protect(h.collectScreening))
	r.Get(base+"/screening-batches/{batch}/collection", h.protect(h.showScreeningCollection))
}

func screeningKey(r *web.Request) (string, *web.Response) {
	return assistanceKey(r)
}

func (h Handler) createScreeningBatch(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	key, failure := screeningKey(r)
	if failure != nil {
		return failure
	}
	body, failureResp := commandBody(r)
	if failureResp != nil {
		return failureResp
	}
	if len(strings.TrimSpace(string(body))) > 0 && strings.TrimSpace(string(body)) != "{}" && decodeCommand(body, map[string]any{}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid screening batch request.")
	}
	batch, err := h.Store.CreateScreeningBatch(r, actor, r.PathValue("workspace"), r.PathValue("review"), key)
	if err != nil {
		return screeningError(r, err)
	}
	return response(batch).WithStatus(http.StatusCreated)
}

func (h Handler) showScreeningBatch(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	seat := strings.TrimSpace(r.URL.Query().Get("seat"))
	adjudicator := r.URL.Query().Get("adjudicator") == "1" || r.URL.Query().Get("adjudicator") == "true"
	batch, err := h.Store.GetScreeningBatch(r, actor, r.PathValue("workspace"), r.PathValue("review"), r.PathValue("batch"), seat, adjudicator)
	if err != nil {
		return screeningError(r, err)
	}
	return response(batch)
}

func (h Handler) castScreeningVote(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	key, failure := screeningKey(r)
	if failure != nil {
		return failure
	}
	body, failureResp := commandBody(r)
	if failureResp != nil {
		return failureResp
	}
	var input workspace.ScreeningVoteInput
	if decodeCommand(body, map[string]any{
		"seat": &input.Seat, "outcome": &input.Outcome, "reason_code": &input.ReasonCode,
		"note": &input.Note, "supersedes_id": &input.SupersedesID,
		"protocol_fingerprint": &input.ProtocolFingerprint, "snapshot_fingerprint": &input.SnapshotFingerprint,
	}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid screening vote.")
	}
	event, err := h.Store.CastVote(r, actor, r.PathValue("workspace"), r.PathValue("review"), r.PathValue("batch"), r.PathValue("study"), key, input)
	if err != nil {
		return screeningError(r, err)
	}
	return response(event).WithStatus(http.StatusCreated)
}

func (h Handler) adjudicateScreening(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	key, failure := screeningKey(r)
	if failure != nil {
		return failure
	}
	body, failureResp := commandBody(r)
	if failureResp != nil {
		return failureResp
	}
	var input workspace.ScreeningAdjudicationInput
	if decodeCommand(body, map[string]any{
		"seat": &input.Seat, "outcome": &input.Outcome, "reason_code": &input.ReasonCode,
		"note": &input.Note, "parent_ids": &input.ParentIDs, "parent_event_ids": &input.ParentIDs,
		"protocol_fingerprint": &input.ProtocolFingerprint, "snapshot_fingerprint": &input.SnapshotFingerprint,
	}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid screening adjudication.")
	}
	event, err := h.Store.Adjudicate(r, actor, r.PathValue("workspace"), r.PathValue("review"), r.PathValue("batch"), r.PathValue("study"), key, input)
	if err != nil {
		return screeningError(r, err)
	}
	return response(event).WithStatus(http.StatusCreated)
}

func (h Handler) collectScreening(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	key, failure := screeningKey(r)
	if failure != nil {
		return failure
	}
	body, failureResp := commandBody(r)
	if failureResp != nil {
		return failureResp
	}
	if len(strings.TrimSpace(string(body))) > 0 && strings.TrimSpace(string(body)) != "{}" && decodeCommand(body, map[string]any{}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid screening collect request.")
	}
	collection, err := h.Store.Collect(r, actor, r.PathValue("workspace"), r.PathValue("review"), r.PathValue("batch"), key)
	if err != nil {
		return screeningError(r, err)
	}
	return response(collection).WithStatus(http.StatusCreated)
}

func (h Handler) showScreeningCollection(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	collection, err := h.Store.GetScreeningCollection(r, actor, r.PathValue("workspace"), r.PathValue("review"), r.PathValue("batch"))
	if err != nil {
		return screeningError(r, err)
	}
	return response(collection)
}

func screeningError(r *web.Request, err error) *web.Response {
	var collectRefused *workspace.CollectRefusedError
	if errors.As(err, &collectRefused) {
		reasons := collectRefused.Reasons
		if reasons == nil {
			reasons = []workspace.CollectRefusal{}
		}
		return response(map[string]any{"detail": map[string]any{
			"code": "COLLECT_REFUSED", "field": "", "message": "Screening cannot be collected yet; resolve every study listed.",
			"reasons": reasons,
		}}).WithStatus(http.StatusUnprocessableEntity)
	}
	var serr *workspace.ScreeningError
	if errors.As(err, &serr) {
		detail := map[string]any{"code": serr.Code, "field": serr.Field, "message": serr.Message}
		if serr.ProtocolFingerprint != "" {
			detail["protocol_fingerprint"] = serr.ProtocolFingerprint
		}
		if serr.SnapshotFingerprint != "" {
			detail["snapshot_fingerprint"] = serr.SnapshotFingerprint
		}
		if serr.Code == "STALE_BINDING" || serr.Code == "ALREADY_COLLECTED" {
			return response(map[string]any{"detail": detail}).WithStatus(http.StatusConflict)
		}
		return response(map[string]any{"detail": detail}).WithStatus(http.StatusUnprocessableEntity)
	}
	switch {
	case errors.Is(err, workspace.ErrCorpusNotAccepted):
		return problem(http.StatusNotFound, "CORPUS_NOT_ACCEPTED", "", "No corpus has been accepted for this review yet.")
	case errors.Is(err, workspace.ErrCorpusReviewNotConfirmed):
		return problem(http.StatusConflict, "REVIEW_NOT_CONFIRMED", "", "Confirm the protocol for this review before screening.")
	case errors.Is(err, workspace.ErrConflict):
		return problem(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "", "The operation conflicts with an existing request.")
	case errors.Is(err, workspace.ErrNotFound):
		return problem(http.StatusNotFound, "RESOURCE_NOT_FOUND", "", "Workspace or resource not found.")
	default:
		return storageError(err)
	}
}
