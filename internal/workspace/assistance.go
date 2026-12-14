package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"app/internal/ai"
	"app/internal/assistance"
	"app/internal/inception"
)

var (
	ErrAssistanceRunConflict       = errors.New("assistance run conflict")
	ErrAssistanceRunCancelled      = errors.New("assistance run cancelled")
	ErrAssistanceRunFailed         = errors.New("assistance run failed")
	ErrAssistanceRunNotReady       = errors.New("assistance run not ready")
	ErrAssistanceRunAlreadyDecided = errors.New("assistance run already decided")
)

const (
	AssistanceRunQueued    = "queued"
	AssistanceRunRunning   = "running"
	AssistanceRunSucceeded = "succeeded"
	AssistanceRunFailed    = "failed"
	AssistanceRunCancelled = "cancelled"
)

// AssistanceRunInput is the researcher-controlled part of a run request.
// Nil slices mean "use the server default"; a present empty slice is used
// as given so validation can refuse it.
type AssistanceRunInput struct {
	Brief          string               `json:"brief"`
	SelectedFields []inception.FieldRef `json:"selected_fields,omitempty"`
	LockedFields   []inception.FieldRef `json:"locked_fields,omitempty"`
	EvidenceIDs    []string             `json:"evidence_ids,omitempty"`
}

type AssistanceDecisionRecord struct {
	ProposalID      string          `json:"proposal_id"`
	ProviderID      string          `json:"provider_id,omitempty"`
	RunID           string          `json:"run_id"`
	Action          string          `json:"action"`
	EditedValue     json.RawMessage `json:"edited_value,omitempty"`
	BaseRevision    int             `json:"base_revision"`
	AppliedRevision int             `json:"applied_revision,omitempty"`
	Provider        string          `json:"provider"`
	Model           string          `json:"model"`
	PromptVersion   string          `json:"prompt_version"`
	CreatedAt       string          `json:"created_at"`
}

// AssistanceDecisionReceipt is the persisted apply result. AppliedRevision
// identifies the revision the original apply created (0 when the command
// accepted nothing) and is distinct from CurrentRevision, so a replay
// after later manual edits still names the originally applied revision.
type AssistanceDecisionReceipt struct {
	ReceiptID       string                         `json:"receipt_id"`
	DraftID         string                         `json:"draft_id"`
	RunID           string                         `json:"run_id"`
	BaseRevision    int                            `json:"base_revision"`
	AppliedRevision int                            `json:"applied_revision"`
	CurrentRevision int                            `json:"current_revision"`
	Provider        string                         `json:"provider"`
	Model           string                         `json:"model"`
	PromptVersion   string                         `json:"prompt_version"`
	Decisions       []inception.ProposalProvenance `json:"decisions"`
	AppliedAt       string                         `json:"applied_at"`
}

type AssistanceRun struct {
	ID            string                               `json:"id"`
	DraftID       string                               `json:"draft_id"`
	BaseRevision  int                                  `json:"base_revision"`
	Status        string                               `json:"status"`
	Provider      string                               `json:"provider"`
	Model         string                               `json:"model"`
	PromptVersion string                               `json:"prompt_version"`
	Request       inception.AssistanceRequest          `json:"request"`
	Output        *inception.ValidatedAssistanceOutput `json:"output,omitempty"`
	Failure       string                               `json:"failure,omitempty"`
	Decisions     []AssistanceDecisionRecord           `json:"decisions,omitempty"`
	CreatedAt     string                               `json:"created_at"`
	UpdatedAt     string                               `json:"updated_at"`
	FinishedAt    string                               `json:"finished_at,omitempty"`
}

// SetAssistanceProvider replaces the provider (tests and the M3 adapter).
func (s *Store) SetAssistanceProvider(p assistance.Provider) {
	s.assistanceMu.Lock()
	defer s.assistanceMu.Unlock()
	s.assistanceProvider = p
}

func (s *Store) provider() assistance.Provider {
	s.assistanceMu.Lock()
	defer s.assistanceMu.Unlock()
	if s.assistanceProvider == nil {
		return assistance.NewFake()
	}
	return s.assistanceProvider
}

type assistanceRunRow struct {
	ID, WorkspaceID, DraftID, Status, Provider, Model, PromptVersion, Actor, Failure, CreatedAt, UpdatedAt, FinishedAt string
	BaseRevision                                                                                                       int
	Request                                                                                                            []byte
	Assessed                                                                                                           []byte
}

const assistanceRunColumns = `id,workspace_id,draft_id,base_revision,status,provider,model,prompt_version,actor,request,assessed,failure,created_at,updated_at,finished_at`

