package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"app/internal/inception"
)

var (
	ErrAssistanceImportMalformed = errors.New("pasted assistance output is malformed")
	ErrAssistanceImportTooLarge  = errors.New("pasted assistance output exceeds the size bound")
)

// CopyPromptVersion is the server-owned version of the client-side
// copy-prompt template (mirrored in resources/js/research/AssistancePanel.tsx).
// It is set by the server on import runs, never trusted from the client.
const CopyPromptVersion = "copy-prompt-v1"

// PastedResponseProvider is the honest provenance for import runs: Nexus
// never called a model; the researcher pasted an external response.
const PastedResponseProvider = "pasted-response"

// ImportEvidenceID is the single evidence ID the import request carries
// (the brief the researcher copied into the external model). The copy
// prompt lists the same ID, so citations validate identically at import.
const ImportEvidenceID = "ev-brief-1"

const maxProviderLabelRunes = 80

// AssistanceImportInput is the researcher-pasted provider output. It has
// no locks, selected-fields, or evidence fields by design: those are
// derived server-side exactly as for a fake-provider run.
type AssistanceImportInput struct {
	ProviderLabel string `json:"provider_label,omitempty"`
	Output        string `json:"output"`
}

func (in AssistanceImportInput) normalizedLabel() string {
	return strings.TrimSpace(in.ProviderLabel)
}

