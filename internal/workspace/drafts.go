package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"app/internal/inception"
)

var ErrStaleDraft = errors.New("stale draft revision")

const (
	workspaceSchemaV1         = 1
	workspaceSchemaDrafts     = 2
	workspaceSchemaProtocols  = 3
	workspaceSchemaAssistance = 4
	workspaceSchemaCorpus     = 5
	workspaceSchemaScreening  = 6
	workspaceSchemaDiscovery  = 7
	workspaceSchemaHandoff    = 8
	workspaceSchemaRecon      = 9
	workspaceSchemaBindings   = 10
	workspaceSchemaChases     = 11
)

type StaleDraftError struct {
	CurrentRevision int
}

func (e *StaleDraftError) Error() string { return ErrStaleDraft.Error() }
func (e *StaleDraftError) Unwrap() error { return ErrStaleDraft }

type Draft struct {
	ID              string          `json:"id"`
	Revision        int             `json:"revision"`
	TemplateID      string          `json:"template_id"`
	TemplateVersion string          `json:"template_version"`
	Snapshot        json.RawMessage `json:"snapshot"`
	Digest          string          `json:"digest"`
	State           string          `json:"state"`
}

type DraftView struct {
	Draft
	ReviewID string `json:"review_id,omitempty"`
}

// draftDB always resolves authorization through the catalog before opening workspace storage.
func (s *Store) draftDB(ctx context.Context, actor, workspaceID string) (*sql.DB, error) {
	if _, err := s.Get(ctx, actor, workspaceID); err != nil {
		if errors.Is(err, ErrUnavailable) {
			_, verifyErr := s.VerifyAudit(ctx, actor, workspaceID)
			var integrity *AuditIntegrityError
			if errors.As(verifyErr, &integrity) {
				return nil, integrity
			}
		}
		return nil, err
	}
	dir, err := s.directory(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	db, err := openDB(filepath.Join(dir, "workspace.sqlite"), true)
	if err != nil {
		return nil, err
	}
	return db, nil
}

func migrateDrafts(ctx context.Context, db *sql.DB) error {
	var version int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version == workspaceSchemaChases {
		return nil
	}
	if version != workspaceSchemaV1 && version != workspaceSchemaDrafts && version != workspaceSchemaProtocols && version != workspaceSchemaAssistance && version != workspaceSchemaCorpus && version != workspaceSchemaScreening && version != workspaceSchemaDiscovery && version != workspaceSchemaHandoff && version != workspaceSchemaRecon && version != workspaceSchemaBindings && version != workspaceSchemaChases {
		return ErrUnavailable
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE workspace_metadata SET name=name WHERE 0`); err != nil {
		return err
	}
	if err = tx.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version == workspaceSchemaChases {
		return nil
	}
	if version == workspaceSchemaV1 {
		_, err = tx.ExecContext(ctx, `
CREATE TABLE drafts(id TEXT PRIMARY KEY, current_revision INTEGER NOT NULL, state TEXT NOT NULL CHECK(state IN ('draft','confirmed')));
CREATE TABLE draft_revisions(draft_id TEXT NOT NULL REFERENCES drafts(id), revision INTEGER NOT NULL, template_id TEXT NOT NULL, template_version TEXT NOT NULL, snapshot BLOB NOT NULL, digest TEXT NOT NULL, PRIMARY KEY(draft_id,revision));
CREATE TABLE draft_requests(actor TEXT NOT NULL, operation TEXT NOT NULL, request_key TEXT NOT NULL, request_hash TEXT NOT NULL, draft_id TEXT NOT NULL, revision INTEGER NOT NULL, response BLOB NOT NULL, PRIMARY KEY(actor,operation,request_key), FOREIGN KEY(draft_id,revision) REFERENCES draft_revisions(draft_id,revision));
PRAGMA user_version=2;`)
		if err != nil {
			return err
		}
		version = workspaceSchemaDrafts
	} else if version != workspaceSchemaDrafts && version != workspaceSchemaProtocols && version != workspaceSchemaAssistance && version != workspaceSchemaCorpus && version != workspaceSchemaScreening && version != workspaceSchemaDiscovery && version != workspaceSchemaHandoff && version != workspaceSchemaRecon && version != workspaceSchemaBindings && version != workspaceSchemaChases {
		return ErrUnavailable
	}
	if version == workspaceSchemaDrafts {
		_, err = tx.ExecContext(ctx, `
CREATE TABLE previews(id TEXT PRIMARY KEY, actor TEXT NOT NULL, draft_id TEXT NOT NULL, revision INTEGER NOT NULL, draft_digest TEXT NOT NULL, template_id TEXT NOT NULL, template_version TEXT NOT NULL, compiler_version TEXT NOT NULL, expires_at TEXT NOT NULL, data BLOB NOT NULL, data_digest TEXT NOT NULL, FOREIGN KEY(draft_id,revision) REFERENCES draft_revisions(draft_id,revision));
CREATE TABLE reviews(id TEXT PRIMARY KEY, draft_id TEXT NOT NULL UNIQUE REFERENCES drafts(id));
CREATE TABLE protocol_versions(review_id TEXT NOT NULL REFERENCES reviews(id), version INTEGER NOT NULL, preview_id TEXT NOT NULL UNIQUE REFERENCES previews(id), fingerprint TEXT NOT NULL, protocol BLOB NOT NULL, event_id TEXT NOT NULL UNIQUE REFERENCES audit_events(event_id), receipt BLOB NOT NULL, PRIMARY KEY(review_id,version));
CREATE TABLE confirmation_requests(actor TEXT NOT NULL, request_key TEXT NOT NULL, request_hash TEXT NOT NULL, review_id TEXT NOT NULL REFERENCES reviews(id), response BLOB NOT NULL, PRIMARY KEY(actor,request_key));
PRAGMA user_version=3;`)
		if err != nil {
			return err
		}
		version = workspaceSchemaProtocols
	}
	if version == workspaceSchemaProtocols {
		_, err = tx.ExecContext(ctx, `
CREATE TABLE assistance_runs(id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, draft_id TEXT NOT NULL REFERENCES drafts(id), base_revision INTEGER NOT NULL, status TEXT NOT NULL CHECK(status IN ('queued','running','succeeded','failed','cancelled','superseded')), provider TEXT NOT NULL, model TEXT NOT NULL, prompt_version TEXT NOT NULL, actor TEXT NOT NULL, request BLOB NOT NULL, assessed BLOB, failure TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, updated_at TEXT NOT NULL, finished_at TEXT NOT NULL DEFAULT '');
CREATE INDEX assistance_runs_draft_status ON assistance_runs(draft_id,status,created_at);
CREATE TABLE assistance_proposals(id TEXT PRIMARY KEY, run_id TEXT NOT NULL REFERENCES assistance_runs(id), provider_id TEXT NOT NULL, operation TEXT NOT NULL, target BLOB NOT NULL, value BLOB NOT NULL, rationale TEXT NOT NULL, material INTEGER NOT NULL, status TEXT NOT NULL);
CREATE INDEX assistance_proposals_run ON assistance_proposals(run_id);
CREATE TABLE assistance_decisions(id TEXT PRIMARY KEY, proposal_id TEXT NOT NULL UNIQUE REFERENCES assistance_proposals(id), run_id TEXT NOT NULL REFERENCES assistance_runs(id), draft_id TEXT NOT NULL REFERENCES drafts(id), actor TEXT NOT NULL, action TEXT NOT NULL, edited_value BLOB, base_revision INTEGER NOT NULL, applied_revision INTEGER, provider TEXT NOT NULL, model TEXT NOT NULL, prompt_version TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE INDEX assistance_decisions_run ON assistance_decisions(run_id);
CREATE TABLE assistance_requests(actor TEXT NOT NULL, operation TEXT NOT NULL, request_key TEXT NOT NULL, request_hash TEXT NOT NULL, run_id TEXT NOT NULL, draft_id TEXT NOT NULL, response BLOB NOT NULL, PRIMARY KEY(actor,operation,request_key), FOREIGN KEY(run_id) REFERENCES assistance_runs(id));
PRAGMA user_version=4;`)
		if err != nil {
			return err
		}
		version = workspaceSchemaAssistance
	}
	if version == workspaceSchemaAssistance {
		_, err = tx.ExecContext(ctx, `
CREATE TABLE corpus_sources(id TEXT PRIMARY KEY, review_id TEXT NOT NULL REFERENCES reviews(id), label TEXT NOT NULL, format TEXT NOT NULL CHECK(format IN ('ris','nbib')), file_name TEXT NOT NULL, original_bytes BLOB NOT NULL, sha256 TEXT NOT NULL, byte_size INTEGER NOT NULL, staging_seq INTEGER NOT NULL, created_by TEXT NOT NULL, created_at TEXT NOT NULL, UNIQUE(review_id,staging_seq));
CREATE INDEX corpus_sources_review ON corpus_sources(review_id,staging_seq);
CREATE TABLE corpus_records(id TEXT PRIMARY KEY, source_id TEXT NOT NULL REFERENCES corpus_sources(id), position INTEGER NOT NULL, title TEXT, authors TEXT NOT NULL DEFAULT '[]', first_author_surname TEXT, year INTEGER, doi_original TEXT, doi_normalized TEXT, pubmed_id TEXT, abstract TEXT, UNIQUE(source_id,position));
CREATE TABLE corpus_diagnostics(source_id TEXT NOT NULL REFERENCES corpus_sources(id), line INTEGER NOT NULL, code TEXT NOT NULL, message TEXT NOT NULL);
CREATE INDEX corpus_diagnostics_source ON corpus_diagnostics(source_id,line);
CREATE TABLE corpus_snapshots(id TEXT PRIMARY KEY, review_id TEXT NOT NULL UNIQUE REFERENCES reviews(id), protocol_fingerprint TEXT NOT NULL, protocol_version INTEGER NOT NULL, dedup_algorithm_version TEXT NOT NULL, record_count INTEGER NOT NULL, study_count INTEGER NOT NULL, fingerprint TEXT NOT NULL, created_by TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE corpus_studies(id TEXT PRIMARY KEY, snapshot_id TEXT NOT NULL REFERENCES corpus_snapshots(id), representative_record_id TEXT NOT NULL REFERENCES corpus_records(id), display_abstract TEXT);
CREATE INDEX corpus_studies_snapshot ON corpus_studies(snapshot_id);
CREATE TABLE corpus_study_records(snapshot_id TEXT NOT NULL REFERENCES corpus_snapshots(id), study_id TEXT NOT NULL REFERENCES corpus_studies(id), record_id TEXT NOT NULL REFERENCES corpus_records(id), rule TEXT NOT NULL, PRIMARY KEY(study_id,record_id));
CREATE INDEX corpus_study_records_snapshot ON corpus_study_records(snapshot_id,study_id);
CREATE TABLE corpus_requests(actor TEXT NOT NULL, operation TEXT NOT NULL, request_key TEXT NOT NULL, request_hash TEXT NOT NULL, snapshot_id TEXT REFERENCES corpus_snapshots(id), response BLOB NOT NULL, PRIMARY KEY(actor,operation,request_key));
PRAGMA user_version=5;`)
		if err != nil {
			return err
		}
		version = workspaceSchemaCorpus
	}
	if version == workspaceSchemaCorpus {
		_, err = tx.ExecContext(ctx, `
CREATE TABLE screening_batches(id TEXT PRIMARY KEY, snapshot_id TEXT NOT NULL UNIQUE REFERENCES corpus_snapshots(id), review_id TEXT NOT NULL REFERENCES reviews(id), protocol_fingerprint TEXT NOT NULL, snapshot_fingerprint TEXT NOT NULL, batch_sha256 TEXT NOT NULL, created_by TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE INDEX screening_batches_review ON screening_batches(review_id);
CREATE TABLE screening_events(id TEXT PRIMARY KEY, batch_id TEXT NOT NULL REFERENCES screening_batches(id), study_id TEXT NOT NULL REFERENCES corpus_studies(id), seat TEXT NOT NULL, actor TEXT NOT NULL, kind TEXT NOT NULL CHECK(kind IN ('vote','adjudication')), outcome TEXT NOT NULL CHECK(outcome IN ('INCLUDE','MAYBE','EXCLUDE')), reason_code TEXT, note TEXT, supersedes_id TEXT REFERENCES screening_events(id), parent_ids TEXT, decided_at TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE INDEX screening_events_batch_study ON screening_events(batch_id,study_id,seat);
CREATE TABLE screening_requests(actor TEXT NOT NULL, operation TEXT NOT NULL, request_key TEXT NOT NULL, request_hash TEXT NOT NULL, event_id TEXT, response BLOB NOT NULL, PRIMARY KEY(actor,operation,request_key));
CREATE TABLE screening_collections(id TEXT PRIMARY KEY, batch_id TEXT NOT NULL UNIQUE REFERENCES screening_batches(id), response BLOB NOT NULL, data_digest TEXT NOT NULL, created_by TEXT NOT NULL, created_at TEXT NOT NULL);
PRAGMA user_version=6;`)
		if err != nil {
			return err
		}
		version = workspaceSchemaScreening
	}
	if version == workspaceSchemaScreening {
		_, err = tx.ExecContext(ctx, `
CREATE TABLE discovery_runs(id TEXT PRIMARY KEY, actor TEXT NOT NULL, request_key TEXT NOT NULL, request_hash TEXT NOT NULL, purpose TEXT NOT NULL CHECK(purpose IN ('harvest','exploratory','recall')), scope_kind TEXT NOT NULL CHECK(scope_kind IN ('draft','review')), scope_id TEXT NOT NULL, scope_digest TEXT NOT NULL, plan BLOB NOT NULL, plan_digest TEXT NOT NULL, data_digest TEXT NOT NULL DEFAULT '', status TEXT NOT NULL, record_count INTEGER NOT NULL DEFAULT 0, duplicate_count INTEGER NOT NULL DEFAULT 0, error TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, finished_at TEXT NOT NULL DEFAULT '', UNIQUE(actor,request_key));
CREATE INDEX discovery_runs_scope ON discovery_runs(scope_kind,scope_id,created_at);
CREATE TABLE discovery_legs(run_id TEXT NOT NULL REFERENCES discovery_runs(id), ordinal INTEGER NOT NULL, provider TEXT NOT NULL, status TEXT NOT NULL, cap INTEGER NOT NULL, cap_source TEXT NOT NULL, page_size INTEGER NOT NULL, fetched INTEGER NOT NULL DEFAULT 0, reported_total INTEGER, translated BLOB NOT NULL, notes BLOB NOT NULL, error BLOB, started_at TEXT NOT NULL DEFAULT '', finished_at TEXT NOT NULL DEFAULT '', PRIMARY KEY(run_id,ordinal));
CREATE TABLE discovery_records(id TEXT PRIMARY KEY, run_id TEXT NOT NULL REFERENCES discovery_runs(id), ordinal INTEGER NOT NULL, provider TEXT NOT NULL, provider_id TEXT NOT NULL, doi_normalized TEXT NOT NULL DEFAULT '', title_key TEXT NOT NULL DEFAULT '', year INTEGER, record BLOB NOT NULL, duplicate_of TEXT NOT NULL DEFAULT '', UNIQUE(run_id,ordinal), UNIQUE(run_id,provider,provider_id));
CREATE INDEX discovery_records_run ON discovery_records(run_id,ordinal);
PRAGMA user_version=7;`)
		if err != nil {
			return err
		}
		version = workspaceSchemaDiscovery
	}
	if version == workspaceSchemaDiscovery {
		_, err = tx.ExecContext(ctx, `
ALTER TABLE corpus_sources ADD COLUMN discovery_run_id TEXT NOT NULL DEFAULT '';
PRAGMA user_version=8;`)
		if err != nil {
			return err
		}
		version = workspaceSchemaHandoff
	}
	// v9 stores frozen reconnaissance origins. Only the session and its pool are
	// created here: probes, terms, anchors and bindings belong to later slices
	// and must not be guessed ahead of their design.
	if version == workspaceSchemaHandoff {
		_, err = tx.ExecContext(ctx, `
CREATE TABLE recon_pools(id TEXT PRIMARY KEY, discovery_run_id TEXT NOT NULL REFERENCES discovery_runs(id), discovery_data_digest TEXT NOT NULL, pool BLOB NOT NULL, pool_fingerprint TEXT NOT NULL, topic TEXT NOT NULL, year_min INTEGER, year_max INTEGER, languages TEXT NOT NULL DEFAULT '[]', lineage_id TEXT NOT NULL, record_count INTEGER NOT NULL, payload BLOB, payload_digest TEXT NOT NULL DEFAULT '', distiller_version TEXT NOT NULL DEFAULT '', distilled_at TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL);
CREATE INDEX recon_pools_run ON recon_pools(discovery_run_id);
CREATE TABLE recon_sessions(id TEXT PRIMARY KEY, draft_id TEXT NOT NULL, draft_revision INTEGER NOT NULL, pool_id TEXT NOT NULL UNIQUE REFERENCES recon_pools(id), pool_fingerprint TEXT NOT NULL, status TEXT NOT NULL CHECK(status IN ('current','superseded')), created_by TEXT NOT NULL, created_at TEXT NOT NULL, superseded_at TEXT NOT NULL DEFAULT '', FOREIGN KEY(draft_id,draft_revision) REFERENCES draft_revisions(draft_id,revision));
CREATE INDEX recon_sessions_draft ON recon_sessions(draft_id,draft_revision,created_at);
CREATE UNIQUE INDEX recon_sessions_current_origin ON recon_sessions(draft_id,draft_revision) WHERE status='current';
PRAGMA user_version=9;`)
		if err != nil {
			return err
		}
		version = workspaceSchemaRecon
	}
	// v10 stores explicit direction bindings beside a draft revision. A binding
	// names the exact frozen pool and distiller payload it was shaped on and
	// records the anchors, evidence and draft scope the server re-derived, so a
	// later preview can recheck it instead of trusting client evidence.
	if version == workspaceSchemaRecon {
		_, err = tx.ExecContext(ctx, `
CREATE TABLE recon_bindings(id TEXT PRIMARY KEY, draft_id TEXT NOT NULL, draft_revision INTEGER NOT NULL, session_id TEXT NOT NULL REFERENCES recon_sessions(id), pool_id TEXT NOT NULL REFERENCES recon_pools(id), pool_fingerprint TEXT NOT NULL, payload_digest TEXT NOT NULL DEFAULT '', choice TEXT NOT NULL CHECK(choice IN ('pool','researcher','none')), direction TEXT NOT NULL DEFAULT '{}', accept_thin_pool INTEGER NOT NULL DEFAULT 0, anchors TEXT NOT NULL DEFAULT '[]', anchored_terms TEXT NOT NULL DEFAULT '{}', term_evidence TEXT NOT NULL DEFAULT '{}', scope TEXT NOT NULL, base_updated_at TEXT NOT NULL DEFAULT '', status TEXT NOT NULL CHECK(status IN ('current','superseded')), created_by TEXT NOT NULL, created_at TEXT NOT NULL, superseded_at TEXT NOT NULL DEFAULT '', FOREIGN KEY(draft_id,draft_revision) REFERENCES draft_revisions(draft_id,revision));
CREATE INDEX recon_bindings_draft ON recon_bindings(draft_id,draft_revision,created_at);
CREATE UNIQUE INDEX recon_bindings_current ON recon_bindings(draft_id,draft_revision) WHERE status='current';
PRAGMA user_version=10;`)
		if err != nil {
			return err
		}
		version = workspaceSchemaBindings
	}
	// v11 stores durable citation chase runs, every leg receipt including
	// skipped and failed legs, the merged staged graph and its provenance.
	if version == workspaceSchemaBindings {
		_, err = tx.ExecContext(ctx, `
CREATE TABLE chase_runs(id TEXT PRIMARY KEY, actor TEXT NOT NULL, request_key TEXT NOT NULL, request_hash TEXT NOT NULL, purpose TEXT NOT NULL, lineage TEXT NOT NULL, scope_kind TEXT NOT NULL CHECK(scope_kind IN ('draft','review')), scope_id TEXT NOT NULL, scope_digest TEXT NOT NULL, options BLOB NOT NULL, options_digest TEXT NOT NULL, status TEXT NOT NULL, aggregate_status TEXT NOT NULL DEFAULT '', data_digest TEXT NOT NULL DEFAULT '', leg_count INTEGER NOT NULL DEFAULT 0, candidate_count INTEGER NOT NULL DEFAULT 0, edge_count INTEGER NOT NULL DEFAULT 0, excluded_count INTEGER NOT NULL DEFAULT 0, warnings BLOB NOT NULL DEFAULT '[]', error TEXT NOT NULL DEFAULT '', cancelled_at TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, finished_at TEXT NOT NULL DEFAULT '', UNIQUE(actor,request_key));
CREATE INDEX chase_runs_scope ON chase_runs(scope_kind,scope_id,created_at);
CREATE TABLE chase_legs(run_id TEXT NOT NULL REFERENCES chase_runs(id), ordinal INTEGER NOT NULL, provider TEXT NOT NULL, direction TEXT NOT NULL, seed BLOB NOT NULL, from_year INTEGER, to_year INTEGER, status TEXT NOT NULL, skip_reason TEXT NOT NULL DEFAULT '', failure_reason TEXT NOT NULL DEFAULT '', error BLOB, cap INTEGER NOT NULL DEFAULT 0, cap_source TEXT NOT NULL DEFAULT '', fetched INTEGER NOT NULL DEFAULT 0, reported_total INTEGER, bounded INTEGER NOT NULL DEFAULT 0, capped INTEGER NOT NULL DEFAULT 0, warnings BLOB NOT NULL DEFAULT '[]', PRIMARY KEY(run_id,ordinal));
CREATE TABLE citation_edges(id TEXT PRIMARY KEY, run_id TEXT NOT NULL REFERENCES chase_runs(id), leg_ordinal INTEGER NOT NULL, ordinal INTEGER NOT NULL, direction TEXT NOT NULL, from_endpoint BLOB NOT NULL, to_endpoint BLOB NOT NULL, from_key TEXT NOT NULL, to_key TEXT NOT NULL, UNIQUE(run_id,direction,from_key,to_key), UNIQUE(run_id,ordinal), FOREIGN KEY(run_id,leg_ordinal) REFERENCES chase_legs(run_id,ordinal));
CREATE INDEX citation_edges_run ON citation_edges(run_id,ordinal);
CREATE TABLE chase_candidates(id TEXT PRIMARY KEY, run_id TEXT NOT NULL REFERENCES chase_runs(id), ordinal INTEGER NOT NULL, identity_key TEXT NOT NULL, record BLOB NOT NULL, legs BLOB NOT NULL, merged INTEGER NOT NULL DEFAULT 0, UNIQUE(run_id,identity_key), UNIQUE(run_id,ordinal));
CREATE INDEX chase_candidates_run ON chase_candidates(run_id,ordinal);
PRAGMA user_version=11;`)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CreateDraft stores an initial immutable revision. Keys are scoped to actor and operation.
func (s *Store) CreateDraft(ctx context.Context, actor, workspaceID, key, templateID, templateVersion string, snapshot json.RawMessage) (Draft, error) {
	return s.CreateDraftWithExpected(ctx, actor, workspaceID, key, templateID, templateVersion, snapshot, "")
}

// CreateDraftWithExpected binds the optional create envelope field to new receipts.
func (s *Store) CreateDraftWithExpected(ctx context.Context, actor, workspaceID, key, templateID, templateVersion string, snapshot json.RawMessage, expectedPresence string) (Draft, error) {
	return s.writeDraft(ctx, actor, workspaceID, "", key, "create", 0, templateID, templateVersion, snapshot, expectedPresence)
}

// SaveDraft replaces the editable snapshot only when expectedRevision is current.
func (s *Store) SaveDraft(ctx context.Context, actor, workspaceID, draftID, key string, expectedRevision int, templateID, templateVersion string, snapshot json.RawMessage) (Draft, error) {
	return s.writeDraft(ctx, actor, workspaceID, draftID, key, "save", expectedRevision, templateID, templateVersion, snapshot, "")
}

func (s *Store) writeDraft(ctx context.Context, actor, workspaceID, draftID, key, op string, expected int, templateID, templateVersion string, snapshot json.RawMessage, expectedPresence string) (Draft, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return Draft{}, err
	}
	defer db.Close()
	request, err := json.Marshal(struct {
		DraftID         string `json:"draft_id"`
		Expected        int    `json:"expected"`
		TemplateID      string `json:"template_id"`
		TemplateVersion string `json:"template_version"`
		Snapshot        []byte `json:"snapshot"`
	}{draftID, expected, templateID, templateVersion, []byte(snapshot)})
	if err != nil {
		return Draft{}, err
	}
	requestHash := digest(request)
	if op == "create" {
		requestHash = createRequestHash(request, expectedPresence)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Draft{}, err
	}
	defer tx.Rollback()
	// Acquiring the write lock before checking the receipt serializes competing writers.
	if _, err = tx.ExecContext(ctx, `UPDATE drafts SET state=state WHERE 0`); err != nil {
		return Draft{}, err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return Draft{}, err
	}
	var storedHash string
	var response []byte
	var storedID string
	var storedRevision int
	err = tx.QueryRowContext(ctx, `SELECT request_hash,response,draft_id,revision FROM draft_requests WHERE actor=? AND operation=? AND request_key=?`, actor, op, key).Scan(&storedHash, &response, &storedID, &storedRevision)
	if err == nil {
		stored, readErr := readDraft(ctx, tx, storedID, storedRevision)
		if readErr != nil {
			return Draft{}, ErrUnavailable
		}
		legacyHash := digest(request)
		if storedHash != requestHash && !(op == "create" && storedHash == legacyHash) {
			originalID, originalExpected := "", 0
			if op == "save" {
				originalID, originalExpected = storedID, storedRevision-1
			}
			original, marshalErr := json.Marshal(struct {
				DraftID         string `json:"draft_id"`
				Expected        int    `json:"expected"`
				TemplateID      string `json:"template_id"`
				TemplateVersion string `json:"template_version"`
				Snapshot        []byte `json:"snapshot"`
			}{originalID, originalExpected, stored.TemplateID, stored.TemplateVersion, []byte(stored.Snapshot)})
			originalHash := digest(original)
			if strings.HasPrefix(storedHash, "v3:") {
				originalHash = createRequestHash(original, expectedPresence)
			}
			if marshalErr != nil || storedHash != originalHash ||
				draftID != originalID || expected != originalExpected ||
				templateID != stored.TemplateID || templateVersion != stored.TemplateVersion ||
				!sameDraftSnapshot(snapshot, stored.Snapshot) {
				return Draft{}, ErrConflict
			}
		}
		var result Draft
		if err = json.Unmarshal(response, &result); err != nil {
			return Draft{}, ErrUnavailable
		}
		return result, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Draft{}, err
	}
	var object map[string]json.RawMessage
	if actor == "" || key == "" {
		return Draft{}, &inception.Invalid{Field: "idempotency_key", Message: "actor and idempotency key required"}
	}
	if op == "save" && (draftID == "" || expected < 1) {
		return Draft{}, &inception.Invalid{Field: "expected_revision", Message: "draft and positive expected revision required"}
	}
	if json.Unmarshal(snapshot, &object) != nil || object == nil {
		return Draft{}, &inception.Invalid{Field: "snapshot", Message: "must be a JSON object"}
	}
	if templateID != "PRISMA_SLR" {
		return Draft{}, &inception.Invalid{Field: "template_id", Message: "unsupported draft template"}
	}
	if templateVersion != "1" {
		return Draft{}, &inception.Invalid{Field: "template_version", Message: "unsupported draft template version"}
	}
	if err := inception.ValidateDraftSnapshot(snapshot); err != nil {
		return Draft{}, err
	}
	var previous []byte
	if op == "create" {
		draftID, err = newID("DRF-")
		if err != nil {
			return Draft{}, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO drafts(id,current_revision,state) VALUES(?,1,'draft')`, draftID)
	} else {
		var current int
		var state string
		var oldTemplate, oldVersion string
		var previousDigest string
		err = tx.QueryRowContext(ctx, `SELECT d.current_revision,d.state,r.template_id,r.template_version,r.snapshot,r.digest FROM drafts d JOIN draft_revisions r ON r.draft_id=d.id AND r.revision=d.current_revision WHERE d.id=?`, draftID).Scan(&current, &state, &oldTemplate, &oldVersion, &previous, &previousDigest)
		if errors.Is(err, sql.ErrNoRows) {
			return Draft{}, ErrNotFound
		}
		if err != nil {
			return Draft{}, err
		}
		if digest(previous) != previousDigest {
			return Draft{}, ErrUnavailable
		}
		if current != expected || state != "draft" {
			return Draft{}, &StaleDraftError{CurrentRevision: current}
		}
		if oldTemplate != templateID {
			return Draft{}, &inception.Invalid{Field: "template_id", Message: "draft template is pinned"}
		}
		if oldVersion != templateVersion {
			return Draft{}, &inception.Invalid{Field: "template_version", Message: "draft template version is pinned"}
		}
		_, err = tx.ExecContext(ctx, `UPDATE drafts SET current_revision=? WHERE id=?`, expected+1, draftID)
	}
	if err != nil {
		return Draft{}, err
	}
	revision := expected + 1
	if _, err = tx.ExecContext(ctx, `INSERT INTO draft_revisions VALUES(?,?,?,?,?,?)`, draftID, revision, templateID, templateVersion, []byte(snapshot), digest(snapshot)); err != nil {
		return Draft{}, err
	}
	if err = appendDraftAudit(ctx, tx, workspaceID, actor, draftID, op, revision, digest(snapshot), changedFields(previous, object)); err != nil {
		return Draft{}, err
	}
	result := Draft{draftID, revision, templateID, templateVersion, append(json.RawMessage(nil), snapshot...), digest(snapshot), "draft"}
	response, err = json.Marshal(result)
	if err != nil {
		return Draft{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO draft_requests VALUES(?,?,?,?,?,?,?)`, actor, op, key, requestHash, draftID, revision, response); err != nil {
		return Draft{}, err
	}
	if err = tx.Commit(); err != nil {
		return Draft{}, err
	}
	return result, nil
}

func createRequestHash(request []byte, expectedPresence string) string {
	envelope, _ := json.Marshal(struct {
		Request          []byte `json:"request"`
		ExpectedPresence string `json:"expected_presence"`
	}{request, expectedPresence})
	return "v3:" + digest(envelope)
}

func sameDraftSnapshot(a, b []byte) bool {
	if inception.ValidateDraftSnapshot(a) != nil || inception.ValidateDraftSnapshot(b) != nil {
		return false
	}
	var left, right any
	for i, raw := range [][]byte{a, b} {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if i == 0 {
			if decoder.Decode(&left) != nil {
				return false
			}
		} else if decoder.Decode(&right) != nil {
			return false
		}
	}
	leftJSON, leftErr := json.Marshal(left)
	rightJSON, rightErr := json.Marshal(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftJSON, rightJSON)
}

func (s *Store) GetDraft(ctx context.Context, actor, workspaceID, draftID string) (Draft, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return Draft{}, err
	}
	defer db.Close()
	return readDraft(ctx, db, draftID, 0)
}

func (s *Store) ListDrafts(ctx context.Context, actor, workspaceID string) ([]Draft, error) {
	views, err := s.ListDraftViews(ctx, actor, workspaceID)
	if err != nil {
		return nil, err
	}
	result := make([]Draft, 0, len(views))
	for _, view := range views {
		result = append(result, view.Draft)
	}
	return result, nil
}

func (s *Store) GetDraftView(ctx context.Context, actor, workspaceID, draftID string) (DraftView, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return DraftView{}, err
	}
	defer db.Close()
	var view DraftView
	err = db.QueryRowContext(ctx, `SELECT d.id,d.current_revision,r.template_id,r.template_version,r.snapshot,r.digest,d.state,COALESCE(v.id,'') FROM drafts d JOIN draft_revisions r ON r.draft_id=d.id AND r.revision=d.current_revision LEFT JOIN reviews v ON v.draft_id=d.id AND d.state='confirmed' WHERE d.id=?`, draftID).Scan(&view.ID, &view.Revision, &view.TemplateID, &view.TemplateVersion, &view.Snapshot, &view.Digest, &view.State, &view.ReviewID)
	if errors.Is(err, sql.ErrNoRows) {
		return DraftView{}, ErrNotFound
	}
	if err == nil && digest(view.Snapshot) != view.Digest {
		return DraftView{}, ErrUnavailable
	}
	return view, err
}

func (s *Store) ListDraftViews(ctx context.Context, actor, workspaceID string) ([]DraftView, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `SELECT d.id,d.current_revision,r.template_id,r.template_version,r.snapshot,r.digest,d.state,COALESCE(v.id,'') FROM drafts d JOIN draft_revisions r ON r.draft_id=d.id AND r.revision=d.current_revision LEFT JOIN reviews v ON v.draft_id=d.id AND d.state='confirmed' ORDER BY d.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []DraftView{}
	for rows.Next() {
		var d DraftView
		if err = rows.Scan(&d.ID, &d.Revision, &d.TemplateID, &d.TemplateVersion, &d.Snapshot, &d.Digest, &d.State, &d.ReviewID); err != nil {
			return nil, err
		}
		if digest(d.Snapshot) != d.Digest {
			return nil, ErrUnavailable
		}
		result = append(result, d)
	}
	return result, rows.Err()
}

func readDraft(ctx context.Context, db queryRow, id string, revision int) (Draft, error) {
	var d Draft
	err := db.QueryRowContext(ctx, `SELECT d.id,r.revision,r.template_id,r.template_version,r.snapshot,r.digest,d.state FROM drafts d JOIN draft_revisions r ON r.draft_id=d.id AND r.revision=CASE WHEN ?=0 THEN d.current_revision ELSE ? END WHERE d.id=?`, revision, revision, id).Scan(&d.ID, &d.Revision, &d.TemplateID, &d.TemplateVersion, &d.Snapshot, &d.Digest, &d.State)
	if errors.Is(err, sql.ErrNoRows) {
		return Draft{}, ErrNotFound
	}
	if err == nil && digest(d.Snapshot) != d.Digest {
		return Draft{}, ErrUnavailable
	}
	return d, err
}

func digest(raw []byte) string {
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

func changedFields(previous []byte, current map[string]json.RawMessage) []string {
	old := map[string]json.RawMessage{}
	_ = json.Unmarshal(previous, &old)
	oldIntent := map[string]json.RawMessage{}
	newIntent := map[string]json.RawMessage{}
	_ = json.Unmarshal(old["intent"], &oldIntent)
	_ = json.Unmarshal(current["intent"], &newIntent)
	keys := map[string]bool{}
	for key := range oldIntent {
		keys[key] = true
	}
	for key := range newIntent {
		keys[key] = true
	}
	changed := []string{}
	for key := range keys {
		if !bytes.Equal(oldIntent[key], newIntent[key]) {
			changed = append(changed, "intent."+key)
		}
	}
	if !bytes.Equal(old["field_origins"], current["field_origins"]) {
		changed = append(changed, "field_origins")
	}
	sort.Strings(changed)
	return changed
}

func appendDraftAudit(ctx context.Context, tx *sql.Tx, workspaceID, actor, draftID, action string, revision int, revisionDigest string, fields []string) error {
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
	event := map[string]any{"action": action, "actor_id": actor, "actor_kind": "local", "event_id": eventID, "object_id": draftID, "object_kind": "draft", "operation_id": operationID, "payload": map[string]any{"revision": revision, "revision_digest": revisionDigest, "changed_fields": fields}, "payload_version": 1, "previous_hash": previous, "sequence": sequence + 1, "timestamp": time.Now().UTC().Format(time.RFC3339Nano), "workspace_id": workspaceID}
	raw, err := canonicalCreationJSON(event)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_events(sequence,event_id,encoding,envelope,event_hash) VALUES(?,?,'contract-v1',?,?)`, sequence+1, eventID, raw, digest(raw))
	return err
}

// checkAuditChain verifies the workspace inside the caller's write transaction.
// A checkpoint from an earlier full verification only skips re-encoding of the
// already-verified prefix; the prefix is still checked for sequence, hashes and
// linkage, and a mismatched tail falls back to full verification.
func (s *Store) checkAuditChain(ctx context.Context, tx *sql.Tx, workspaceID string) error {
	var after *auditCheckpoint
	if checkpoint, ok := s.checkpoint(workspaceID); ok {
		after = &checkpoint
	}
	verification, err := verifyAuditSnapshot(ctx, tx, workspaceID, true, after)
	if err != nil {
		return err
	}
	s.rememberCheckpoint(workspaceID, verification)
	return nil
}