func scanAssistanceRunRow(scanner interface{ Scan(...any) error }) (assistanceRunRow, error) {
	var r assistanceRunRow
	err := scanner.Scan(&r.ID, &r.WorkspaceID, &r.DraftID, &r.BaseRevision, &r.Status, &r.Provider, &r.Model, &r.PromptVersion, &r.Actor, &r.Request, &r.Assessed, &r.Failure, &r.CreatedAt, &r.UpdatedAt, &r.FinishedAt)
	return r, err
}

func (s *Store) readAssistanceRun(ctx context.Context, q queryRow, runID, draftID string) (assistanceRunRow, error) {
	row, err := scanAssistanceRunRow(q.QueryRowContext(ctx, `SELECT `+assistanceRunColumns+` FROM assistance_runs WHERE id=? AND draft_id=?`, runID, draftID))
	if errors.Is(err, sql.ErrNoRows) {
		return assistanceRunRow{}, ErrNotFound
	}
	return row, err
}

func assistanceRunView(row assistanceRunRow) (AssistanceRun, error) {
	var req inception.AssistanceRequest
	if len(row.Request) > 0 {
		if err := json.Unmarshal(row.Request, &req); err != nil {
			return AssistanceRun{}, ErrUnavailable
		}
	}
	view := AssistanceRun{
		ID: row.ID, DraftID: row.DraftID, BaseRevision: row.BaseRevision, Status: row.Status,
		Provider: row.Provider, Model: row.Model, PromptVersion: row.PromptVersion,
		Request: req, Failure: row.Failure, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, FinishedAt: row.FinishedAt,
	}
	if len(row.Assessed) > 0 {
		var output inception.ValidatedAssistanceOutput
		if err := json.Unmarshal(row.Assessed, &output); err != nil {
			return AssistanceRun{}, ErrUnavailable
		}
		view.Output = &output
	}
	return view, nil
}

