package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"app/internal/discovery"
	"app/internal/inception"
)

var (
	ErrDiscoveryRunActive     = errors.New("a discovery run with this key is still active")
	ErrDiscoveryRunNotRunning = errors.New("discovery run is not running")
)

type DiscoveryInvalid struct{ Field, Message string }

func (e *DiscoveryInvalid) Error() string { return e.Field + ": " + e.Message }

func discoveryInvalid(field, message string) error {
	return &DiscoveryInvalid{Field: field, Message: message}
}

type DiscoveryScope struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type DiscoveryConcept struct {
	Terms    []string `json:"terms"`
	Operator string   `json:"operator,omitempty"`
}

type DiscoveryQuery struct {
	Concepts   []DiscoveryConcept `json:"concepts,omitempty"`
	FromYear   *int               `json:"from_year,omitempty"`
	ToYear     *int               `json:"to_year,omitempty"`
	Languages  []string           `json:"languages,omitempty"`
	OpenAccess bool               `json:"open_access,omitempty"`
}

// DiscoveryOptions is the module-neutral request shared by the review step and
// other modules. Scope identifies the authority the query is bound to; the
// server resolves its current digest instead of trusting a client value.
type DiscoveryOptions struct {
	Scope     DiscoveryScope  `json:"scope"`
	Purpose   string          `json:"purpose"`
	Providers []string        `json:"providers,omitempty"`
	Query     *DiscoveryQuery `json:"query,omitempty"`
	Limit     int             `json:"limit,omitempty"`
	PageSize  int             `json:"page_size,omitempty"`
}

type DiscoveryLookup struct {
	Provider string `json:"provider"`
	DOI      string `json:"doi,omitempty"`
}

type DiscoveryPlanView struct {
	Scope       DiscoveryScope `json:"scope"`
	ScopeDigest string         `json:"scope_digest"`
	Purpose     string         `json:"purpose"`
	Derived     bool           `json:"derived"`
	Plan        discovery.Plan `json:"plan"`
	Warnings    []string       `json:"warnings"`
}

type DiscoveryRun struct {
	ID               string                `json:"id"`
	Scope            DiscoveryScope        `json:"scope"`
	ScopeDigest      string                `json:"scope_digest"`
	Purpose          string                `json:"purpose"`
	Status           string                `json:"status"`
	Plan             discovery.Plan        `json:"plan"`
	Legs             []discovery.LegResult `json:"legs"`
	Records          []discovery.Record    `json:"records,omitempty"`
	RecordCount      int                   `json:"record_count"`
	DuplicateCount   int                   `json:"duplicate_count"`
	RecordsTruncated bool                  `json:"records_truncated,omitempty"`
	Replayed         bool                  `json:"replayed,omitempty"`
	Error            string                `json:"error,omitempty"`
	CreatedAt        string                `json:"created_at"`
	FinishedAt       string                `json:"finished_at,omitempty"`
}

// MaxDiscoveryRecordsRead bounds one run response; record_count remains the
// authoritative total.
const MaxDiscoveryRecordsRead = 2000

// SetDiscoveryProviders replaces the provider set (tests and live wiring).
func (s *Store) SetDiscoveryProviders(registry *discovery.Registry) {
	s.discoveryMu.Lock()
	defer s.discoveryMu.Unlock()
	s.discoveryRegistry = registry
}

func (s *Store) discoveryEngine() *discovery.Engine {
	s.discoveryMu.RLock()
	defer s.discoveryMu.RUnlock()
	if s.discoveryRegistry == nil {
		return discovery.NewEngine(discovery.NewRegistry())
	}
	return discovery.NewEngine(s.discoveryRegistry)
}

// ResolveDiscoveryIdentifier exposes the optional known-item capability to
// modules that need a single record rather than a search run.
func (s *Store) ResolveDiscoveryIdentifier(ctx context.Context, actor, workspaceID, provider string, id discovery.Identifier) (discovery.Record, error) {
	if _, err := s.Get(ctx, actor, workspaceID); err != nil {
		return discovery.Record{}, err
	}
	return s.discoveryEngine().Resolve(ctx, provider, id)
}

func (s *Store) ListDiscoveryProviders(ctx context.Context, actor, workspaceID string) ([]discovery.Descriptor, error) {
	if _, err := s.Get(ctx, actor, workspaceID); err != nil {
		return nil, err
	}
	return s.discoveryEngine().Providers(), nil
}

