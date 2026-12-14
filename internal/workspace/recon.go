package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"app/internal/discovery"
	"app/internal/recon"
)

var (
	ErrReconSessionActive = errors.New("a current recon session already exists for this draft revision")
	ErrReconPoolStale     = errors.New("recon pool no longer matches its stored fingerprint")
)

const (
	reconSessionCurrent    = "current"
	reconSessionSuperseded = "superseded"
)

type ReconInvalid struct{ Field, Message string }

func (e *ReconInvalid) Error() string { return e.Field + ": " + e.Message }

func reconInvalid(field, message string) error {
	return &ReconInvalid{Field: field, Message: message}
}

// ReconScopeView is the search metadata a pool was frozen from, with the JSON
// shape used on the wire. The domain keeps recon.Scope unexported in its pool.
type ReconScopeView struct {
	Topic     string   `json:"topic"`
	YearMin   *int     `json:"year_min,omitempty"`
	YearMax   *int     `json:"year_max,omitempty"`
	Languages []string `json:"languages"`
	LineageID string   `json:"lineage_id"`
}

type ReconPoolSummary struct {
	ID                   string         `json:"id"`
	Fingerprint          string         `json:"fingerprint"`
	RecordCount          int            `json:"record_count"`
	SourceDiscoveryRunID string         `json:"source_discovery_run_id"`
	SourceDataDigest     string         `json:"source_data_digest"`
	Scope                ReconScopeView `json:"scope"`
	Gate                 recon.PoolGate `json:"gate"`
}

// ReconSession is one frozen recon origin. Payload is present only after the
// session has been distilled; its digest binds the stored payload bytes.
type ReconSession struct {
	ID               string           `json:"id"`
	DraftID          string           `json:"draft_id"`
	DraftRevision    int              `json:"draft_revision"`
	Status           string           `json:"status"`
	Pool             ReconPoolSummary `json:"pool"`
	Payload          *recon.Payload   `json:"payload,omitempty"`
	PayloadDigest    string           `json:"payload_digest,omitempty"`
	DistillerVersion string           `json:"distiller_version,omitempty"`
	DistilledAt      string           `json:"distilled_at,omitempty"`
	// Directions is what bind would accept for this session's payload, in
	// bind's order. It is always present and stays empty until distillation.
	Directions   []ReconBindingDirection `json:"directions"`
	CreatedBy    string                  `json:"created_by"`
	CreatedAt    string                  `json:"created_at"`
	SupersededAt string                  `json:"superseded_at,omitempty"`
	Replayed     bool                    `json:"replayed,omitempty"`
}