// extractProviderJSONObject finds the single top-level balanced {...}
// candidate in pasted text (pure JSON, fenced, or prose-wrapped) that is
// valid JSON. Zero or multiple parseable objects are malformed.
func extractProviderJSONObject(text string) ([]byte, error) {
	var candidates [][]byte
	depth := 0
	start := -1
	inString := false
	escaped := false
	for i := 0; i < len(text); i++ {
		c := text[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{':
			if depth == 0 {
				start = i
			}
			depth++
		case '}':
			if depth > 0 {
				depth--
				if depth == 0 && start >= 0 {
					candidate := []byte(text[start : i+1])
					if json.Valid(candidate) {
						candidates = append(candidates, candidate)
					}
					start = -1
				}
			}
		}
	}
	if depth != 0 || len(candidates) != 1 {
		return nil, ErrAssistanceImportMalformed
	}
	return candidates[0], nil
}

// ImportAssistanceRun creates a succeeded run from pasted provider output
// through the exact M1 pipeline: the request is built server-side from
// the current immutable draft revision (default selection, derived
// language lock, the single brief evidence ID), the output is capped
// before decode (F5), extracted, and validated/assessed with server
// proposal IDs. Malformed or oversized output persists no run and leaves
// the draft untouched (a 422 before run creation, unlike a fake-provider
// failure where the run row records the provider error for polling).
func (s *Store) ImportAssistanceRun(ctx context.Context, actor, workspaceID, draftID, key string, input AssistanceImportInput) (AssistanceRun, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return AssistanceRun{}, err
	}
	defer db.Close()
	label := input.normalizedLabel()
	hashInput, _ := json.Marshal(struct {
		DraftID       string `json:"draft_id"`
		ProviderLabel string `json:"provider_label"`
		Output        string `json:"output"`
	}{draftID, label, input.Output})
	requestHash := digest(hashInput)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return AssistanceRun{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE drafts SET state=state WHERE 0`); err != nil {
		return AssistanceRun{}, err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return AssistanceRun{}, err
	}
	var storedHash, storedRunID string
	var storedResponse []byte
	err = tx.QueryRowContext(ctx, `SELECT request_hash,run_id,response FROM assistance_requests WHERE actor=? AND operation='import_run' AND request_key=?`, actor, key).Scan(&storedHash, &storedRunID, &storedResponse)
	if err == nil {
		if storedHash != requestHash {
			return AssistanceRun{}, ErrConflict
		}
		var replay AssistanceRun
		if json.Unmarshal(storedResponse, &replay) != nil {
			return AssistanceRun{}, ErrUnavailable
		}
		return replay, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return AssistanceRun{}, err
	}
	if actor == "" || key == "" {
		return AssistanceRun{}, &inception.Invalid{Field: "idempotency_key", Message: "actor and idempotency key required"}
	}
	if len(input.Output) > inception.MaxAssistanceOutputBytes {
		return AssistanceRun{}, ErrAssistanceImportTooLarge
	}
	if utf8.RuneCountInString(label) > maxProviderLabelRunes {
		return AssistanceRun{}, &inception.Invalid{Field: "provider_label", Message: "provider label exceeds the size bound"}
	}
	current, err := readDraft(ctx, tx, draftID, 0)
	if err != nil {
		return AssistanceRun{}, err
	}
	if current.State != "draft" {
		return AssistanceRun{}, ErrAssistanceRunConflict
	}
	intent, err := parseSnapshotIntent(current.Snapshot)
	if err != nil {
		return AssistanceRun{}, err
	}
	req := buildAssistanceRequest(draftID, current.Revision, intent, "", nil, nil, []string{ImportEvidenceID})
	if err := req.Validate(); err != nil {
		return AssistanceRun{}, err
	}
	var active int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM assistance_runs WHERE draft_id=? AND status IN ('queued','running')`, draftID).Scan(&active); err != nil {
		return AssistanceRun{}, err
	}
	if active > 0 {
		return AssistanceRun{}, ErrAssistanceRunConflict
	}
	candidate, err := extractProviderJSONObject(input.Output)
	if err != nil {
		return AssistanceRun{}, err
	}
	output, err := inception.DecodeAndValidateProviderOutput(candidate, req)
	if err != nil {
		return AssistanceRun{}, ErrAssistanceImportMalformed
	}
	assessedRaw, proposals, err := serverAssessedOutput(&output)
	if err != nil {
		return AssistanceRun{}, ErrUnavailable
	}
	model := label
	if model == "" {
		model = "unknown"
	}
	runID, err := newID("RUN-")
	if err != nil {
		return AssistanceRun{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	reqRaw, err := json.Marshal(req)
	if err != nil {
		return AssistanceRun{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO assistance_runs VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, runID, workspaceID, draftID, current.Revision, AssistanceRunSucceeded, PastedResponseProvider, model, CopyPromptVersion, actor, reqRaw, assessedRaw, "", now, now, now); err != nil {
		return AssistanceRun{}, err
	}
	for _, p := range proposals {
		targetRaw, _ := json.Marshal(p.assessed.Target)
		valueRaw, _ := json.Marshal(p.assessed.Value)
		material := 0
		if inception.MaterialForOperation(p.assessed.Operation) {
			material = 1
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO assistance_proposals VALUES(?,?,?,?,?,?,?,?,?)`, p.assessed.ID, runID, p.providerID, p.assessed.Operation, targetRaw, valueRaw, p.assessed.Rationale, material, p.assessed.Status); err != nil {
			return AssistanceRun{}, err
		}
	}
	view := AssistanceRun{
		ID: runID, DraftID: draftID, BaseRevision: current.Revision, Status: AssistanceRunSucceeded,
		Provider: PastedResponseProvider, Model: model, PromptVersion: CopyPromptVersion,
		Request: req, Output: &output, CreatedAt: now, UpdatedAt: now, FinishedAt: now,
	}
	response, _ := json.Marshal(view)
	if _, err = tx.ExecContext(ctx, `INSERT INTO assistance_requests VALUES(?,?,?,?,?,?,?)`, actor, "import_run", key, requestHash, runID, draftID, response); err != nil {
		return AssistanceRun{}, err
	}
	auditPayload := func(status, failure string) map[string]any {
		return map[string]any{"run_id": runID, "draft_id": draftID, "base_revision": current.Revision, "status": status, "provider": PastedResponseProvider, "model": model, "prompt_version": CopyPromptVersion, "failure": failure}
	}
	if err = appendAssistanceRunAudit(ctx, tx, workspaceID, actor, runID, "assistance_run_created", auditPayload(AssistanceRunQueued, "")); err != nil {
		return AssistanceRun{}, err
	}
	succeeded := auditPayload(AssistanceRunSucceeded, "")
	if err = appendAssistanceRunAudit(ctx, tx, workspaceID, actor, runID, "assistance_run_succeeded", succeeded); err != nil {
		return AssistanceRun{}, err
	}
	if err = tx.Commit(); err != nil {
		return AssistanceRun{}, err
	}
	return view, nil
}