// PlanDiscovery compiles a provider-neutral plan without contacting a provider.
func (s *Store) PlanDiscovery(ctx context.Context, actor, workspaceID string, input DiscoveryOptions) (DiscoveryPlanView, error) {
	view, _, _, err := s.planDiscovery(ctx, actor, workspaceID, input)
	return view, err
}

type resolvedDiscoveryScope struct {
	kind      string
	id        string
	digest    string
	query     discovery.Query
	providers []string
	warnings  []string
}

func (s *Store) planDiscovery(ctx context.Context, actor, workspaceID string, input DiscoveryOptions) (DiscoveryPlanView, resolvedDiscoveryScope, discovery.Plan, error) {
	var zero DiscoveryPlanView
	if err := validateDiscoveryScope(input.Scope); err != nil {
		return zero, resolvedDiscoveryScope{}, discovery.Plan{}, err
	}
	if !discovery.ValidPurpose(input.Purpose) {
		return zero, resolvedDiscoveryScope{}, discovery.Plan{}, discoveryInvalid("purpose", "use harvest, exploratory or recall")
	}
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return zero, resolvedDiscoveryScope{}, discovery.Plan{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return zero, resolvedDiscoveryScope{}, discovery.Plan{}, err
	}
	defer tx.Rollback()
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return zero, resolvedDiscoveryScope{}, discovery.Plan{}, err
	}
	scope, err := s.resolveDiscoveryScope(ctx, tx, workspaceID, input.Scope, input.Purpose)
	if err != nil {
		return zero, resolvedDiscoveryScope{}, discovery.Plan{}, err
	}
	if err = tx.Commit(); err != nil {
		return zero, resolvedDiscoveryScope{}, discovery.Plan{}, err
	}
	query, derived := scope.query, true
	if input.Query != nil {
		query, derived = input.Query.query(), false
	}
	providers := input.Providers
	warnings := append([]string{}, scope.warnings...)
	if len(providers) == 0 {
		var err error
		providers, warnings, err = s.scopeProviders(scope.providers, warnings)
		if err != nil {
			return zero, resolvedDiscoveryScope{}, discovery.Plan{}, err
		}
	}
	plan, err := s.discoveryEngine().Plan(discovery.Request{
		Purpose: input.Purpose, Providers: providers, Query: query, Limit: input.Limit, PageSize: input.PageSize,
	})
	if err != nil {
		return zero, resolvedDiscoveryScope{}, discovery.Plan{}, discoveryError(err)
	}
	view := DiscoveryPlanView{
		Scope: input.Scope, ScopeDigest: scope.digest, Purpose: input.Purpose, Derived: derived, Plan: plan, Warnings: warnings,
	}
	return view, scope, plan, nil
}

// scopeProviders filters a protocol's database list to configured providers.
// An unconfigured database is a disclosed gap, not a reason to refuse a review.
func (s *Store) scopeProviders(wanted []string, warnings []string) ([]string, []string, error) {
	if len(wanted) == 0 {
		return nil, warnings, nil
	}
	registered := map[string]bool{}
	for _, descriptor := range s.discoveryEngine().Providers() {
		registered[descriptor.Key] = true
	}
	kept := make([]string, 0, len(wanted))
	seen := map[string]bool{}
	for _, key := range wanted {
		if seen[key] {
			continue
		}
		seen[key] = true
		if registered[key] {
			kept = append(kept, key)
			continue
		}
		warnings = append(warnings, "target database "+key+" is not configured; it was not searched")
	}
	if len(kept) == 0 {
		return nil, warnings, discoveryInvalid("providers", "none of the protocol's target databases are configured")
	}
	return kept, warnings, nil
}

