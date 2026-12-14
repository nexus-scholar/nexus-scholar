package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"app/internal/citations"
	"app/internal/discovery"
)

var (
	ErrChaseRunActive     = errors.New("a citation chase with this key is still active")
	ErrChaseRunNotRunning = errors.New("citation chase is not running")
)

// chasePurpose labels the only run kind this slice records. A chase has
// explicit seeds, so it is neither a harvest, exploratory search nor recall.
const chasePurpose = "citation_chase"

type ChaseInvalid struct{ Field, Message string }

func (e *ChaseInvalid) Error() string { return e.Field + ": " + e.Message }

func chaseInvalid(field, message string) error {
	return &ChaseInvalid{Field: field, Message: message}
}

// ChaseOptions is one citation chase request. Scope is the authority the run is
// bound to (a draft or a confirmed review); seeds are explicit records rather
// than a search query. Providers and directions default to the registry's, and
// Limit is the global record cap shared by all legs.
type ChaseOptions struct {
	Scope      DiscoveryScope         `json:"scope"`
	Seeds      []discovery.Identifier `json:"seeds"`
	Providers  []string               `json:"providers,omitempty"`
	Directions []string               `json:"directions,omitempty"`
	FromYear   *int                   `json:"from_year,omitempty"`
	ToYear     *int                   `json:"to_year,omitempty"`
	PerLegCap  int                    `json:"per_leg_cap,omitempty"`
	Limit      int                    `json:"limit,omitempty"`
	PageSize   int                    `json:"page_size,omitempty"`
}

// ChaseRun is one durable chase. Status is the result status while running and
// after completion; AggregateStatus summarizes the persisted legs without the
// cancellation override. Candidates and Edges are bounded on read and paged
// separately, with their counts remaining authoritative.
type ChaseRun struct {
	ID                  string                `json:"id"`
	Scope               DiscoveryScope        `json:"scope"`
	ScopeDigest         string                `json:"scope_digest"`
	Purpose             string                `json:"purpose"`
	Lineage             string                `json:"lineage"`
	Status              string                `json:"status"`
	AggregateStatus     string                `json:"aggregate_status,omitempty"`
	Options             ChaseOptions          `json:"options"`
	Legs                []citations.LegResult `json:"legs"`
	Candidates          []citations.Candidate `json:"candidates,omitempty"`
	Edges               []citations.Edge      `json:"edges,omitempty"`
	LegCount            int                   `json:"leg_count"`
	CandidateCount      int                   `json:"candidate_count"`
	EdgeCount           int                   `json:"edge_count"`
	ExcludedCount       int                   `json:"excluded_count"`
	CandidatesTruncated bool                  `json:"candidates_truncated,omitempty"`
	EdgesTruncated      bool                  `json:"edges_truncated,omitempty"`
	Warnings            []string              `json:"warnings"`
	Error               string                `json:"error,omitempty"`
	CancelledAt         string                `json:"cancelled_at,omitempty"`
	CreatedAt           string                `json:"created_at"`
	FinishedAt          string                `json:"finished_at,omitempty"`
	Replayed            bool                  `json:"replayed,omitempty"`

	dataDigest string
}

// MaxChaseCandidatesRead and MaxChaseEdgesRead bound one run response; the
// stored counts remain the authoritative totals.
const (
	MaxChaseCandidatesRead = 2000
	MaxChaseEdgesRead      = 2000
)

type resolvedChaseScope struct {
	kind   string
	id     string
	digest string
}

type resolvedChase struct {
	scope   resolvedChaseScope
	options ChaseOptions
	engine  *discovery.Engine
}

// StartChase executes a chase synchronously for callers inside the app. HTTP
// runs use StartChaseAsync so the UI can poll and cancel.
func (s *Store) StartChase(ctx context.Context, actor, workspaceID, key string, input ChaseOptions) (ChaseRun, error) {
	start, err := s.beginChase(ctx, actor, workspaceID, key, input)
	if err != nil {
		return ChaseRun{}, err
	}
	if !start.created {
		if start.run.Status == discovery.RunRunning {
			return ChaseRun{}, ErrChaseRunActive
		}
		start.run.Replayed = true
		return start.run, nil
	}
	defer s.markChaseRunActive(start.run.ID, false)
	return s.executeChase(ctx, actor, workspaceID, start.run.ID, start.scope, start.engine, start.options)
}

// StartChaseAsync creates the durable run and returns immediately. The request
// context is not the run context; only CancelChase or Close stops it.
func (s *Store) StartChaseAsync(ctx context.Context, actor, workspaceID, key string, input ChaseOptions) (ChaseRun, error) {
	start, err := s.beginChase(context.WithoutCancel(ctx), actor, workspaceID, key, input)
	if err != nil {
		return ChaseRun{}, err
	}
	if !start.created {
		start.run.Replayed = true
		return start.run, nil
	}
	runCtx, cancel := context.WithCancel(context.Background())
	s.chaseMu.Lock()
	s.chaseCancels[start.run.ID] = cancel
	s.chaseMu.Unlock()
	s.chaseWG.Add(1)
	go func() {
		defer s.chaseWG.Done()
		defer cancel()
		defer s.clearChaseCancel(start.run.ID)
		defer s.markChaseRunActive(start.run.ID, false)
		_, _ = s.executeChase(runCtx, actor, workspaceID, start.run.ID, start.scope, start.engine, start.options)
	}()
	return start.run, nil
}