func (s *Store) assistanceDecisions(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, runID string) ([]AssistanceDecisionRecord, error) {
	rows, err := q.QueryContext(ctx, `SELECT p.id,p.provider_id,d.run_id,d.action,d.edited_value,d.base_revision,coalesce(d.applied_revision,0),d.provider,d.model,d.prompt_version,d.created_at FROM assistance_decisions d JOIN assistance_proposals p ON p.id=d.proposal_id WHERE d.run_id=? ORDER BY d.created_at,d.id`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	records := []AssistanceDecisionRecord{}
	for rows.Next() {
		var r AssistanceDecisionRecord
		var edited []byte
		if err := rows.Scan(&r.ProposalID, &r.ProviderID, &r.RunID, &r.Action, &edited, &r.BaseRevision, &r.AppliedRevision, &r.Provider, &r.Model, &r.PromptVersion, &r.CreatedAt); err != nil {
			return nil, err
		}
		if len(edited) > 0 {
			r.EditedValue = edited
		}
		records = append(records, r)
	}
	return records, rows.Err()
}

func appendAssistanceRunAudit(ctx context.Context, tx *sql.Tx, workspaceID, actor, runID, action string, payload map[string]any) error {
	var sequence int
	var previous string
	if err := tx.QueryRowContext(ctx, `SELECT sequence,event_hash FROM audit_events ORDER BY sequence DESC LIMIT 1`).Scan(&sequence, &previous); err != nil {
		return err
	}
	eventID, err := newID("EVT-")
	if err != nil {
		return err
	}
	operationID, err := newID("OP-")
	if err != nil {
		return err
	}
	event := map[string]any{"action": action, "actor_id": actor, "actor_kind": "local", "event_id": eventID, "object_id": runID, "object_kind": "assistance_run", "operation_id": operationID, "payload": payload, "payload_version": 1, "previous_hash": previous, "sequence": sequence + 1, "timestamp": time.Now().UTC().Format(time.RFC3339Nano), "workspace_id": workspaceID}
	raw, err := canonicalCreationJSON(event)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_events(sequence,event_id,encoding,envelope,event_hash) VALUES(?,?,'contract-v1',?,?)`, sequence+1, eventID, raw, digest(raw))
	return err
}

func parseSnapshotIntent(snapshot []byte) (inception.Intent, error) {
	var envelope struct {
		Intent json.RawMessage `json:"intent"`
	}
	if err := json.Unmarshal(snapshot, &envelope); err != nil {
		return inception.Intent{}, ErrUnavailable
	}
	intent, err := inception.DecodeNative(envelope.Intent)
	if err != nil {
		return inception.Intent{}, ErrUnavailable
	}
	return intent, nil
}

// buildAssistanceRequest is the single server-side request builder shared
// by the fake-provider path and the M3 pasted-response import path: same
// defaults, same lock derivation, same question-row pinning.
func buildAssistanceRequest(draftID string, baseRevision int, intent inception.Intent, brief string, selected, locked []inception.FieldRef, evidenceIDs []string) inception.AssistanceRequest {
	if selected == nil {
		selected = defaultSelectedFields()
	}
	if locked == nil && intent.LanguageScope != nil {
		// An explicit researcher language choice is locked by default.
		locked = []inception.FieldRef{{Field: inception.FieldLanguageScope}}
	}
	questionIDs := make([]string, 0, len(intent.Questions))
	for _, q := range intent.Questions {
		questionIDs = append(questionIDs, q.RowID)
	}
	return inception.AssistanceRequest{
		ContractVersion: inception.AssistanceContractVersion,
		DraftID:         draftID,
		BaseRevision:    baseRevision,
		TemplateID:      "PRISMA_SLR",
		TemplateVersion: 1,
		Brief:           brief,
		SelectedFields:  selected,
		LockedFields:    locked,
		EvidenceIDs:     evidenceIDs,
		QuestionRowIDs:  questionIDs,
	}
}

// serverAssessedOutput assigns server proposal IDs (provider-local labels
// are retained separately) and marshals the assessed batch for storage.
func serverAssessedOutput(output *inception.ValidatedAssistanceOutput) ([]byte, []assistanceProposalInsert, error) {
	proposals := make([]assistanceProposalInsert, 0, len(output.Proposals))
	for i := range output.Proposals {
		serverID, err := newID("PROP-")
		if err != nil {
			return nil, nil, err
		}
		providerID := output.Proposals[i].ID
		output.Proposals[i].ID = serverID
		proposals = append(proposals, assistanceProposalInsert{assessed: output.Proposals[i], providerID: providerID})
	}
	raw, err := json.Marshal(output)
	return raw, proposals, err
}

func defaultSelectedFields() []inception.FieldRef {
	return []inception.FieldRef{
		{Field: inception.FieldTitle},
		{Field: inception.FieldResearchQuestions},
		{Field: inception.FieldInclusionCriteria},
		{Field: inception.FieldExclusionCriteria},
		{Field: inception.FieldCoreConcepts},
		{Field: inception.FieldLanguageScope},
	}
}

// CreateAssistanceRun persists one queued run against the current draft
// revision and starts its provider execution. One active run per draft:
// a second create while one is queued/running is a conflict (an
// idempotency-key replay of the original create returns the same run).
func (s *Store) CreateAssistanceRun(ctx context.Context, actor, workspaceID, draftID, key string, input AssistanceRunInput) (AssistanceRun, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return AssistanceRun{}, err
	}
	defer db.Close()
	hashInput, _ := json.Marshal(struct {
		DraftID        string               `json:"draft_id"`
		Brief          string               `json:"brief"`
		SelectedFields []inception.FieldRef `json:"selected_fields"`
		LockedFields   []inception.FieldRef `json:"locked_fields"`
		EvidenceIDs    []string             `json:"evidence_ids"`
	}{draftID, input.Brief, input.SelectedFields, input.LockedFields, input.EvidenceIDs})
	requestHash := digest(hashInput)
	provider := s.provider()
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
	err = tx.QueryRowContext(ctx, `SELECT request_hash,run_id FROM assistance_requests WHERE actor=? AND operation='create_run' AND request_key=?`, actor, key).Scan(&storedHash, &storedRunID)
	if err == nil {
		if storedHash != requestHash {
			return AssistanceRun{}, ErrConflict
		}
		row, readErr := s.readAssistanceRun(ctx, tx, storedRunID, draftID)
		if readErr != nil {
			return AssistanceRun{}, ErrUnavailable
		}
		return assistanceRunView(row)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return AssistanceRun{}, err
	}
	if actor == "" || key == "" {
		return AssistanceRun{}, &inception.Invalid{Field: "idempotency_key", Message: "actor and idempotency key required"}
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
	req := buildAssistanceRequest(draftID, current.Revision, intent, input.Brief, input.SelectedFields, input.LockedFields, input.EvidenceIDs)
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
	runID, err := newID("RUN-")
	if err != nil {
		return AssistanceRun{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	reqRaw, err := json.Marshal(req)
	if err != nil {
		return AssistanceRun{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO assistance_runs VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, runID, workspaceID, draftID, current.Revision, AssistanceRunQueued, provider.Name(), provider.Model(), provider.PromptVersion(), actor, reqRaw, nil, "", now, now, ""); err != nil {
		return AssistanceRun{}, err
	}
	view := AssistanceRun{ID: runID, DraftID: draftID, BaseRevision: current.Revision, Status: AssistanceRunQueued, Provider: provider.Name(), Model: provider.Model(), PromptVersion: provider.PromptVersion(), Request: req, CreatedAt: now, UpdatedAt: now}
	response, _ := json.Marshal(view)
	if _, err = tx.ExecContext(ctx, `INSERT INTO assistance_requests VALUES(?,?,?,?,?,?,?)`, actor, "create_run", key, requestHash, runID, draftID, response); err != nil {
		return AssistanceRun{}, err
	}
	if err = appendAssistanceRunAudit(ctx, tx, workspaceID, actor, runID, "assistance_run_created", map[string]any{"run_id": runID, "draft_id": draftID, "base_revision": current.Revision, "status": AssistanceRunQueued, "provider": provider.Name(), "model": provider.Model(), "prompt_version": provider.PromptVersion()}); err != nil {
		return AssistanceRun{}, err
	}
	if err = tx.Commit(); err != nil {
		return AssistanceRun{}, err
	}
	s.assistanceWG.Add(1)
	go s.executeAssistanceRun(workspaceID, actor, runID, req)
	return view, nil
}

// RenderAssistancePrompt renders the server-owned prompt for the current
// draft revision. It creates no run, persists nothing and calls no provider;
// it is the render-only view of exactly what CreateAssistanceRun would send.
func (s *Store) RenderAssistancePrompt(ctx context.Context, actor, workspaceID, draftID string, input AssistanceRunInput) (assistance.Prompt, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return assistance.Prompt{}, err
	}
	defer db.Close()
	current, err := readDraft(ctx, db, draftID, 0)
	if err != nil {
		return assistance.Prompt{}, err
	}
	if current.State != "draft" {
		return assistance.Prompt{}, ErrAssistanceRunConflict
	}
	intent, err := parseSnapshotIntent(current.Snapshot)
	if err != nil {
		return assistance.Prompt{}, err
	}
	request := buildAssistanceRequest(draftID, current.Revision, intent, input.Brief, input.SelectedFields, input.LockedFields, input.EvidenceIDs)
	if err := request.Validate(); err != nil {
		return assistance.Prompt{}, err
	}
	return assistance.BuildPrompt(request, assistance.DraftContext{Revision: current.Revision, Intent: intent})
}

func (s *Store) executeAssistanceRun(workspaceID, actor, runID string, req inception.AssistanceRequest) {
	defer s.assistanceWG.Done()
	ctx, cancel := context.WithCancel(context.Background())
	s.assistanceMu.Lock()
	if s.assistanceCancels == nil {
		s.assistanceCancels = map[string]context.CancelFunc{}
	}
	s.assistanceCancels[runID] = cancel
	s.assistanceMu.Unlock()
	defer func() {
		s.assistanceMu.Lock()
		delete(s.assistanceCancels, runID)
		s.assistanceMu.Unlock()
		cancel()
	}()
	if !s.transitionAssistanceRun(workspaceID, actor, AssistanceRunQueued, AssistanceRunRunning, runID, "", nil, nil) {
		return // cancelled before it started; late work is discarded
	}
	provider := s.provider()
	var raw []byte
	var genErr error
	if contextual, ok := provider.(assistance.ContextualProvider); ok {
		var draftContext assistance.DraftContext
		draftContext, genErr = s.assistanceDraftContext(ctx, actor, workspaceID, req)
		if genErr == nil {
			raw, genErr = contextual.GenerateWithDraft(ctx, req, draftContext)
		}
	} else {
		raw, genErr = provider.Generate(ctx, req)
	}
	if genErr != nil {
		s.transitionAssistanceRun(workspaceID, actor, AssistanceRunRunning, AssistanceRunFailed, runID, providerFailure(genErr), nil, nil)
		return
	}
	// F5: cap raw provider output BEFORE decode at this ingest boundary.
	if len(raw) > inception.MaxAssistanceOutputBytes {
		s.transitionAssistanceRun(workspaceID, actor, AssistanceRunRunning, AssistanceRunFailed, runID, "provider_output_too_large", nil, nil)
		return
	}
	// Models commonly wrap the envelope in a markdown fence or a sentence;
	// extract the single balanced object exactly as the import path does, then
	// keep the strict contract validation unchanged.
	candidate, extractErr := extractProviderJSONObject(string(raw))
	if extractErr != nil {
		s.transitionAssistanceRun(workspaceID, actor, AssistanceRunRunning, AssistanceRunFailed, runID, "malformed_output", nil, nil)
		return
	}
	output, decodeErr := inception.DecodeAndValidateProviderOutput(candidate, req)
	if decodeErr != nil {
		s.transitionAssistanceRun(workspaceID, actor, AssistanceRunRunning, AssistanceRunFailed, runID, "malformed_output", nil, nil)
		return
	}
	assessedRaw, proposals, err := serverAssessedOutput(&output)
	if err != nil {
		s.transitionAssistanceRun(workspaceID, actor, AssistanceRunRunning, AssistanceRunFailed, runID, "provider_error", nil, nil)
		return
	}
	s.transitionAssistanceRun(workspaceID, actor, AssistanceRunRunning, AssistanceRunSucceeded, runID, "", assessedRaw, proposals)
}

type assistanceProposalInsert struct {
	assessed   inception.AssessedProposal
	providerID string
}

// assistanceDraftContext reads the run's pinned draft revision so a
// prompt-rendering provider sees exactly the values the run was created
// against, even if the draft has advanced since.
func (s *Store) assistanceDraftContext(ctx context.Context, actor, workspaceID string, req inception.AssistanceRequest) (assistance.DraftContext, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return assistance.DraftContext{}, err
	}
	defer db.Close()
	current, err := readDraft(ctx, db, req.DraftID, req.BaseRevision)
	if err != nil {
		return assistance.DraftContext{}, err
	}
	intent, err := parseSnapshotIntent(current.Snapshot)
	if err != nil {
		return assistance.DraftContext{}, err
	}
	return assistance.DraftContext{Revision: current.Revision, Intent: intent}, nil
}

// providerFailure records the typed gateway code and never provider text.
func providerFailure(err error) string {
	if code := ai.CodeOf(err); code != "" {
		return "provider_error: " + string(code)
	}
	return "provider_error"
}

// transitionAssistanceRun moves a run only from the expected status. A
// conditional update returning zero rows means the run was cancelled (or
// otherwise moved) while the provider was working: the late output is
// discarded and never becomes actionable.
func (s *Store) transitionAssistanceRun(workspaceID, actor, from, to, runID, failure string, assessed []byte, proposals []assistanceProposalInsert) bool {
	db, err := s.draftDB(context.Background(), actor, workspaceID)
	if err != nil {
		return false
	}
	defer db.Close()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		return false
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(context.Background(), `UPDATE assistance_runs SET status=status WHERE 0`); err != nil {
		return false
	}
	if err = s.checkAuditChain(context.Background(), tx, workspaceID); err != nil {
		return false
	}
	row, err := scanAssistanceRunRow(tx.QueryRowContext(context.Background(), `SELECT `+assistanceRunColumns+` FROM assistance_runs WHERE id=?`, runID))
	if err != nil {
		return false
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var result sql.Result
	if assessed != nil {
		result, err = tx.ExecContext(context.Background(), `UPDATE assistance_runs SET status=?,assessed=?,failure='',updated_at=?,finished_at=? WHERE id=? AND status=?`, to, assessed, now, now, runID, from)
	} else {
		result, err = tx.ExecContext(context.Background(), `UPDATE assistance_runs SET status=?,failure=?,updated_at=?,finished_at=? WHERE id=? AND status=?`, to, failure, now, now, runID, from)
	}
	if err != nil {
		return false
	}
	affected, err := result.RowsAffected()
	if err != nil || affected == 0 {
		return false
	}
	for _, p := range proposals {
		targetRaw, _ := json.Marshal(p.assessed.Target)
		valueRaw, _ := json.Marshal(p.assessed.Value)
		material := 0
		if inception.MaterialForOperation(p.assessed.Operation) {
			material = 1
		}
		if _, err = tx.ExecContext(context.Background(), `INSERT INTO assistance_proposals VALUES(?,?,?,?,?,?,?,?,?)`, p.assessed.ID, runID, p.providerID, p.assessed.Operation, targetRaw, valueRaw, p.assessed.Rationale, material, p.assessed.Status); err != nil {
			return false
		}
	}
	action := "assistance_run_" + to
	if err = appendAssistanceRunAudit(context.Background(), tx, workspaceID, actor, runID, action, map[string]any{"run_id": runID, "draft_id": row.DraftID, "base_revision": row.BaseRevision, "status": to, "provider": row.Provider, "model": row.Model, "prompt_version": row.PromptVersion, "failure": failure}); err != nil {
		return false
	}
	if err = tx.Commit(); err != nil {
		return false
	}
	return true
}

func (s *Store) GetAssistanceRun(ctx context.Context, actor, workspaceID, draftID, runID string) (AssistanceRun, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return AssistanceRun{}, err
	}
	defer db.Close()
	row, err := s.readAssistanceRun(ctx, db, runID, draftID)
	if err != nil {
		return AssistanceRun{}, err
	}
	view, err := assistanceRunView(row)
	if err != nil {
		return AssistanceRun{}, err
	}
	decisions, err := s.assistanceDecisions(ctx, db, runID)
	if err != nil {
		return AssistanceRun{}, err
	}
	view.Decisions = decisions
	return view, nil
}

func (s *Store) ListAssistanceRuns(ctx context.Context, actor, workspaceID, draftID string) ([]AssistanceRun, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `SELECT `+assistanceRunColumns+` FROM assistance_runs WHERE draft_id=? ORDER BY created_at,id`, draftID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []AssistanceRun{}
	for rows.Next() {
		row, err := scanAssistanceRunRow(rows)
		if err != nil {
			return nil, err
		}
		view, err := assistanceRunView(row)
		if err != nil {
			return nil, err
		}
		result = append(result, view)
	}
	return result, rows.Err()
}

// CancelAssistanceRun cancels a queued, running, or succeeded-but-unapplied
// run. Cancellation is terminal for applicability: late provider output is
// discarded by the conditional transition in executeAssistanceRun, and a
// cancelled run's proposals can never be applied.
func (s *Store) CancelAssistanceRun(ctx context.Context, actor, workspaceID, draftID, runID string) (AssistanceRun, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return AssistanceRun{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return AssistanceRun{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE assistance_runs SET status=status WHERE 0`); err != nil {
		return AssistanceRun{}, err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return AssistanceRun{}, err
	}
	row, err := s.readAssistanceRun(ctx, tx, runID, draftID)
	if err != nil {
		return AssistanceRun{}, err
	}
	if row.Status == AssistanceRunCancelled {
		return assistanceRunView(row)
	}
	if row.Status == AssistanceRunFailed {
		return AssistanceRun{}, ErrAssistanceRunConflict
	}
	var applied int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM assistance_decisions WHERE run_id=? AND action IN ('accept','accept_with_edit')`, runID).Scan(&applied); err != nil {
		return AssistanceRun{}, err
	}
	if applied > 0 {
		return AssistanceRun{}, ErrAssistanceRunConflict
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err = tx.ExecContext(ctx, `UPDATE assistance_runs SET status='cancelled',updated_at=?,finished_at=? WHERE id=?`, now, now, runID); err != nil {
		return AssistanceRun{}, err
	}
	if err = appendAssistanceRunAudit(ctx, tx, workspaceID, actor, runID, "assistance_run_cancelled", map[string]any{"run_id": runID, "draft_id": draftID, "base_revision": row.BaseRevision, "status": AssistanceRunCancelled, "provider": row.Provider, "model": row.Model, "prompt_version": row.PromptVersion}); err != nil {
		return AssistanceRun{}, err
	}
	if err = tx.Commit(); err != nil {
		return AssistanceRun{}, err
	}
	s.assistanceMu.Lock()
	cancel, ok := s.assistanceCancels[runID]
	s.assistanceMu.Unlock()
	if ok && cancel != nil {
		cancel()
	}
	row.Status = AssistanceRunCancelled
	row.UpdatedAt = now
	row.FinishedAt = now
	return assistanceRunView(row)
}

func snapshotWithAppliedIntent(original []byte, applied inception.Intent, accepted map[string]bool) ([]byte, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(original, &envelope); err != nil {
		return nil, err
	}
	var intentMap map[string]json.RawMessage
	if err := json.Unmarshal(envelope["intent"], &intentMap); err != nil {
		return nil, err
	}
	set := func(name string, value any) error {
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		intentMap[name] = raw
		return nil
	}
	if accepted[inception.OpSetTitle] {
		if err := set("title", applied.Title); err != nil {
			return nil, err
		}
	}
	if accepted[inception.OpSetQuestion] || accepted[inception.OpAddQuestion] {
		if err := set("research_questions", applied.Questions); err != nil {
			return nil, err
		}
	}
	if accepted[inception.OpSetInclusionCriterion] || accepted[inception.OpAddInclusionCriterion] {
		if err := set("inclusion_criteria", applied.Includes); err != nil {
			return nil, err
		}
	}
	if accepted[inception.OpSetExclusionCriterion] || accepted[inception.OpAddExclusionCriterion] {
		if err := set("exclusion_criteria", applied.Excludes); err != nil {
			return nil, err
		}
	}
	if accepted[inception.OpAddConcept] || accepted[inception.OpReplaceConcept] || accepted[inception.OpAddConceptTerm] {
		if err := set("core_concepts", applied.Concepts); err != nil {
			return nil, err
		}
	}
	if accepted[inception.OpSetLanguageScope] {
		if err := set("language_scope", applied.LanguageScope); err != nil {
			return nil, err
		}
		delete(intentMap, "languages")
	}
	intentRaw, err := json.Marshal(intentMap)
	if err != nil {
		return nil, err
	}
	envelope["intent"] = intentRaw
	return json.Marshal(envelope)
}

// ApplyAssistanceDecisions is the decision command transaction. Eligible
// is not authorized: locks and eligibility are rechecked from the STORED
// run request/assessed batch (never client-supplied), materiality is
// re-derived, and values revalidated by inception.ApplyDecisions. The
// whole command -- at most one new draft revision, decision/provenance
// rows, audit event, and idempotency receipt -- commits atomically.
// Idempotency replay is resolved after workspace authorization and
// run-ownership checks but before stale/run-status checks, so a retry
// after the draft has advanced returns the original receipt (including
// its applied_revision) without touching the newer revision.
func (s *Store) ApplyAssistanceDecisions(ctx context.Context, actor, workspaceID, draftID, runID, key string, cmd inception.DecisionCommand) (AssistanceDecisionReceipt, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return AssistanceDecisionReceipt{}, err
	}
	defer db.Close()
	cmdRaw, _ := json.Marshal(cmd)
	requestHash := digest(cmdRaw)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return AssistanceDecisionReceipt{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE drafts SET state=state WHERE 0`); err != nil {
		return AssistanceDecisionReceipt{}, err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return AssistanceDecisionReceipt{}, err
	}
	// Run-ownership check (workspace isolation happens in draftDB above).
	row, err := s.readAssistanceRun(ctx, tx, runID, draftID)
	if err != nil {
		return AssistanceDecisionReceipt{}, err
	}
	if actor == "" || key == "" {
		return AssistanceDecisionReceipt{}, &inception.Invalid{Field: "idempotency_key", Message: "actor and idempotency key required"}
	}
	// Idempotency replay: before stale and run-status checks.
	var storedHash, storedRun string
	var storedResponse []byte
	err = tx.QueryRowContext(ctx, `SELECT request_hash,run_id,response FROM assistance_requests WHERE actor=? AND operation='apply_decisions' AND request_key=?`, actor, key).Scan(&storedHash, &storedRun, &storedResponse)
	if err == nil {
		if storedHash != requestHash || storedRun != runID {
			return AssistanceDecisionReceipt{}, ErrConflict
		}
		var receipt AssistanceDecisionReceipt
		if json.Unmarshal(storedResponse, &receipt) != nil {
			return AssistanceDecisionReceipt{}, ErrUnavailable
		}
		return receipt, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return AssistanceDecisionReceipt{}, err
	}
	switch row.Status {
	case AssistanceRunCancelled:
		return AssistanceDecisionReceipt{}, ErrAssistanceRunCancelled
	case AssistanceRunFailed:
		return AssistanceDecisionReceipt{}, ErrAssistanceRunFailed
	case AssistanceRunSucceeded:
	default:
		return AssistanceDecisionReceipt{}, ErrAssistanceRunNotReady
	}
	// Re-decision guard: a run may be decided exactly once. A legitimate
	// retry is handled by the idempotency replay above; any other command
	// (e.g. a stale second tab with a new key after a dismiss-only apply
	// created no revision) must not contradict recorded decisions.
	var decidedCount int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM assistance_decisions WHERE run_id=?`, runID).Scan(&decidedCount); err != nil {
		return AssistanceDecisionReceipt{}, err
	}
	if decidedCount > 0 {
		return AssistanceDecisionReceipt{}, ErrAssistanceRunAlreadyDecided
	}
	if len(row.Assessed) == 0 {
		return AssistanceDecisionReceipt{}, ErrUnavailable
	}
	var req inception.AssistanceRequest
	if json.Unmarshal(row.Request, &req) != nil || req.Validate() != nil {
		return AssistanceDecisionReceipt{}, ErrUnavailable
	}
	var output inception.ValidatedAssistanceOutput
	if json.Unmarshal(row.Assessed, &output) != nil {
		return AssistanceDecisionReceipt{}, ErrUnavailable
	}
	effective := cmd
	if effective.RunID == "" {
		effective.RunID = runID
	} else if effective.RunID != runID {
		return AssistanceDecisionReceipt{}, &inception.Invalid{Field: "run_id", Message: "decision run does not match the requested run"}
	}
	if effective.DraftID == "" {
		effective.DraftID = draftID
	} else if effective.DraftID != draftID {
		return AssistanceDecisionReceipt{}, &inception.Invalid{Field: "draft_id", Message: "decision draft does not match the requested draft"}
	}
	current, err := readDraft(ctx, tx, draftID, 0)
	if err != nil {
		return AssistanceDecisionReceipt{}, err
	}
	if current.State != "draft" || current.Revision != row.BaseRevision || current.Revision != effective.BaseRevision {
		return AssistanceDecisionReceipt{}, &StaleDraftError{CurrentRevision: current.Revision}
	}
	baseIntent, err := parseSnapshotIntent(current.Snapshot)
	if err != nil {
		return AssistanceDecisionReceipt{}, err
	}
	appliedIntent, err := inception.ApplyDecisions(baseIntent, req, output, effective)
	if err != nil {
		return AssistanceDecisionReceipt{}, err
	}
	// Expand decisions: explicit choices plus dismiss-remaining records.
	byID := map[string]inception.AssessedProposal{}
	for _, p := range output.Proposals {
		byID[p.ID] = p
	}
	type record struct {
		proposal inception.AssessedProposal
		decision inception.ProposalDecision
	}
	records := []record{}
	decided := map[string]bool{}
	acceptedOps := map[string]bool{}
	acceptedCount := 0
	for _, d := range effective.Decisions {
		decided[d.ProposalID] = true
		records = append(records, record{proposal: byID[d.ProposalID], decision: d})
		if d.Action != inception.DecisionDismiss {
			acceptedCount++
			acceptedOps[byID[d.ProposalID].Operation] = true
		}
	}
	if effective.DismissRemaining {
		for _, p := range output.Proposals {
			if !decided[p.ID] {
				records = append(records, record{proposal: p, decision: inception.ProposalDecision{ProposalID: p.ID, Action: inception.DecisionDismiss}})
			}
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	receiptID, err := newID("DEC-")
	if err != nil {
		return AssistanceDecisionReceipt{}, err
	}
	newRevision := current.Revision
	appliedRevision := 0
	newSnapshot := current.Snapshot
	if acceptedCount > 0 {
		newSnapshot, err = snapshotWithAppliedIntent(current.Snapshot, appliedIntent, acceptedOps)
		if err != nil {
			return AssistanceDecisionReceipt{}, ErrUnavailable
		}
		if err := inception.ValidateDraftSnapshot(newSnapshot); err != nil {
			return AssistanceDecisionReceipt{}, err
		}
		newRevision = current.Revision + 1
		appliedRevision = newRevision
		if _, err = tx.ExecContext(ctx, `UPDATE drafts SET current_revision=? WHERE id=?`, newRevision, draftID); err != nil {
			return AssistanceDecisionReceipt{}, err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO draft_revisions VALUES(?,?,?,?,?,?)`, draftID, newRevision, current.TemplateID, current.TemplateVersion, []byte(newSnapshot), digest(newSnapshot)); err != nil {
			return AssistanceDecisionReceipt{}, err
		}
	}
	provenance := []inception.ProposalProvenance{}
	for _, rec := range records {
		decisionID, err := newID("DEC-ROW-")
		if err != nil {
			return AssistanceDecisionReceipt{}, err
		}
		var editedRaw []byte
		if rec.decision.Action == inception.DecisionAcceptWithEdit && rec.decision.EditedValue != nil {
			editedRaw, _ = json.Marshal(rec.decision.EditedValue)
		}
		var appliedArg any
		provApplied := 0
		if rec.decision.Action != inception.DecisionDismiss {
			appliedArg = appliedRevision
			provApplied = appliedRevision
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO assistance_decisions VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, decisionID, rec.proposal.ID, runID, draftID, actor, rec.decision.Action, editedRaw, row.BaseRevision, appliedArg, row.Provider, row.Model, row.PromptVersion, now); err != nil {
			return AssistanceDecisionReceipt{}, err
		}
		provenance = append(provenance, inception.ProposalProvenance{
			ProposalID: rec.proposal.ID, RunID: runID, Provider: row.Provider, Model: row.Model,
			PromptVersion: row.PromptVersion, BaseRevision: row.BaseRevision, Decision: rec.decision.Action,
			AppliedRevision: provApplied,
		})
	}
	if acceptedCount > 0 {
		var newEnvelope map[string]json.RawMessage
		var newIntent map[string]json.RawMessage
		_ = json.Unmarshal(newSnapshot, &newEnvelope)
		fields := changedFields(current.Snapshot, func() map[string]json.RawMessage {
			_ = json.Unmarshal(newEnvelope["intent"], &newIntent)
			out := map[string]json.RawMessage{"intent": newEnvelope["intent"], "field_origins": newEnvelope["field_origins"]}
			return out
		}())
		if err = appendDraftAudit(ctx, tx, workspaceID, actor, draftID, "assistance_apply", newRevision, digest(newSnapshot), fields); err != nil {
			return AssistanceDecisionReceipt{}, err
		}
	} else {
		if err = appendDraftAudit(ctx, tx, workspaceID, actor, draftID, "assistance_apply", current.Revision, current.Digest, []string{}); err != nil {
			return AssistanceDecisionReceipt{}, err
		}
	}
	if provenance == nil {
		provenance = []inception.ProposalProvenance{}
	}
	receipt := AssistanceDecisionReceipt{
		ReceiptID: receiptID, DraftID: draftID, RunID: runID, BaseRevision: row.BaseRevision,
		AppliedRevision: appliedRevision, CurrentRevision: newRevision,
		Provider: row.Provider, Model: row.Model, PromptVersion: row.PromptVersion,
		Decisions: provenance, AppliedAt: now,
	}
	response, err := json.Marshal(receipt)
	if err != nil {
		return AssistanceDecisionReceipt{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO assistance_requests VALUES(?,?,?,?,?,?,?)`, actor, "apply_decisions", key, requestHash, runID, draftID, response); err != nil {
		return AssistanceDecisionReceipt{}, err
	}
	if err = tx.Commit(); err != nil {
		return AssistanceDecisionReceipt{}, err
	}
	return receipt, nil
}