func (s *Store) resolveDiscoveryScope(ctx context.Context, tx *sql.Tx, workspaceID string, scope DiscoveryScope, purpose string) (resolvedDiscoveryScope, error) {
	switch scope.Kind {
	case "draft":
		if purpose == discovery.PurposeHarvest {
			return resolvedDiscoveryScope{}, discoveryInvalid("purpose", "a draft is not approved authority; use exploratory or recall, or run a harvest against the confirmed review")
		}
		draft, err := readDraft(ctx, tx, scope.ID, 0)
		if err != nil {
			return resolvedDiscoveryScope{}, err
		}
		if draft.State != "draft" {
			return resolvedDiscoveryScope{}, discoveryInvalid("scope.id", "this draft is already confirmed; use the review scope")
		}
		var snapshot struct {
			Intent json.RawMessage `json:"intent"`
		}
		if err := json.Unmarshal(draft.Snapshot, &snapshot); err != nil {
			return resolvedDiscoveryScope{}, ErrUnavailable
		}
		intent, err := inception.DecodeNative(snapshot.Intent)
		if err != nil {
			return resolvedDiscoveryScope{}, discoveryInvalid("scope.id", "the draft has no usable structured search strategy")
		}
		query, providers := queryFromIntent(intent)
		if err := query.Validate(); err != nil {
			return resolvedDiscoveryScope{}, discoveryInvalid("scope.id", "complete the search concepts before running discovery")
		}
		return resolvedDiscoveryScope{kind: "draft", id: scope.ID, digest: draft.Digest, query: query, providers: providers, warnings: openAccessWarning(intent.OpenAccess)}, nil
	case "review":
		protocol, err := readProtocol(ctx, tx, workspaceID, scope.ID)
		if err != nil {
			return resolvedDiscoveryScope{}, err
		}
		strategy, err := decodeProtocolSearchStrategy(protocol.CanonicalBytes)
		if err != nil {
			return resolvedDiscoveryScope{}, discoveryInvalid("scope.id", "the confirmed protocol has no usable search strategy")
		}
		query, providers := strategy.query()
		if err := query.Validate(); err != nil {
			return resolvedDiscoveryScope{}, discoveryInvalid("scope.id", "the confirmed protocol has no usable search concepts")
		}
		var warnings []string
		if strategy.OpenAccessPreferred {
			warnings = append(warnings, "open-access preference is recorded in the protocol but was not applied as a search filter")
		}
		return resolvedDiscoveryScope{kind: "review", id: scope.ID, digest: protocol.Fingerprint, query: query, providers: providers, warnings: warnings}, nil
	default:
		return resolvedDiscoveryScope{}, discoveryInvalid("scope.kind", "use draft or review")
	}
}

// StartDiscovery executes a plan synchronously for callers inside the app.
// HTTP runs use StartDiscoveryAsync so the UI can poll and cancel.
func (s *Store) StartDiscovery(ctx context.Context, actor, workspaceID, key string, input DiscoveryOptions) (DiscoveryRun, error) {
	start, err := s.beginDiscovery(ctx, actor, workspaceID, key, input)
	if err != nil {
		return DiscoveryRun{}, err
	}
	if !start.created {
		if start.run.Status == discovery.RunRunning {
			return DiscoveryRun{}, ErrDiscoveryRunActive
		}
		start.run.Replayed = true
		return start.run, nil
	}
	defer s.markDiscoveryRunActive(start.run.ID, false)
	return s.executeDiscovery(ctx, actor, workspaceID, start.run.ID, start.scope, start.plan)
}

// StartDiscoveryAsync creates the durable run and returns immediately. The
// request context is not the run context; only CancelDiscovery or Close stops it.
func (s *Store) StartDiscoveryAsync(ctx context.Context, actor, workspaceID, key string, input DiscoveryOptions) (DiscoveryRun, error) {
	start, err := s.beginDiscovery(context.WithoutCancel(ctx), actor, workspaceID, key, input)
	if err != nil {
		return DiscoveryRun{}, err
	}
	if !start.created {
		start.run.Replayed = true
		return start.run, nil
	}
	runCtx, cancel := context.WithCancel(context.Background())
	s.discoveryMu.Lock()
	s.discoveryCancels[start.run.ID] = cancel
	s.discoveryMu.Unlock()
	s.discoveryWG.Add(1)
	go func() {
		defer s.discoveryWG.Done()
		defer cancel()
		defer s.clearDiscoveryCancel(start.run.ID)
		defer s.markDiscoveryRunActive(start.run.ID, false)
		_, _ = s.executeDiscovery(runCtx, actor, workspaceID, start.run.ID, start.scope, start.plan)
	}()
	return start.run, nil
}

// CancelDiscovery stops an in-process run. Persistence of the partial result
// continues on a detached context, so the run ends as cancelled, not interrupted.
func (s *Store) CancelDiscovery(ctx context.Context, actor, workspaceID, runID string) (DiscoveryRun, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return DiscoveryRun{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return DiscoveryRun{}, err
	}
	defer tx.Rollback()
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return DiscoveryRun{}, err
	}
	run, err := s.discoveryRunView(ctx, tx, runID, false)
	if err != nil {
		return DiscoveryRun{}, err
	}
	if err = tx.Commit(); err != nil {
		return DiscoveryRun{}, err
	}
	if run.Status != discovery.RunRunning {
		return run, ErrDiscoveryRunNotRunning
	}
	s.discoveryMu.RLock()
	cancel := s.discoveryCancels[runID]
	s.discoveryMu.RUnlock()
	if cancel == nil {
		return run, ErrDiscoveryRunNotRunning
	}
	cancel()
	return run, nil
}