// CancelChase stops an in-process run. Persistence of the partial result
// continues on a detached context, so the run ends as cancelled, not
// interrupted.
func (s *Store) CancelChase(ctx context.Context, actor, workspaceID, runID string) (ChaseRun, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return ChaseRun{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ChaseRun{}, err
	}
	defer tx.Rollback()
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return ChaseRun{}, err
	}
	run, err := s.chaseRunView(ctx, tx, runID, false)
	if err != nil {
		return ChaseRun{}, err
	}
	if err = tx.Commit(); err != nil {
		return ChaseRun{}, err
	}
	if run.Status != discovery.RunRunning {
		return run, ErrChaseRunNotRunning
	}
	s.chaseMu.RLock()
	cancel := s.chaseCancels[runID]
	s.chaseMu.RUnlock()
	if cancel == nil {
		return run, ErrChaseRunNotRunning
	}
	cancel()
	return run, nil
}

type chaseStart struct {
	run     ChaseRun
	scope   resolvedChaseScope
	options citations.Options
	engine  *discovery.Engine
	created bool
}

func (s *Store) beginChase(ctx context.Context, actor, workspaceID, key string, input ChaseOptions) (chaseStart, error) {
	var zero chaseStart
	if actor == "" || key == "" {
		return zero, chaseInvalid("idempotency_key", "actor and idempotency key required")
	}
	resolved, err := s.resolveChase(ctx, actor, workspaceID, input)
	if err != nil {
		return zero, err
	}
	requestRaw, err := json.Marshal(struct {
		Scope       DiscoveryScope         `json:"scope"`
		ScopeDigest string                 `json:"scope_digest"`
		Seeds       []discovery.Identifier `json:"seeds"`
		Providers   []string               `json:"providers"`
		Directions  []string               `json:"directions"`
		FromYear    *int                   `json:"from_year"`
		ToYear      *int                   `json:"to_year"`
		PerLegCap   int                    `json:"per_leg_cap"`
		Limit       int                    `json:"limit"`
		PageSize    int                    `json:"page_size"`
	}{
		resolved.options.Scope, resolved.scope.digest, resolved.options.Seeds, resolved.options.Providers,
		resolved.options.Directions, resolved.options.FromYear, resolved.options.ToYear,
		resolved.options.PerLegCap, resolved.options.Limit, resolved.options.PageSize,
	})
	if err != nil {
		return zero, err
	}
	requestHash := digest(requestRaw)
	optionsRaw, err := json.Marshal(resolved.options)
	if err != nil {
		return zero, err
	}
	optionsDigest := digest(optionsRaw)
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
	err = tx.QueryRowContext(ctx, `SELECT request_hash,id FROM chase_runs WHERE actor=? AND request_key=?`, actor, key).Scan(&storedHash, &storedID)
	if err == nil {
		if storedHash != requestHash {
			return zero, ErrConflict
		}
		existing, readErr := s.chaseRunView(ctx, tx, storedID, true)
		if readErr != nil {
			return zero, readErr
		}
		return chaseStart{run: existing}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return zero, err
	}
	runID, err := newID("CHR-")
	if err != nil {
		return zero, err
	}
	createdAt := time.Now().UTC().Format(time.RFC3339Nano)
	// Claim the run before the row commits so a competing request that wins
	// the write lock afterwards observes an active run, not an interrupted one.
	s.markChaseRunActive(runID, true)
	if _, err = tx.ExecContext(ctx, `INSERT INTO chase_runs(id,actor,request_key,request_hash,purpose,lineage,scope_kind,scope_id,scope_digest,options,options_digest,status,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		runID, actor, key, requestHash, chasePurpose, chaseLineageID(resolved.scope), resolved.scope.kind, resolved.scope.id, resolved.scope.digest, optionsRaw, optionsDigest, discovery.RunRunning, createdAt); err != nil {
		if duplicate, lookupErr := s.replayedChaseRun(ctx, tx, actor, key, requestHash); lookupErr == nil {
			s.markChaseRunActive(runID, false)
			return chaseStart{run: duplicate}, nil
		}
		s.markChaseRunActive(runID, false)
		return zero, err
	}
	if err = tx.Commit(); err != nil {
		s.markChaseRunActive(runID, false)
		return zero, err
	}
	run := ChaseRun{
		ID: runID, Scope: resolved.options.Scope, ScopeDigest: resolved.scope.digest,
		Purpose: chasePurpose, Lineage: chaseLineageID(resolved.scope),
		Status: discovery.RunRunning, Options: resolved.options,
		Legs: []citations.LegResult{}, Warnings: []string{}, CreatedAt: createdAt,
	}
	return chaseStart{run: run, scope: resolved.scope, options: resolved.options.citations(), engine: resolved.engine, created: true}, nil
}

func chaseLineageID(scope resolvedChaseScope) string {
	return fmt.Sprintf("%s:%s@%s", scope.kind, scope.id, scope.digest)
}

func (s *Store) executeChase(ctx context.Context, actor, workspaceID, runID string, scope resolvedChaseScope, engine *discovery.Engine, options citations.Options) (ChaseRun, error) {
	result, runErr := citations.Run(ctx, engine, options)
	persistCtx := context.WithoutCancel(ctx)
	if err := s.recordChaseRun(persistCtx, actor, workspaceID, runID, scope, result); err != nil {
		s.markChaseRunFailed(persistCtx, actor, workspaceID, runID, err)
		return ChaseRun{}, err
	}
	run, err := s.getChaseRun(persistCtx, actor, workspaceID, runID, true)
	if err != nil {
		return ChaseRun{}, err
	}
	if runErr != nil && result.Status != citations.StatusCancelled {
		return ChaseRun{}, runErr
	}
	return run, nil
}

func (s *Store) recordChaseRun(ctx context.Context, actor, workspaceID, runID string, scope resolvedChaseScope, result citations.Result) error {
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
	legInsert, err := tx.PrepareContext(ctx, `INSERT INTO chase_legs(run_id,ordinal,provider,direction,seed,from_year,to_year,status,skip_reason,failure_reason,error,cap,cap_source,fetched,reported_total,bounded,capped,warnings) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer legInsert.Close()
	legOrdinals := map[string]int{}
	summaries := make([]map[string]any, 0, len(result.Legs))
	for ordinal, leg := range result.Legs {
		seedRaw, err := json.Marshal(leg.Seed)
		if err != nil {
			return err
		}
		warnings, err := json.Marshal(leg.Warnings)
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
		if _, err = legInsert.ExecContext(ctx, runID, ordinal, leg.Provider, leg.Direction, seedRaw, nullInt(leg.FromYear), nullInt(leg.ToYear), leg.Status, leg.SkipReason, leg.FailureReason, failure, leg.Cap, leg.CapSource, leg.Fetched, reported, boolInt(leg.Bounded), boolInt(leg.Capped), warnings); err != nil {
			return err
		}
		legOrdinals[chaseLegKey(leg.Provider, leg.Direction, leg.Seed)] = ordinal
		summary := map[string]any{
			"provider": leg.Provider, "direction": leg.Direction, "seed": leg.Seed,
			"status": leg.Status, "fetched": leg.Fetched, "cap": leg.Cap, "cap_source": leg.CapSource,
		}
		if leg.SkipReason != "" {
			summary["skip_reason"] = leg.SkipReason
		}
		if leg.ReportedTotal != nil {
			summary["reported_total"] = *leg.ReportedTotal
		}
		if leg.Error != nil {
			summary["error_code"] = leg.Error.Code
		}
		summaries = append(summaries, summary)
	}
	edgeInsert, err := tx.PrepareContext(ctx, `INSERT INTO citation_edges(id,run_id,leg_ordinal,ordinal,direction,from_endpoint,to_endpoint,from_key,to_key) VALUES(?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer edgeInsert.Close()
	for ordinal, edge := range result.Edges {
		from, to := chaseNormalizeEndpoint(edge.From), chaseNormalizeEndpoint(edge.To)
		fromRaw, err := json.Marshal(from)
		if err != nil {
			return err
		}
		toRaw, err := json.Marshal(to)
		if err != nil {
			return err
		}
		legOrdinal, ok := legOrdinals[chaseLegKey(edge.Leg.Provider, edge.Leg.Direction, edge.Leg.Seed)]
		if !ok {
			return fmt.Errorf("citation edge has no persisted leg: %w", ErrUnavailable)
		}
		edgeID, err := newID("CED-")
		if err != nil {
			return err
		}
		if _, err = edgeInsert.ExecContext(ctx, edgeID, runID, legOrdinal, ordinal, edge.Leg.Direction, fromRaw, toRaw, chaseEndpointKey(from), chaseEndpointKey(to)); err != nil {
			return err
		}
	}
	candidateInsert, err := tx.PrepareContext(ctx, `INSERT INTO chase_candidates(id,run_id,ordinal,identity_key,record,legs,merged) VALUES(?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer candidateInsert.Close()
	for ordinal, candidate := range result.Candidates {
		identity := candidate.Identity()
		if identity == "" {
			return fmt.Errorf("chase candidate has no identity: %w", ErrUnavailable)
		}
		recordRaw, err := json.Marshal(candidate.Record)
		if err != nil {
			return err
		}
		legsRaw, err := json.Marshal(candidate.Legs)
		if err != nil {
			return err
		}
		candidateID, err := newID("CCD-")
		if err != nil {
			return err
		}
		if _, err = candidateInsert.ExecContext(ctx, candidateID, runID, ordinal, identity, recordRaw, legsRaw, candidate.Merged); err != nil {
			return err
		}
	}
	dataDigest := chaseDataDigest(result.Legs, result.Candidates, result.Edges)
	aggregate := chaseAggregateStatus(result.Legs)
	warningsRaw, err := json.Marshal(result.Warnings)
	if err != nil {
		return err
	}
	cancelledAt := ""
	if result.Status == citations.StatusCancelled {
		cancelledAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	finishedAt := time.Now().UTC().Format(time.RFC3339Nano)
	update, err := tx.ExecContext(ctx, `UPDATE chase_runs SET status=?,aggregate_status=?,data_digest=?,leg_count=?,candidate_count=?,edge_count=?,excluded_count=?,warnings=?,error=?,cancelled_at=?,finished_at=? WHERE id=? AND status=?`,
		result.Status, aggregate, dataDigest, len(result.Legs), len(result.Candidates), len(result.Edges), result.Excluded, warningsRaw, result.Error, cancelledAt, finishedAt, runID, discovery.RunRunning)
	if err != nil {
		return err
	}
	if changed, err := update.RowsAffected(); err != nil || changed != 1 {
		return ErrConflict
	}
	if err = appendWorkspaceAudit(ctx, tx, workspaceID, actor, "chase_run", runID, "chase_run", map[string]any{
		"purpose": chasePurpose, "scope_kind": scope.kind, "scope_id": scope.id, "scope_digest": scope.digest, "lineage": chaseLineageID(scope),
		"status": result.Status, "aggregate_status": aggregate, "leg_count": len(result.Legs),
		"candidate_count": len(result.Candidates), "edge_count": len(result.Edges), "excluded_count": result.Excluded,
		"data_digest": dataDigest, "legs": summaries,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) markChaseRunFailed(ctx context.Context, actor, workspaceID, runID string, failure error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return
	}
	defer db.Close()
	_, _ = db.ExecContext(ctx, `UPDATE chase_runs SET status=?,error=? WHERE id=? AND status=?`,
		discovery.RunInterrupted, "the run could not be persisted: "+failure.Error(), runID, discovery.RunRunning)
}

func (s *Store) ListChases(ctx context.Context, actor, workspaceID, scopeID string) ([]ChaseRun, error) {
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
	query := `SELECT id FROM chase_runs`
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
	runs := make([]ChaseRun, 0, len(ids))
	for _, id := range ids {
		run, err := s.chaseRunView(ctx, tx, id, false)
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

func (s *Store) GetChaseRun(ctx context.Context, actor, workspaceID, runID string) (ChaseRun, error) {
	return s.getChaseRun(ctx, actor, workspaceID, runID, true)
}

// GetChaseRunSummary omits embedded candidates and edges; clients page them
// separately.
func (s *Store) GetChaseRunSummary(ctx context.Context, actor, workspaceID, runID string) (ChaseRun, error) {
	return s.getChaseRun(ctx, actor, workspaceID, runID, false)
}

func (s *Store) getChaseRun(ctx context.Context, actor, workspaceID, runID string, withContent bool) (ChaseRun, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return ChaseRun{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ChaseRun{}, err
	}
	defer tx.Rollback()
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return ChaseRun{}, err
	}
	run, err := s.chaseRunView(ctx, tx, runID, withContent)
	if err != nil {
		return ChaseRun{}, err
	}
	if err = tx.Commit(); err != nil {
		return ChaseRun{}, err
	}
	return run, nil
}

// ListChaseCandidates pages a run's merged candidates in first-seen order.
func (s *Store) ListChaseCandidates(ctx context.Context, actor, workspaceID, runID string, offset, limit int) ([]citations.Candidate, int, error) {
	run, tx, db, err := s.chasePageTx(ctx, actor, workspaceID, runID, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	defer db.Close()
	defer tx.Rollback()
	candidates, err := readChaseCandidateRows(ctx, tx, runID, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	if err = tx.Commit(); err != nil {
		return nil, 0, err
	}
	return candidates, run.CandidateCount, nil
}

// ListChaseEdges pages a run's ordered citation edges.
func (s *Store) ListChaseEdges(ctx context.Context, actor, workspaceID, runID string, offset, limit int) ([]citations.Edge, int, error) {
	run, tx, db, err := s.chasePageTx(ctx, actor, workspaceID, runID, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	defer db.Close()
	defer tx.Rollback()
	edges, err := readChaseEdgeRows(ctx, tx, runID, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	if err = tx.Commit(); err != nil {
		return nil, 0, err
	}
	return edges, run.EdgeCount, nil
}

func (s *Store) chasePageTx(ctx context.Context, actor, workspaceID, runID string, offset, limit int) (ChaseRun, *sql.Tx, *sql.DB, error) {
	if offset < 0 || limit < 1 || limit > 500 {
		return ChaseRun{}, nil, nil, chaseInvalid("limit", "use an offset of zero or more and a limit between 1 and 500")
	}
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return ChaseRun{}, nil, nil, err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		db.Close()
		return ChaseRun{}, nil, nil, err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		tx.Rollback()
		db.Close()
		return ChaseRun{}, nil, nil, err
	}
	run, err := readChaseRunHeader(ctx, tx, runID)
	if err != nil {
		tx.Rollback()
		db.Close()
		return ChaseRun{}, nil, nil, err
	}
	return run, tx, db, nil
}

// chaseRunView marks a row left in the running state by a terminated process as
// interrupted. A run this store is actively executing stays running.
func (s *Store) chaseRunView(ctx context.Context, tx *sql.Tx, runID string, withContent bool) (ChaseRun, error) {
	run, err := s.readChaseRun(ctx, tx, runID, withContent)
	if err != nil {
		return ChaseRun{}, err
	}
	if run.Status == discovery.RunRunning && !s.chaseRunActive(runID) {
		run.Status = discovery.RunInterrupted
	}
	return run, nil
}

func (s *Store) readChaseRun(ctx context.Context, tx *sql.Tx, runID string, withContent bool) (ChaseRun, error) {
	run, err := readChaseRunHeader(ctx, tx, runID)
	if err != nil {
		return ChaseRun{}, err
	}
	dataDigest := run.dataDigest
	run.Legs, err = readChaseLegs(ctx, tx, runID)
	if err != nil {
		return ChaseRun{}, err
	}
	if run.LegCount != len(run.Legs) {
		return ChaseRun{}, ErrUnavailable
	}
	if !withContent {
		return run, nil
	}
	candidates, err := readChaseCandidateRows(ctx, tx, runID, 0, MaxChaseCandidatesRead+1)
	if err != nil {
		return ChaseRun{}, err
	}
	if len(candidates) > MaxChaseCandidatesRead {
		candidates = candidates[:MaxChaseCandidatesRead]
		run.CandidatesTruncated = true
	}
	run.Candidates = candidates
	edges, err := readChaseEdgeRows(ctx, tx, runID, 0, MaxChaseEdgesRead+1)
	if err != nil {
		return ChaseRun{}, err
	}
	if len(edges) > MaxChaseEdgesRead {
		edges = edges[:MaxChaseEdgesRead]
		run.EdgesTruncated = true
	}
	run.Edges = edges
	if !run.CandidatesTruncated && run.CandidateCount != len(run.Candidates) {
		return ChaseRun{}, ErrUnavailable
	}
	if !run.EdgesTruncated && run.EdgeCount != len(run.Edges) {
		return ChaseRun{}, ErrUnavailable
	}
	if dataDigest != "" && run.Status != discovery.RunRunning && !run.CandidatesTruncated && !run.EdgesTruncated {
		if chaseDataDigest(run.Legs, run.Candidates, run.Edges) != dataDigest {
			return ChaseRun{}, fmt.Errorf("chase data digest mismatch: %w", ErrUnavailable)
		}
	}
	return run, nil
}

// readChaseRunHeader verifies the stored options against their digest and the
// run's scope columns. It deliberately leaves the raw status unmapped.
func readChaseRunHeader(ctx context.Context, tx *sql.Tx, runID string) (ChaseRun, error) {
	var run ChaseRun
	var optionsRaw, optionsDigest, warningsRaw string
	err := tx.QueryRowContext(ctx, `SELECT id,scope_kind,scope_id,scope_digest,purpose,lineage,options,options_digest,status,aggregate_status,leg_count,candidate_count,edge_count,excluded_count,warnings,error,cancelled_at,created_at,finished_at,data_digest FROM chase_runs WHERE id=?`, runID).
		Scan(&run.ID, &run.Scope.Kind, &run.Scope.ID, &run.ScopeDigest, &run.Purpose, &run.Lineage, &optionsRaw, &optionsDigest, &run.Status, &run.AggregateStatus, &run.LegCount, &run.CandidateCount, &run.EdgeCount, &run.ExcludedCount, &warningsRaw, &run.Error, &run.CancelledAt, &run.CreatedAt, &run.FinishedAt, &run.dataDigest)
	if errors.Is(err, sql.ErrNoRows) {
		return ChaseRun{}, ErrNotFound
	}
	if err != nil {
		return ChaseRun{}, err
	}
	if digest([]byte(optionsRaw)) != optionsDigest || json.Unmarshal([]byte(optionsRaw), &run.Options) != nil ||
		run.Options.Scope.Kind != run.Scope.Kind || run.Options.Scope.ID != run.Scope.ID {
		return ChaseRun{}, ErrUnavailable
	}
	if json.Unmarshal([]byte(warningsRaw), &run.Warnings) != nil {
		return ChaseRun{}, ErrUnavailable
	}
	if run.Warnings == nil {
		run.Warnings = []string{}
	}
	return run, nil
}

func readChaseLegs(ctx context.Context, tx *sql.Tx, runID string) ([]citations.LegResult, error) {
	rows, err := tx.QueryContext(ctx, `SELECT provider,direction,seed,from_year,to_year,status,skip_reason,failure_reason,error,cap,cap_source,fetched,reported_total,bounded,capped,warnings FROM chase_legs WHERE run_id=? ORDER BY ordinal`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	legs := []citations.LegResult{}
	for rows.Next() {
		var leg citations.LegResult
		var seedRaw, failure, warningsRaw []byte
		var fromYear, toYear, reported sql.NullInt64
		var bounded, capped int
		if err = rows.Scan(&leg.Provider, &leg.Direction, &seedRaw, &fromYear, &toYear, &leg.Status, &leg.SkipReason, &leg.FailureReason, &failure, &leg.Cap, &leg.CapSource, &leg.Fetched, &reported, &bounded, &capped, &warningsRaw); err != nil {
			return nil, err
		}
		if json.Unmarshal(seedRaw, &leg.Seed) != nil || json.Unmarshal(warningsRaw, &leg.Warnings) != nil {
			return nil, ErrUnavailable
		}
		leg.FromYear, leg.ToYear = intFromNull(fromYear), intFromNull(toYear)
		leg.ReportedTotal = intFromNull(reported)
		leg.Bounded, leg.Capped = bounded == 1, capped == 1
		if len(failure) > 0 {
			var providerError discovery.ProviderError
			if json.Unmarshal(failure, &providerError) != nil {
				return nil, ErrUnavailable
			}
			leg.Error = &providerError
		}
		legs = append(legs, leg)
	}
	return legs, rows.Err()
}

func readChaseCandidateRows(ctx context.Context, tx *sql.Tx, runID string, offset, limit int) ([]citations.Candidate, error) {
	rows, err := tx.QueryContext(ctx, `SELECT identity_key,record,legs,merged FROM chase_candidates WHERE run_id=? ORDER BY ordinal LIMIT ? OFFSET ?`, runID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	candidates := []citations.Candidate{}
	for rows.Next() {
		var identity string
		var recordRaw, legsRaw []byte
		var candidate citations.Candidate
		if err = rows.Scan(&identity, &recordRaw, &legsRaw, &candidate.Merged); err != nil {
			return nil, err
		}
		if json.Unmarshal(recordRaw, &candidate.Record) != nil || json.Unmarshal(legsRaw, &candidate.Legs) != nil {
			return nil, ErrUnavailable
		}
		if candidate.Identity() != identity {
			return nil, ErrUnavailable
		}
		candidates = append(candidates, candidate)
	}
	return candidates, rows.Err()
}

func readChaseEdgeRows(ctx context.Context, tx *sql.Tx, runID string, offset, limit int) ([]citations.Edge, error) {
	rows, err := tx.QueryContext(ctx, `SELECT e.from_endpoint,e.to_endpoint,e.direction,e.from_key,e.to_key,l.provider,l.seed FROM citation_edges e JOIN chase_legs l ON l.run_id=e.run_id AND l.ordinal=e.leg_ordinal WHERE e.run_id=? ORDER BY e.ordinal LIMIT ? OFFSET ?`, runID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	edges := []citations.Edge{}
	for rows.Next() {
		var fromRaw, toRaw, seedRaw []byte
		var direction, fromKey, toKey, provider string
		if err = rows.Scan(&fromRaw, &toRaw, &direction, &fromKey, &toKey, &provider, &seedRaw); err != nil {
			return nil, err
		}
		var edge citations.Edge
		if json.Unmarshal(fromRaw, &edge.From) != nil || json.Unmarshal(toRaw, &edge.To) != nil || json.Unmarshal(seedRaw, &edge.Leg.Seed) != nil {
			return nil, ErrUnavailable
		}
		from, to := chaseNormalizeEndpoint(edge.From), chaseNormalizeEndpoint(edge.To)
		if chaseEndpointKey(from) != fromKey || chaseEndpointKey(to) != toKey {
			return nil, ErrUnavailable
		}
		edge.From, edge.To = from, to
		edge.Leg.Provider, edge.Leg.Direction = provider, direction
		edges = append(edges, edge)
	}
	return edges, rows.Err()
}

func (s *Store) resolveChase(ctx context.Context, actor, workspaceID string, input ChaseOptions) (resolvedChase, error) {
	engine := s.discoveryEngine()
	if err := validateDiscoveryScope(input.Scope); err != nil {
		var invalid *DiscoveryInvalid
		if errors.As(err, &invalid) {
			return resolvedChase{}, chaseInvalid(invalid.Field, invalid.Message)
		}
		return resolvedChase{}, err
	}
	scope, err := s.resolveChaseScope(ctx, actor, workspaceID, input.Scope)
	if err != nil {
		return resolvedChase{}, err
	}
	seeds, err := normalizeChaseSeeds(input.Seeds)
	if err != nil {
		return resolvedChase{}, err
	}
	providers, err := normalizeChaseProviders(engine, input.Providers)
	if err != nil {
		return resolvedChase{}, err
	}
	directions, err := normalizeChaseDirections(input.Directions)
	if err != nil {
		return resolvedChase{}, err
	}
	if err := validateChaseWindow(input.FromYear, input.ToYear); err != nil {
		return resolvedChase{}, err
	}
	if input.PerLegCap < 0 {
		return resolvedChase{}, chaseInvalid("per_leg_cap", "must not be negative")
	}
	if input.Limit < 0 {
		return resolvedChase{}, chaseInvalid("limit", "must not be negative")
	}
	if input.PageSize < 0 {
		return resolvedChase{}, chaseInvalid("page_size", "must not be negative")
	}
	pageSize := input.PageSize
	if pageSize == 0 {
		pageSize = discovery.DefaultPageSize
	}
	options := ChaseOptions{
		Scope: input.Scope, Seeds: seeds, Providers: providers, Directions: directions,
		FromYear: input.FromYear, ToYear: input.ToYear,
		PerLegCap: input.PerLegCap, Limit: input.Limit, PageSize: pageSize,
	}
	return resolvedChase{scope: scope, options: options, engine: engine}, nil
}

// resolveChaseScope binds the run to the current authority generation without
// deriving a search query: chase seeds are explicit.
func (s *Store) resolveChaseScope(ctx context.Context, actor, workspaceID string, scope DiscoveryScope) (resolvedChaseScope, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return resolvedChaseScope{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return resolvedChaseScope{}, err
	}
	defer tx.Rollback()
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return resolvedChaseScope{}, err
	}
	resolved := resolvedChaseScope{kind: scope.Kind, id: scope.ID}
	switch scope.Kind {
	case "draft":
		draft, err := readDraft(ctx, tx, scope.ID, 0)
		if err != nil {
			return resolvedChaseScope{}, err
		}
		if draft.State != "draft" {
			return resolvedChaseScope{}, chaseInvalid("scope.id", "this draft is already confirmed; use the review scope")
		}
		resolved.digest = draft.Digest
	case "review":
		protocol, err := readProtocol(ctx, tx, workspaceID, scope.ID)
		if err != nil {
			return resolvedChaseScope{}, err
		}
		resolved.digest = protocol.Fingerprint
	default:
		return resolvedChaseScope{}, chaseInvalid("scope.kind", "use draft or review")
	}
	if err = tx.Commit(); err != nil {
		return resolvedChaseScope{}, err
	}
	return resolved, nil
}

func normalizeChaseSeeds(input []discovery.Identifier) ([]discovery.Identifier, error) {
	seeds := make([]discovery.Identifier, 0, len(input))
	index := map[string]int{}
	for i, seed := range input {
		seed.DOI = discovery.NormalizeDOI(seed.DOI)
		seed.ProviderID = strings.TrimSpace(seed.ProviderID)
		if seed.DOI == "" && seed.ProviderID == "" {
			return nil, chaseInvalid(fmt.Sprintf("seeds[%d]", i), "provide a DOI or provider identifier")
		}
		key := "doi:" + seed.DOI
		if seed.DOI == "" {
			key = "provider:" + seed.ProviderID
		}
		if at, ok := index[key]; ok {
			if seeds[at].ProviderID == "" {
				seeds[at].ProviderID = seed.ProviderID
			}
			continue
		}
		index[key] = len(seeds)
		seeds = append(seeds, seed)
	}
	if len(seeds) == 0 {
		return nil, chaseInvalid("seeds", "provide at least one seed")
	}
	return seeds, nil
}

func normalizeChaseProviders(engine *discovery.Engine, input []string) ([]string, error) {
	if engine == nil || engine.Registry == nil || len(engine.Registry.Keys()) == 0 {
		return nil, chaseInvalid("providers", "no citation providers are configured")
	}
	providers := append([]string(nil), input...)
	if len(providers) == 0 {
		providers = engine.Registry.DefaultKeys()
	}
	if len(providers) == 0 {
		return nil, chaseInvalid("providers", "provide at least one provider")
	}
	if len(providers) > discovery.MaxProviders {
		return nil, chaseInvalid("providers", fmt.Sprintf("use at most %d providers", discovery.MaxProviders))
	}
	seen := map[string]bool{}
	for _, key := range providers {
		if strings.TrimSpace(key) == "" || seen[key] {
			return nil, chaseInvalid("providers", "provider keys must be nonempty and unique")
		}
		seen[key] = true
		if _, ok := engine.Registry.Provider(key); !ok {
			return nil, chaseInvalid("providers", "unknown provider "+key)
		}
	}
	return providers, nil
}

func normalizeChaseDirections(input []string) ([]string, error) {
	directions := append([]string(nil), input...)
	if len(directions) == 0 {
		directions = []string{discovery.DirectionBackward, discovery.DirectionForward}
	}
	seen := map[string]bool{}
	for _, direction := range directions {
		if !discovery.ValidDirection(direction) {
			return nil, chaseInvalid("directions", fmt.Sprintf("%q is not backward or forward", direction))
		}
		if seen[direction] {
			return nil, chaseInvalid("directions", "directions must be unique")
		}
		seen[direction] = true
	}
	return directions, nil
}

func validateChaseWindow(from, to *int) error {
	for _, bound := range []struct {
		name  string
		value *int
	}{{"from_year", from}, {"to_year", to}} {
		if bound.value != nil && (*bound.value < 1800 || *bound.value > 2100) {
			return chaseInvalid(bound.name, "must be between 1800 and 2100")
		}
	}
	if from != nil && to != nil && *from > *to {
		return chaseInvalid("from_year", "must not be after to_year")
	}
	return nil
}

func (o ChaseOptions) citations() citations.Options {
	return citations.Options{
		Seeds: append([]discovery.Identifier(nil), o.Seeds...), Providers: append([]string(nil), o.Providers...),
		Directions: append([]string(nil), o.Directions...), FromYear: o.FromYear, ToYear: o.ToYear,
		PerLegCap: o.PerLegCap, GlobalCap: o.Limit, PageSize: o.PageSize,
	}
}

// chaseDataDigest folds nil and empty collections to the same JSON so a
// round-tripped run hashes identically to the in-memory result.
func chaseDataDigest(legs []citations.LegResult, candidates []citations.Candidate, edges []citations.Edge) string {
	if legs == nil {
		legs = []citations.LegResult{}
	}
	if candidates == nil {
		candidates = []citations.Candidate{}
	}
	if edges == nil {
		edges = []citations.Edge{}
	}
	raw, err := json.Marshal(struct {
		Legs       []citations.LegResult `json:"legs"`
		Candidates []citations.Candidate `json:"candidates"`
		Edges      []citations.Edge      `json:"edges"`
	}{legs, candidates, edges})
	if err != nil {
		return ""
	}
	return digest(raw)
}

// chaseAggregateStatus summarizes legs without the cancellation override, so a
// cancelled run still says how much of the graph was read.
func chaseAggregateStatus(legs []citations.LegResult) string {
	if len(legs) == 0 {
		return citations.StatusFailed
	}
	ran, failed, incomplete, skipped := 0, 0, 0, 0
	for _, leg := range legs {
		if leg.Status == citations.LegSkipped {
			skipped++
			continue
		}
		ran++
		switch leg.Status {
		case citations.LegFailed:
			failed++
		case citations.LegCapped, citations.LegPartial:
			incomplete++
		}
	}
	switch {
	case ran == 0:
		return citations.StatusSkipped
	case failed == ran:
		return citations.StatusFailed
	case failed > 0 || incomplete > 0 || skipped > 0:
		return citations.StatusPartial
	default:
		return citations.StatusSucceeded
	}
}

func chaseLegKey(provider, direction string, seed discovery.Identifier) string {
	return strings.TrimSpace(provider) + "\x1f" + direction + "\x1f" + discovery.NormalizeDOI(seed.DOI) + "\x1f" + strings.TrimSpace(seed.ProviderID)
}

// chaseNormalizeEndpoint mirrors the citations merger's endpoint normalization
// so persisted graph keys and reconstructed endpoints agree.
func chaseNormalizeEndpoint(endpoint discovery.CitationEndpoint) discovery.CitationEndpoint {
	endpoint.Provider = strings.TrimSpace(endpoint.Provider)
	endpoint.ProviderID = strings.TrimSpace(endpoint.ProviderID)
	endpoint.DOI = discovery.NormalizeDOI(endpoint.DOI)
	if endpoint.ProviderID == "" {
		endpoint.ProviderID = endpoint.DOI
	}
	return endpoint
}

func chaseEndpointKey(endpoint discovery.CitationEndpoint) string {
	return endpoint.Provider + "\x1f" + endpoint.ProviderID + "\x1f" + endpoint.DOI
}

func (s *Store) clearChaseCancel(runID string) {
	s.chaseMu.Lock()
	defer s.chaseMu.Unlock()
	delete(s.chaseCancels, runID)
}

func (s *Store) cancelChaseRuns() {
	s.chaseMu.Lock()
	cancels := make([]context.CancelFunc, 0, len(s.chaseCancels))
	for _, cancel := range s.chaseCancels {
		cancels = append(cancels, cancel)
	}
	s.chaseMu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

// replayedChaseRun resolves a competing insert of the same idempotency key.
func (s *Store) replayedChaseRun(ctx context.Context, tx *sql.Tx, actor, key, requestHash string) (ChaseRun, error) {
	var storedHash, storedID string
	if err := tx.QueryRowContext(ctx, `SELECT request_hash,id FROM chase_runs WHERE actor=? AND request_key=?`, actor, key).Scan(&storedHash, &storedID); err != nil {
		return ChaseRun{}, err
	}
	if storedHash != requestHash {
		return ChaseRun{}, ErrConflict
	}
	run, err := s.chaseRunView(ctx, tx, storedID, true)
	if err != nil {
		return ChaseRun{}, err
	}
	if run.Status == discovery.RunRunning {
		return ChaseRun{}, ErrChaseRunActive
	}
	run.Replayed = true
	return run, nil
}

func (s *Store) markChaseRunActive(runID string, active bool) {
	s.chaseMu.Lock()
	defer s.chaseMu.Unlock()
	if s.chaseActive == nil {
		s.chaseActive = map[string]bool{}
	}
	if active {
		s.chaseActive[runID] = true
		return
	}
	delete(s.chaseActive, runID)
}

func (s *Store) chaseRunActive(runID string) bool {
	s.chaseMu.RLock()
	defer s.chaseMu.RUnlock()
	return s.chaseActive[runID]
}