// FreezeReconSession copies one completed discovery run into a frozen pool and
// makes it the current recon origin for the named draft revision.
//
// The spec allows one current accepted origin per draft revision. Bindings do
// not exist yet, so this slice enforces the rule at the session: a second
// freeze for the same revision is refused rather than silently superseding the
// first, and only an exact replay of the same run returns the existing session.
// Empty and incomplete runs never become current.
func (s *Store) FreezeReconSession(ctx context.Context, actor, workspaceID, draftID string, draftRevision int, discoveryRunID string) (ReconSession, error) {
	draftID = strings.TrimSpace(draftID)
	discoveryRunID = strings.TrimSpace(discoveryRunID)
	if draftID == "" || draftRevision < 1 || discoveryRunID == "" {
		return ReconSession{}, reconInvalid("draft_revision", "provide a draft, its revision and a completed discovery run")
	}
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return ReconSession{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ReconSession{}, err
	}
	defer tx.Rollback()
	// Acquiring the write lock before the checks serializes competing freezes.
	if _, err = tx.ExecContext(ctx, `UPDATE drafts SET state=state WHERE 0`); err != nil {
		return ReconSession{}, err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return ReconSession{}, err
	}
	current, err := readDraft(ctx, tx, draftID, 0)
	if err != nil {
		return ReconSession{}, err
	}
	if current.Revision != draftRevision {
		return ReconSession{}, &StaleDraftError{CurrentRevision: current.Revision}
	}
	revision, err := readDraft(ctx, tx, draftID, draftRevision)
	if err != nil {
		return ReconSession{}, err
	}
	// The discovery read path verifies the stored plan digest and, for a
	// terminal untruncated run, the record/leg data digest.
	run, err := readDiscoveryRun(ctx, tx, discoveryRunID, true)
	if err != nil {
		return ReconSession{}, err
	}
	if run.Scope.Kind != "draft" || run.Scope.ID != draftID || run.ScopeDigest != revision.Digest {
		return ReconSession{}, reconInvalid("discovery_run_id", "the discovery run was not planned against this draft revision")
	}
	if run.Status != discovery.RunSucceeded {
		return ReconSession{}, reconInvalid("discovery_run_id", "freeze a completed discovery run, not one that is "+run.Status)
	}
	if run.RecordsTruncated {
		return ReconSession{}, reconInvalid("discovery_run_id", "the run has more records than can be frozen and verified")
	}
	if len(run.Records) == 0 {
		return ReconSession{}, reconInvalid("discovery_run_id", "an empty run cannot become the current recon origin")
	}
	var existingID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM recon_sessions WHERE draft_id=? AND draft_revision=? AND status=?`, draftID, draftRevision, reconSessionCurrent).Scan(&existingID)
	if err == nil {
		existing, _, readErr := readReconSession(ctx, tx, existingID)
		if readErr != nil {
			return ReconSession{}, readErr
		}
		if existing.Pool.SourceDiscoveryRunID != discoveryRunID {
			return ReconSession{}, ErrReconSessionActive
		}
		existing.Replayed = true
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return ReconSession{}, err
	}
	var runDataDigest string
	if err = tx.QueryRowContext(ctx, `SELECT data_digest FROM discovery_runs WHERE id=?`, discoveryRunID).Scan(&runDataDigest); err != nil {
		return ReconSession{}, err
	}
	scope := recon.Scope{
		Topic:     run.Plan.QueryText,
		YearMin:   run.Plan.Query.FromYear,
		YearMax:   run.Plan.Query.ToYear,
		Languages: append([]string(nil), run.Plan.Query.Languages...),
		LineageID: reconLineageID(draftID, draftRevision),
	}
	pool := recon.NewPool(scope, run.Records)
	fingerprint, err := pool.Fingerprint()
	if err != nil {
		return ReconSession{}, err
	}
	poolJSON, err := pool.CanonicalJSON()
	if err != nil {
		return ReconSession{}, err
	}
	languages := []byte("[]")
	if len(scope.Languages) > 0 {
		if languages, err = json.Marshal(scope.Languages); err != nil {
			return ReconSession{}, err
		}
	}
	poolID, err := newID("RCP-")
	if err != nil {
		return ReconSession{}, err
	}
	sessionID, err := newID("RCS-")
	if err != nil {
		return ReconSession{}, err
	}
	createdAt := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err = tx.ExecContext(ctx, `INSERT INTO recon_pools(id,discovery_run_id,discovery_data_digest,pool,pool_fingerprint,topic,year_min,year_max,languages,lineage_id,record_count,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		poolID, discoveryRunID, runDataDigest, poolJSON, fingerprint, scope.Topic, nullInt(scope.YearMin), nullInt(scope.YearMax), languages, scope.LineageID, pool.Len(), createdAt); err != nil {
		return ReconSession{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO recon_sessions(id,draft_id,draft_revision,pool_id,pool_fingerprint,status,created_by,created_at) VALUES(?,?,?,?,?,?,?,?)`,
		sessionID, draftID, draftRevision, poolID, fingerprint, reconSessionCurrent, actor, createdAt); err != nil {
		return ReconSession{}, err
	}
	if err = appendWorkspaceAudit(ctx, tx, workspaceID, actor, "recon_session", sessionID, "recon_session", map[string]any{
		"draft_id": draftID, "draft_revision": draftRevision, "draft_digest": revision.Digest,
		"discovery_run_id": discoveryRunID, "discovery_data_digest": runDataDigest,
		"pool_id": poolID, "pool_fingerprint": fingerprint, "record_count": pool.Len(),
		"topic": scope.Topic, "year_min": scope.YearMin, "year_max": scope.YearMax, "languages": scope.Languages,
		"status": reconSessionCurrent,
	}); err != nil {
		return ReconSession{}, err
	}
	if err = tx.Commit(); err != nil {
		return ReconSession{}, err
	}
	return ReconSession{
		ID: sessionID, DraftID: draftID, DraftRevision: draftRevision, Status: reconSessionCurrent,
		Pool:       reconPoolSummary(poolID, fingerprint, discoveryRunID, runDataDigest, pool),
		Directions: reconSessionDirections(nil),
		CreatedBy:  actor, CreatedAt: createdAt,
	}, nil
}

// GetReconSession reads one session, verifying the frozen pool against its
// fingerprint and the stored payload against its digest.
func (s *Store) GetReconSession(ctx context.Context, actor, workspaceID, sessionID string) (ReconSession, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return ReconSession{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ReconSession{}, err
	}
	defer tx.Rollback()
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return ReconSession{}, err
	}
	session, _, err := readReconSession(ctx, tx, sessionID)
	if err != nil {
		return ReconSession{}, err
	}
	if err = tx.Commit(); err != nil {
		return ReconSession{}, err
	}
	return session, nil
}

// DistillReconSession computes the default-lexicon payload for a frozen pool
// and persists it with its digest. The pool is re-verified first: a session
// whose stored pool no longer matches its fingerprint is refused, never
// re-distilled over. An existing payload is returned unchanged.
func (s *Store) DistillReconSession(ctx context.Context, actor, workspaceID, sessionID string) (ReconSession, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return ReconSession{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ReconSession{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE drafts SET state=state WHERE 0`); err != nil {
		return ReconSession{}, err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return ReconSession{}, err
	}
	session, pool, err := readReconSession(ctx, tx, sessionID)
	if err != nil {
		return ReconSession{}, err
	}
	if session.Payload != nil {
		return session, nil
	}
	payload, err := recon.Distill(pool, recon.DistillOptions{})
	if err != nil {
		return ReconSession{}, err
	}
	payloadJSON, err := payload.CanonicalJSON()
	if err != nil {
		return ReconSession{}, err
	}
	payloadDigest, err := payload.Digest()
	if err != nil {
		return ReconSession{}, err
	}
	distilledAt := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := tx.ExecContext(ctx, `UPDATE recon_pools SET payload=?,payload_digest=?,distiller_version=?,distilled_at=? WHERE id=? AND payload IS NULL`,
		payloadJSON, payloadDigest, payload.Version, distilledAt, session.Pool.ID)
	if err != nil {
		return ReconSession{}, err
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ReconSession{}, ErrConflict
	}
	if err = appendWorkspaceAudit(ctx, tx, workspaceID, actor, "recon_session", sessionID, "recon_distillation", map[string]any{
		"pool_fingerprint": session.Pool.Fingerprint, "payload_digest": payloadDigest,
		"distiller_version": payload.Version, "lexicon_version": payload.LexiconVersion, "record_count": session.Pool.RecordCount,
	}); err != nil {
		return ReconSession{}, err
	}
	if err = tx.Commit(); err != nil {
		return ReconSession{}, err
	}
	session.Payload = &payload
	session.PayloadDigest = payloadDigest
	session.DistillerVersion = payload.Version
	session.DistilledAt = distilledAt
	session.Directions = reconSessionDirections(session.Payload)
	return session, nil
}

func reconLineageID(draftID string, revision int) string {
	return fmt.Sprintf("%s@r%d", draftID, revision)
}

func reconPoolSummary(id, fingerprint, runID, runDataDigest string, pool recon.Pool) ReconPoolSummary {
	scope := pool.Scope()
	languages := scope.Languages
	if languages == nil {
		languages = []string{}
	}
	return ReconPoolSummary{
		ID: id, Fingerprint: fingerprint, RecordCount: pool.Len(),
		SourceDiscoveryRunID: runID, SourceDataDigest: runDataDigest,
		Scope: ReconScopeView{
			Topic: scope.Topic, YearMin: scope.YearMin, YearMax: scope.YearMax,
			Languages: languages, LineageID: scope.LineageID,
		},
		Gate: recon.ComputePoolSufficiency(pool.Len()),
	}
}

// reconPoolDocument mirrors the pool's canonical JSON so a stored pool can be
// rebuilt through recon.NewPool instead of trusted as raw rows.
type reconPoolDocument struct {
	Topic     string             `json:"topic"`
	YearMin   *int               `json:"year_min"`
	YearMax   *int               `json:"year_max"`
	Languages []string           `json:"languages"`
	LineageID string             `json:"lineage_id"`
	Records   []discovery.Record `json:"records"`
}

func decodeReconPool(raw []byte) (recon.Pool, recon.Scope, error) {
	var document reconPoolDocument
	if json.Unmarshal(raw, &document) != nil {
		return recon.Pool{}, recon.Scope{}, ErrUnavailable
	}
	scope := recon.Scope{
		Topic: document.Topic, YearMin: document.YearMin, YearMax: document.YearMax,
		Languages: document.Languages, LineageID: document.LineageID,
	}
	return recon.NewPool(scope, document.Records), scope, nil
}

func readReconSession(ctx context.Context, tx *sql.Tx, sessionID string) (ReconSession, recon.Pool, error) {
	var session ReconSession
	var poolJSON, languagesRaw, payloadJSON []byte
	var yearMin, yearMax sql.NullInt64
	var poolID, runID, runDataDigest, storedFingerprint, sessionFingerprint string
	var topic, lineageID, payloadDigest, distillerVersion, distilledAt string
	var recordCount int
	err := tx.QueryRowContext(ctx, `SELECT s.id,s.draft_id,s.draft_revision,s.status,s.pool_fingerprint,s.created_by,s.created_at,s.superseded_at,
		p.id,p.discovery_run_id,p.discovery_data_digest,p.pool,p.pool_fingerprint,p.topic,p.year_min,p.year_max,p.languages,p.lineage_id,p.record_count,p.payload,p.payload_digest,p.distiller_version,p.distilled_at
		FROM recon_sessions s JOIN recon_pools p ON p.id=s.pool_id WHERE s.id=?`, sessionID).Scan(
		&session.ID, &session.DraftID, &session.DraftRevision, &session.Status, &sessionFingerprint, &session.CreatedBy, &session.CreatedAt, &session.SupersededAt,
		&poolID, &runID, &runDataDigest, &poolJSON, &storedFingerprint, &topic, &yearMin, &yearMax, &languagesRaw, &lineageID, &recordCount, &payloadJSON, &payloadDigest, &distillerVersion, &distilledAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ReconSession{}, recon.Pool{}, ErrNotFound
	}
	if err != nil {
		return ReconSession{}, recon.Pool{}, err
	}
	pool, scope, err := decodeReconPool(poolJSON)
	if err != nil {
		return ReconSession{}, recon.Pool{}, err
	}
	fingerprint, err := pool.Fingerprint()
	if err != nil || fingerprint != storedFingerprint || fingerprint != sessionFingerprint {
		return ReconSession{}, recon.Pool{}, ErrReconPoolStale
	}
	var languages []string
	if json.Unmarshal(languagesRaw, &languages) != nil || !slices.Equal(languages, scope.Languages) ||
		scope.Topic != topic || scope.LineageID != lineageID ||
		!sameOptionalInt(scope.YearMin, intFromNull(yearMin)) || !sameOptionalInt(scope.YearMax, intFromNull(yearMax)) ||
		pool.Len() != recordCount {
		return ReconSession{}, recon.Pool{}, ErrUnavailable
	}
	session.Pool = reconPoolSummary(poolID, fingerprint, runID, runDataDigest, pool)
	session.PayloadDigest = payloadDigest
	session.DistillerVersion = distillerVersion
	session.DistilledAt = distilledAt
	if len(payloadJSON) > 0 {
		var payload recon.Payload
		if json.Unmarshal(payloadJSON, &payload) != nil {
			return ReconSession{}, recon.Pool{}, ErrUnavailable
		}
		digest, err := payload.Digest()
		if err != nil || digest != payloadDigest {
			return ReconSession{}, recon.Pool{}, ErrUnavailable
		}
		session.Payload = &payload
	} else if payloadDigest != "" || distillerVersion != "" || distilledAt != "" {
		return ReconSession{}, recon.Pool{}, ErrUnavailable
	}
	session.Directions = reconSessionDirections(session.Payload)
	return session, pool, nil
}

// reconSessionDirections exposes the directions bind would accept for the
// session's distilled payload, in the same order and shape a binding records
// them. It is empty until the session is distilled.
func reconSessionDirections(payload *recon.Payload) []ReconBindingDirection {
	if payload == nil {
		return []ReconBindingDirection{}
	}
	derived := reconPoolDirections(*payload)
	directions := make([]ReconBindingDirection, 0, len(derived))
	for _, direction := range derived {
		directions = append(directions, reconDirectionView(direction))
	}
	return directions
}

func sameOptionalInt(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
