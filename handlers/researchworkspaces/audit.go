package researchworkspaces

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"app/internal/localauth"
	"app/internal/workspace"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func (h Handler) registerAudit(r *routing.Router) {
	const audit = "/api/v1/research/workspaces/{workspace}/audit"
	r.Get(audit, h.protect(h.auditHistory))
	r.Limits(web.Limits{Body: 16 << 10}).Post(audit+"/verifications", h.protect(h.verifyAudit))
	r.Limits(web.Limits{Body: 16 << 10}).Post(audit+"/exports", h.protect(h.exportAudit))
}

func (h Handler) exportAudit(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	bundle, err := h.Store.ExportAudit(r, actor, r.PathValue("workspace"))
	if errors.Is(err, workspace.ErrAuditExportTooLarge) {
		return problem(http.StatusRequestEntityTooLarge, "AUDIT_EXPORT_TOO_LARGE", "", "The event log exceeds the export limit.")
	}
	if err != nil {
		return storageError(err)
	}
	return response(bundle)
}

func auditQuery(raw string) (int64, int, error) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return 0, 0, err
	}
	after, limit := int64(0), 50
	for key, entries := range values {
		if len(entries) != 1 || (key != "after" && key != "limit") || entries[0] == "" || strings.Trim(entries[0], "0123456789") != "" {
			return 0, 0, errors.New("invalid audit query")
		}
		n, err := strconv.ParseInt(entries[0], 10, 64)
		if err != nil {
			return 0, 0, err
		}
		if key == "after" {
			after = n
		} else {
			if n < 1 || n > 100 {
				return 0, 0, errors.New("invalid audit limit")
			}
			limit = int(n)
		}
	}
	return after, limit, nil
}

func (h Handler) auditHistory(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	after, limit, err := auditQuery(r.URL.RawQuery)
	if err != nil {
		return problem(http.StatusUnprocessableEntity, "INVALID_AUDIT_CURSOR", "", "Provide a valid after cursor and a limit from 1 to 100.")
	}
	page, err := h.Store.AuditHistory(r, actor, r.PathValue("workspace"), after, limit)
	if err != nil {
		return protocolError(r, err)
	}
	events := make([]map[string]any, 0, len(page.Events))
	for _, event := range page.Events {
		item := map[string]any{
			"sequence": event.Sequence, "event_id": event.EventID,
			"encoding": event.Encoding, "event_hash": event.Hash,
			"envelope_base64": base64.StdEncoding.EncodeToString(event.Envelope),
			"truncated":       event.Truncated,
		}
		if !event.Truncated && json.Valid(event.Envelope) {
			item["envelope"] = json.RawMessage(event.Envelope)
		} else {
			item["envelope"] = nil
		}
		events = append(events, item)
	}
	return response(map[string]any{"events": events, "next_cursor": page.NextCursor, "nonpositive_sequence_count": page.NonpositiveSequenceCount})
}

func (h Handler) verifyAudit(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	result, err := h.Store.VerifyAudit(r, actor, r.PathValue("workspace"))
	var failure *workspace.AuditIntegrityError
	if errors.As(err, &failure) {
		if result.Scope == "" {
			result.Scope = "full"
		}
		if result.CheckpointStatus == "" {
			result.CheckpointStatus = "not_available"
		}
		eventID := failure.EventID
		if len(eventID) > 256 {
			eventID = eventID[:256]
		}
		return response(map[string]any{
			"status": "failed", "scope": result.Scope, "tail_sequence": nil,
			"tail_hash": nil, "checkpoint_status": result.CheckpointStatus,
			"checks":                []string{"event_chain", "genesis_protocol_and_draft_bindings", "approval_receipts"},
			"checkpoint_limitation": "Without an independent checkpoint, replacement or truncation of a consistent chain cannot be detected and authorship cannot be established.",
			"failure":               map[string]any{"code": failure.Code, "sequence": failure.Sequence, "event_id": eventID},
		})
	}
	if err != nil {
		return protocolError(r, err)
	}
	return response(map[string]any{
		"status": "verified", "scope": result.Scope, "tail_sequence": result.TailSequence,
		"tail_hash": result.TailHash, "checkpoint_status": result.CheckpointStatus, "failure": nil,
		"checks":                []string{"event_chain", "genesis_protocol_and_draft_bindings", "approval_receipts"},
		"checkpoint_limitation": "Without an independent checkpoint, replacement or truncation of a consistent chain cannot be detected and authorship cannot be established.",
	})
}