// ListDiscoveryRunRecords pages a run's persisted records.
func (s *Store) ListDiscoveryRunRecords(ctx context.Context, actor, workspaceID, runID string, offset, limit int) ([]discovery.Record, int, error) {
	if offset < 0 || limit < 1 || limit > 500 {
		return nil, 0, discoveryInvalid("limit", "use an offset of zero or more and a limit between 1 and 500")
	}
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return nil, 0, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return nil, 0, err
	}
	run, err := readDiscoveryRun(ctx, tx, runID, false)
	if err != nil {
		return nil, 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT record FROM discovery_records WHERE run_id=? ORDER BY ordinal LIMIT ? OFFSET ?`, runID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	records := []discovery.Record{}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			rows.Close()
			return nil, 0, err
		}
		var record discovery.Record
		if json.Unmarshal(raw, &record) != nil {
			rows.Close()
			return nil, 0, ErrUnavailable
		}
		records = append(records, record)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	rows.Close()
	if err = tx.Commit(); err != nil {
		return nil, 0, err
	}
	return records, run.RecordCount, nil
}

type discoveryStart struct {
	run     DiscoveryRun
	scope   resolvedDiscoveryScope
	plan    discovery.Plan
	created bool
}

func (s *Store) beginDiscovery(ctx context.Context, actor, workspaceID, key string, input DiscoveryOptions) (discoveryStart, error) {
	var zero discoveryStart
	if actor == "" || key == "" {
		return zero, discoveryInvalid("idempotency_key", "actor and idempotency key required")
	}
	_, scope, plan, err := s.planDiscovery(ctx, actor, workspaceID, input)
	if err != nil {
		return zero, err
	}
	requestRaw, err := json.Marshal(struct {
		Scope       DiscoveryScope  `json:"scope"`
		ScopeDigest string          `json:"scope_digest"`
		Purpose     string          `json:"purpose"`
		Providers   []string        `json:"providers"`
		Query       discovery.Query `json:"query"`
		Limit       int             `json:"limit"`
		PageSize    int             `json:"page_size"`
	}{input.Scope, scope.digest, input.Purpose, providerKeys(plan), plan.Query, input.Limit, input.PageSize})
	if err != nil {
		return zero, err
	}
	requestHash := digest(requestRaw)
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return zero, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE drafts SET state=state WHERE 0`); err != nil {
		return zero, err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return zero, err
	}
	var storedHash, storedID string
	err = tx.QueryRowContext(ctx, `SELECT request_hash,id FROM discovery_runs WHERE actor=? AND request_key=?`, actor, key).Scan(&storedHash, &storedID)
	if err == nil {
		if storedHash != requestHash {
			return zero, ErrConflict
		}
		existing, readErr := s.discoveryRunView(ctx, tx, storedID, true)
		if readErr != nil {
			return zero, readErr
		}
		return discoveryStart{run: existing, created: false}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return zero, err
	}
	runID, err := newID("DRN-")
	if err != nil {
		return zero, err
	}
	createdAt := time.Now().UTC().Format(time.RFC3339Nano)
	planRaw, err := json.Marshal(plan)
	if err != nil {
		return zero, err
	}
	// Claim the run before the row commits so a competing request that wins the
	// write lock afterwards observes an active run rather than an interrupted one.
	s.markDiscoveryRunActive(runID, true)
	if _, err = tx.ExecContext(ctx, `INSERT INTO discovery_runs(id,actor,request_key,request_hash,purpose,scope_kind,scope_id,scope_digest,plan,plan_digest,status,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		runID, actor, key, requestHash, input.Purpose, input.Scope.Kind, input.Scope.ID, scope.digest, planRaw, plan.Digest, discovery.RunRunning, createdAt); err != nil {
		if duplicate, lookupErr := s.replayedDiscoveryRun(ctx, tx, actor, key, requestHash); lookupErr == nil {
			s.markDiscoveryRunActive(runID, false)
			return discoveryStart{run: duplicate, created: false}, nil
		}
		s.markDiscoveryRunActive(runID, false)
		return zero, err
	}
	if err = tx.Commit(); err != nil {
		s.markDiscoveryRunActive(runID, false)
		return zero, err
	}
	run := DiscoveryRun{
		ID: runID, Scope: input.Scope, ScopeDigest: scope.digest, Purpose: input.Purpose,
		Status: discovery.RunRunning, Plan: plan, Legs: plannedLegResults(plan), Records: []discovery.Record{},
		CreatedAt: createdAt,
	}
	return discoveryStart{run: run, scope: scope, plan: plan, created: true}, nil
}

func (s *Store) executeDiscovery(ctx context.Context, actor, workspaceID, runID string, scope resolvedDiscoveryScope, plan discovery.Plan) (DiscoveryRun, error) {
	result := s.discoveryEngine().Run(ctx, plan)
	persistCtx := context.WithoutCancel(ctx)
	if err := s.recordDiscoveryRun(persistCtx, actor, workspaceID, runID, scope, result); err != nil {
		s.markDiscoveryRunFailed(persistCtx, actor, workspaceID, runID, err)
		return DiscoveryRun{}, err
	}
	return s.GetDiscoveryRun(persistCtx, actor, workspaceID, runID)
}

func plannedLegResults(plan discovery.Plan) []discovery.LegResult {
	results := make([]discovery.LegResult, 0, len(plan.Legs))
	for _, leg := range plan.Legs {
		notes := append([]string(nil), leg.Translated.Notes...)
		status := ""
		if leg.Skipped {
			status = discovery.LegSkipped
			notes = append(notes, leg.SkipReason)
		}
		results = append(results, discovery.LegResult{
			Provider: leg.Provider, Status: status, Cap: leg.Cap, CapSource: leg.CapSource,
			PageSize: leg.PageSize, Translated: leg.Translated, Notes: notes,
		})
	}
	return results
}

func (s *Store) clearDiscoveryCancel(runID string) {
	s.discoveryMu.Lock()
	defer s.discoveryMu.Unlock()
	delete(s.discoveryCancels, runID)
}

func (s *Store) cancelDiscoveryRuns() {
	s.discoveryMu.Lock()
	cancels := make([]context.CancelFunc, 0, len(s.discoveryCancels))
	for _, cancel := range s.discoveryCancels {
		cancels = append(cancels, cancel)
	}
	s.discoveryMu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

// replayedDiscoveryRun resolves a competing insert of the same idempotency key.
func (s *Store) replayedDiscoveryRun(ctx context.Context, tx *sql.Tx, actor, key, requestHash string) (DiscoveryRun, error) {
	var storedHash, storedID string
	if err := tx.QueryRowContext(ctx, `SELECT request_hash,id FROM discovery_runs WHERE actor=? AND request_key=?`, actor, key).Scan(&storedHash, &storedID); err != nil {
		return DiscoveryRun{}, err
	}
	if storedHash != requestHash {
		return DiscoveryRun{}, ErrConflict
	}
	run, err := s.discoveryRunView(ctx, tx, storedID, true)
	if err != nil {
		return DiscoveryRun{}, err
	}
	if run.Status == discovery.RunRunning {
		return DiscoveryRun{}, ErrDiscoveryRunActive
	}
	run.Replayed = true
	return run, nil
}

func (s *Store) recordDiscoveryRun(ctx context.Context, actor, workspaceID, runID string, scope resolvedDiscoveryScope, result discovery.Result) error {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE drafts SET state=state WHERE 0`); err != nil {
		return err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return err
	}
	legInsert, err := tx.PrepareContext(ctx, `INSERT INTO discovery_legs(run_id,ordinal,provider,status,cap,cap_source,page_size,fetched,reported_total,translated,notes,error,started_at,finished_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer legInsert.Close()
	summaries := make([]map[string]any, 0, len(result.Legs))
	for ordinal, leg := range result.Legs {
		translated, err := json.Marshal(leg.Translated)
		if err != nil {
			return err
		}
		notes, err := json.Marshal(leg.Notes)
		if err != nil {
			return err
		}
		var failure []byte
		if leg.Error != nil {
			if failure, err = json.Marshal(leg.Error); err != nil {
				return err
			}
		}
		var reported sql.NullInt64
		if leg.ReportedTotal != nil {
			reported = sql.NullInt64{Int64: int64(*leg.ReportedTotal), Valid: true}
		}
		if _, err = legInsert.ExecContext(ctx, runID, ordinal, leg.Provider, leg.Status, leg.Cap, leg.CapSource, leg.PageSize, leg.Fetched, reported, translated, notes, failure, leg.StartedAt, leg.FinishedAt); err != nil {
			return err
		}
		summary := map[string]any{"provider": leg.Provider, "status": leg.Status, "fetched": leg.Fetched, "cap": leg.Cap, "cap_source": leg.CapSource}
		if leg.ReportedTotal != nil {
			summary["reported_total"] = *leg.ReportedTotal
		}
		if leg.Error != nil {
			summary["error_code"] = leg.Error.Code
		}
		summaries = append(summaries, summary)
	}
	recordInsert, err := tx.PrepareContext(ctx, `INSERT INTO discovery_records(id,run_id,ordinal,provider,provider_id,doi_normalized,title_key,year,record,duplicate_of) VALUES(?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer recordInsert.Close()
	for ordinal, record := range result.Records {
		recordID, err := newID("DCR-")
		if err != nil {
			return err
		}
		raw, err := json.Marshal(record)
		if err != nil {
			return err
		}
		var year sql.NullInt64
		if record.Year != nil {
			year = sql.NullInt64{Int64: int64(*record.Year), Valid: true}
		}
		if _, err = recordInsert.ExecContext(ctx, recordID, runID, ordinal, record.Provider, record.ProviderID, discovery.NormalizeDOI(record.DOI), discovery.TitleKey(record.Title), year, raw, record.DuplicateOf); err != nil {
			return err
		}
	}
	dataDigest := discoveryDataDigest(result.Legs, result.Records)
	if _, err = tx.ExecContext(ctx, `UPDATE discovery_runs SET status=?,record_count=?,duplicate_count=?,error=?,finished_at=?,data_digest=? WHERE id=? AND status=?`,
		result.Status, len(result.Records), result.DuplicateCount, result.Error, result.FinishedAt, dataDigest, runID, discovery.RunRunning); err != nil {
		return err
	}
	if err = appendWorkspaceAudit(ctx, tx, workspaceID, actor, "discovery_run", runID, "discovery_run", map[string]any{
		"purpose": result.Plan.Purpose, "scope_kind": scope.kind, "scope_id": scope.id, "scope_digest": scope.digest, "plan_digest": result.Plan.Digest,
		"status": result.Status, "record_count": len(result.Records), "duplicate_count": result.DuplicateCount,
		"data_digest": dataDigest, "legs": summaries,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func discoveryDataDigest(legs []discovery.LegResult, records []discovery.Record) string {
	raw, err := json.Marshal(struct {
		Legs    []discovery.LegResult `json:"legs"`
		Records []discovery.Record    `json:"records"`
	}{legs, records})
	if err != nil {
		return ""
	}
	return digest(raw)
}

// markDiscoveryRunFailed records that a run could not be persisted instead of
// leaving it looking actively in progress.
func (s *Store) markDiscoveryRunFailed(ctx context.Context, actor, workspaceID, runID string, failure error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return
	}
	defer db.Close()
	_, _ = db.ExecContext(ctx, `UPDATE discovery_runs SET status=?,error=? WHERE id=? AND status=?`,
		discovery.RunInterrupted, "the run could not be persisted: "+failure.Error(), runID, discovery.RunRunning)
}

func (s *Store) ListDiscoveryRuns(ctx context.Context, actor, workspaceID, scopeID string) ([]DiscoveryRun, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return nil, err
	}
	query := `SELECT id FROM discovery_runs`
	args := []any{}
	if scopeID != "" {
		query += ` WHERE scope_id=?`
		args = append(args, scopeID)
	}
	query += ` ORDER BY created_at DESC,id DESC LIMIT 100`
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	runs := make([]DiscoveryRun, 0, len(ids))
	for _, id := range ids {
		run, err := s.discoveryRunView(ctx, tx, id, false)
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return runs, nil
}

func (s *Store) GetDiscoveryRun(ctx context.Context, actor, workspaceID, runID string) (DiscoveryRun, error) {
	return s.getDiscoveryRun(ctx, actor, workspaceID, runID, true)
}

// GetDiscoveryRunSummary omits embedded records; clients page them separately.
func (s *Store) GetDiscoveryRunSummary(ctx context.Context, actor, workspaceID, runID string) (DiscoveryRun, error) {
	return s.getDiscoveryRun(ctx, actor, workspaceID, runID, false)
}

func (s *Store) getDiscoveryRun(ctx context.Context, actor, workspaceID, runID string, withRecords bool) (DiscoveryRun, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return DiscoveryRun{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return DiscoveryRun{}, err
	}
	defer tx.Rollback()
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return DiscoveryRun{}, err
	}
	run, err := s.discoveryRunView(ctx, tx, runID, withRecords)
	if err != nil {
		return DiscoveryRun{}, err
	}
	if err = tx.Commit(); err != nil {
		return DiscoveryRun{}, err
	}
	return run, nil
}

// discoveryRunView marks a row left in the running state by a terminated
// process as interrupted. A run this store is actively executing stays running.
func (s *Store) discoveryRunView(ctx context.Context, tx *sql.Tx, runID string, withRecords bool) (DiscoveryRun, error) {
	run, err := readDiscoveryRun(ctx, tx, runID, withRecords)
	if err != nil {
		return DiscoveryRun{}, err
	}
	if run.Status == discovery.RunRunning && !s.discoveryRunActive(runID) {
		run.Status = discovery.RunInterrupted
	}
	return run, nil
}

func (s *Store) markDiscoveryRunActive(runID string, active bool) {
	s.discoveryMu.Lock()
	defer s.discoveryMu.Unlock()
	if s.discoveryActive == nil {
		s.discoveryActive = map[string]bool{}
	}
	if active {
		s.discoveryActive[runID] = true
		return
	}
	delete(s.discoveryActive, runID)
}

func (s *Store) discoveryRunActive(runID string) bool {
	s.discoveryMu.RLock()
	defer s.discoveryMu.RUnlock()
	return s.discoveryActive[runID]
}

func readDiscoveryRun(ctx context.Context, tx *sql.Tx, runID string, withRecords bool) (DiscoveryRun, error) {
	var run DiscoveryRun
	var planRaw, planDigest, dataDigest string
	err := tx.QueryRowContext(ctx, `SELECT id,purpose,scope_kind,scope_id,scope_digest,plan,plan_digest,status,record_count,duplicate_count,error,created_at,finished_at,data_digest FROM discovery_runs WHERE id=?`, runID).
		Scan(&run.ID, &run.Purpose, &run.Scope.Kind, &run.Scope.ID, &run.ScopeDigest, &planRaw, &planDigest, &run.Status, &run.RecordCount, &run.DuplicateCount, &run.Error, &run.CreatedAt, &run.FinishedAt, &dataDigest)
	if errors.Is(err, sql.ErrNoRows) {
		return DiscoveryRun{}, ErrNotFound
	}
	if err != nil {
		return DiscoveryRun{}, err
	}
	if json.Unmarshal([]byte(planRaw), &run.Plan) != nil || run.Plan.Digest != planDigest || run.Plan.ComputedDigest() != planDigest {
		return DiscoveryRun{}, ErrUnavailable
	}
	legRows, err := tx.QueryContext(ctx, `SELECT provider,status,cap,cap_source,page_size,fetched,reported_total,translated,notes,error,started_at,finished_at FROM discovery_legs WHERE run_id=? ORDER BY ordinal`, runID)
	if err != nil {
		return DiscoveryRun{}, err
	}
	run.Legs = []discovery.LegResult{}
	for legRows.Next() {
		var leg discovery.LegResult
		var reported sql.NullInt64
		var translated, notes, failure []byte
		if err = legRows.Scan(&leg.Provider, &leg.Status, &leg.Cap, &leg.CapSource, &leg.PageSize, &leg.Fetched, &reported, &translated, &notes, &failure, &leg.StartedAt, &leg.FinishedAt); err != nil {
			legRows.Close()
			return DiscoveryRun{}, err
		}
		if json.Unmarshal(translated, &leg.Translated) != nil || json.Unmarshal(notes, &leg.Notes) != nil {
			legRows.Close()
			return DiscoveryRun{}, ErrUnavailable
		}
		if len(failure) > 0 {
			var providerError discovery.ProviderError
			if json.Unmarshal(failure, &providerError) != nil {
				legRows.Close()
				return DiscoveryRun{}, ErrUnavailable
			}
			leg.Error = &providerError
		}
		if reported.Valid {
			total := int(reported.Int64)
			leg.ReportedTotal = &total
		}
		run.Legs = append(run.Legs, leg)
	}
	if err = legRows.Err(); err != nil {
		legRows.Close()
		return DiscoveryRun{}, err
	}
	legRows.Close()
	if !withRecords {
		return run, nil
	}
	recordRows, err := tx.QueryContext(ctx, `SELECT record FROM discovery_records WHERE run_id=? ORDER BY ordinal LIMIT ?`, runID, MaxDiscoveryRecordsRead+1)
	if err != nil {
		return DiscoveryRun{}, err
	}
	defer recordRows.Close()
	run.Records = []discovery.Record{}
	for recordRows.Next() {
		var raw []byte
		if err = recordRows.Scan(&raw); err != nil {
			return DiscoveryRun{}, err
		}
		var record discovery.Record
		if json.Unmarshal(raw, &record) != nil {
			return DiscoveryRun{}, ErrUnavailable
		}
		run.Records = append(run.Records, record)
	}
	if err = recordRows.Err(); err != nil {
		return DiscoveryRun{}, err
	}
	if len(run.Records) > MaxDiscoveryRecordsRead {
		run.Records = run.Records[:MaxDiscoveryRecordsRead]
		run.RecordsTruncated = true
	}
	if !run.RecordsTruncated && run.Status != discovery.RunRunning && discoveryDataDigest(run.Legs, run.Records) != dataDigest {
		return DiscoveryRun{}, fmt.Errorf("discovery data digest mismatch: %w", ErrUnavailable)
	}
	return run, nil
}

func validateDiscoveryScope(scope DiscoveryScope) error {
	switch scope.Kind {
	case "draft", "review":
	default:
		return discoveryInvalid("scope.kind", "use draft or review")
	}
	if strings.TrimSpace(scope.ID) == "" {
		return discoveryInvalid("scope.id", "provide the draft or review identifier")
	}
	return nil
}

func queryFromIntent(intent inception.Intent) (discovery.Query, []string) {
	query := discovery.Query{FromYear: intent.Start, ToYear: intent.End}
	for _, concept := range intent.Concepts {
		terms := append([]string{concept.Text}, concept.Synonyms...)
		operator := "OR"
		if concept.Operator != nil {
			operator = *concept.Operator
		}
		query.Concepts = append(query.Concepts, discovery.Concept{Terms: terms, Operator: operator})
	}
	if intent.LanguageScope != nil && intent.LanguageScope.Mode == "restricted" {
		query.Languages = append([]string(nil), intent.LanguageScope.Languages...)
	}
	return query, append([]string(nil), intent.Databases...)
}

func openAccessWarning(preference *bool) []string {
	if preference != nil && *preference {
		return []string{"open-access preference is recorded in the draft but was not applied as a search filter"}
	}
	return nil
}

type protocolSearchStrategy struct {
	CoreConcepts []struct {
		Concept         string   `json:"concept"`
		Synonyms        []string `json:"synonyms"`
		BooleanOperator *string  `json:"boolean_operator"`
	} `json:"core_concepts"`
	TargetDatabases []string `json:"target_databases"`
	DateRange       struct {
		StartYear *int `json:"start_year"`
		EndYear   *int `json:"end_year"`
	} `json:"date_range"`
	LanguageScope *struct {
		Mode      string   `json:"mode"`
		Languages []string `json:"languages"`
	} `json:"language_scope"`
	Languages           []string `json:"languages"`
	OpenAccessPreferred bool     `json:"open_access_preferred"`
}

func decodeProtocolSearchStrategy(raw []byte) (protocolSearchStrategy, error) {
	var protocol struct {
		SearchStrategy protocolSearchStrategy `json:"search_strategy"`
	}
	if err := json.Unmarshal(raw, &protocol); err != nil {
		return protocolSearchStrategy{}, err
	}
	return protocol.SearchStrategy, nil
}

func (strategy protocolSearchStrategy) query() (discovery.Query, []string) {
	query := discovery.Query{FromYear: strategy.DateRange.StartYear, ToYear: strategy.DateRange.EndYear}
	for _, concept := range strategy.CoreConcepts {
		terms := append([]string{concept.Concept}, concept.Synonyms...)
		operator := "OR"
		if concept.BooleanOperator != nil {
			operator = *concept.BooleanOperator
		}
		query.Concepts = append(query.Concepts, discovery.Concept{Terms: terms, Operator: operator})
	}
	query.Languages = append(query.Languages, strategy.Languages...)
	if strategy.LanguageScope != nil && strategy.LanguageScope.Mode == "restricted" {
		query.Languages = append(query.Languages, strategy.LanguageScope.Languages...)
	}
	return query, append([]string(nil), strategy.TargetDatabases...)
}

func (q DiscoveryQuery) query() discovery.Query {
	query := discovery.Query{FromYear: q.FromYear, ToYear: q.ToYear, Languages: append([]string(nil), q.Languages...), OpenAccess: q.OpenAccess}
	for _, concept := range q.Concepts {
		query.Concepts = append(query.Concepts, discovery.Concept{Terms: append([]string(nil), concept.Terms...), Operator: concept.Operator})
	}
	return query
}

func discoveryError(err error) error {
	var invalid *discovery.Invalid
	if errors.As(err, &invalid) {
		return discoveryInvalid(invalid.Field, invalid.Message)
	}
	return err
}

func providerKeys(plan discovery.Plan) []string {
	keys := make([]string, 0, len(plan.Legs))
	for _, leg := range plan.Legs {
		keys = append(keys, leg.Provider)
	}
	return keys
}
