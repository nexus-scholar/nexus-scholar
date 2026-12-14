package workspace

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// AuditIntegrityError identifies the first failed integrity check in sequence order.
type AuditIntegrityError struct {
	Code     string `json:"code"`
	Sequence int64  `json:"sequence,omitempty"`
	EventID  string `json:"event_id,omitempty"`
}

func (e *AuditIntegrityError) Error() string {
	return fmt.Sprintf("audit integrity failure: %s (sequence %d)", e.Code, e.Sequence)
}
func (e *AuditIntegrityError) Unwrap() error { return ErrUnavailable }

type AuditVerification struct {
	Scope            string `json:"scope"`
	TailSequence     int64  `json:"tail_sequence"`
	TailHash         string `json:"tail_hash"`
	CheckpointStatus string `json:"checkpoint_status"`
}
type AuditEvent struct {
	Sequence  int64          `json:"sequence"`
	EventID   string         `json:"event_id"`
	Encoding  string         `json:"encoding"`
	Envelope  []byte         `json:"envelope_base64"`
	Hash      string         `json:"event_hash"`
	Truncated bool           `json:"truncated,omitempty"`
	Parsed    map[string]any `json:"envelope,omitempty"`
}
type AuditPage struct {
	Events                   []AuditEvent `json:"events"`
	NextCursor               *int64       `json:"next_cursor,omitempty"`
	NonpositiveSequenceCount int64        `json:"nonpositive_sequence_count,omitempty"`
}

func auditFailure(code string, sequence int64, id string) error {
	return &AuditIntegrityError{Code: code, Sequence: sequence, EventID: id}
}

// auditCheckpoint is the tail this process already verified. It is an
// optimization only: the chain prefix is still checked for sequence, hash and
// linkage, and any change to it invalidates the checkpoint hash.
type auditCheckpoint struct {
	sequence int64
	hash     string
}

// VerifyAuditSnapshot verifies the existing chain and Genesis evidence in the caller's snapshot.
// The caller owns the transaction; no migration or write is performed.
func VerifyAuditSnapshot(ctx context.Context, tx *sql.Tx, workspaceID string) (AuditVerification, error) {
	return verifyAuditSnapshot(ctx, tx, workspaceID, true, nil)
}

// verifyAuditSnapshot verifies the chain. With a checkpoint, canonical envelope
// re-encoding is skipped for the prefix that was already fully verified; every
// other check, including hash linkage and Genesis bindings, still runs.
func verifyAuditSnapshot(ctx context.Context, tx *sql.Tx, workspaceID string, full bool, after *auditCheckpoint) (AuditVerification, error) {
	result := AuditVerification{Scope: "full", CheckpointStatus: "not_available"}
	if !full {
		result.Scope = "event_chain"
	}
	var version int
	if full {
		if err := tx.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
			return result, err
		}
		if version < workspaceSchemaV1 || version > workspaceSchemaChases {
			return result, auditFailure("unsupported_schema", 0, "")
		}
		for _, table := range []string{"previews", "reviews", "protocol_versions", "confirmation_requests"} {
			var count int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type='table' AND name=?`, table).Scan(&count); err != nil {
				return result, err
			}
			if (version >= workspaceSchemaProtocols && count != 1) || (version < workspaceSchemaProtocols && count != 0) {
				return result, auditFailure("schema_mismatch", 0, "")
			}
		}
		for _, table := range []string{"assistance_runs", "assistance_proposals", "assistance_decisions", "assistance_requests"} {
			var count int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type='table' AND name=?`, table).Scan(&count); err != nil {
				return result, err
			}
			if (version >= workspaceSchemaAssistance && count != 1) || (version < workspaceSchemaAssistance && count != 0) {
				return result, auditFailure("schema_mismatch", 0, "")
			}
		}
		for _, table := range []string{"corpus_sources", "corpus_records", "corpus_diagnostics", "corpus_snapshots", "corpus_studies", "corpus_study_records", "corpus_requests"} {
			var count int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type='table' AND name=?`, table).Scan(&count); err != nil {
				return result, err
			}
			if (version >= workspaceSchemaCorpus && count != 1) || (version < workspaceSchemaCorpus && count != 0) {
				return result, auditFailure("schema_mismatch", 0, "")
			}
		}
		for _, table := range []string{"screening_batches", "screening_events", "screening_requests", "screening_collections"} {
			var count int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type='table' AND name=?`, table).Scan(&count); err != nil {
				return result, err
			}
			if (version >= workspaceSchemaScreening && count != 1) || (version < workspaceSchemaScreening && count != 0) {
				return result, auditFailure("schema_mismatch", 0, "")
			}
		}
		for _, table := range []string{"discovery_runs", "discovery_legs", "discovery_records"} {
			var count int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type='table' AND name=?`, table).Scan(&count); err != nil {
				return result, err
			}
			if (version >= workspaceSchemaDiscovery && count != 1) || (version < workspaceSchemaDiscovery && count != 0) {
				return result, auditFailure("schema_mismatch", 0, "")
			}
		}
		for _, table := range []string{"recon_pools", "recon_sessions"} {
			var count int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type='table' AND name=?`, table).Scan(&count); err != nil {
				return result, err
			}
			if (version >= workspaceSchemaRecon && count != 1) || (version < workspaceSchemaRecon && count != 0) {
				return result, auditFailure("schema_mismatch", 0, "")
			}
		}
		for _, table := range []string{"recon_bindings"} {
			var count int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type='table' AND name=?`, table).Scan(&count); err != nil {
				return result, err
			}
			if (version >= workspaceSchemaBindings && count != 1) || (version < workspaceSchemaBindings && count != 0) {
				return result, auditFailure("schema_mismatch", 0, "")
			}
		}
		for _, table := range []string{"chase_runs", "chase_legs", "citation_edges", "chase_candidates"} {
			var count int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type='table' AND name=?`, table).Scan(&count); err != nil {
				return result, err
			}
			if (version >= workspaceSchemaChases && count != 1) || (version < workspaceSchemaChases && count != 0) {
				return result, auditFailure("schema_mismatch", 0, "")
			}
		}
		if version == workspaceSchemaV1 {
			for _, table := range []string{"drafts", "draft_revisions", "draft_requests"} {
				var count int
				if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type='table' AND name=?`, table).Scan(&count); err != nil {
					return result, err
				}
				if count != 0 {
					return result, auditFailure("schema_mismatch", 0, "")
				}
			}
		}
		required := []string{"workspace_metadata", "creation_receipt", "audit_events"}
		if version >= workspaceSchemaDrafts {
			required = append(required, "drafts", "draft_revisions", "draft_requests")
		}
		if version >= workspaceSchemaAssistance {
			required = append(required, "assistance_runs", "assistance_proposals", "assistance_decisions", "assistance_requests")
		}
		if version >= workspaceSchemaCorpus {
			required = append(required, "corpus_sources", "corpus_records", "corpus_diagnostics", "corpus_snapshots", "corpus_studies", "corpus_study_records", "corpus_requests")
		}
		if version >= workspaceSchemaScreening {
			required = append(required, "screening_batches", "screening_events", "screening_requests", "screening_collections")
		}
		if version >= workspaceSchemaDiscovery {
			required = append(required, "discovery_runs", "discovery_legs", "discovery_records")
		}
		if version >= workspaceSchemaRecon {
			required = append(required, "recon_pools", "recon_sessions")
		}
		if version >= workspaceSchemaBindings {
			required = append(required, "recon_bindings")
		}
		if version >= workspaceSchemaChases {
			required = append(required, "chase_runs", "chase_legs", "citation_edges", "chase_candidates")
		}
		for _, table := range required {
			var count int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type='table' AND name=?`, table).Scan(&count); err != nil {
				return result, err
			}
			if count != 1 {
				return result, auditFailure("schema_mismatch", 0, "")
			}
		}
		var id, name, owner, op string
		if err := tx.QueryRowContext(ctx, `SELECT id,name,owner,operation_id FROM workspace_metadata`).Scan(&id, &name, &owner, &op); err != nil || id != workspaceID || checkReceipt(ctx, tx, id, name, owner, op) != nil {
			return result, auditFailure("creation_receipt", 1, "")
		}
	}
	if after != nil {
		var tail string
		if err := tx.QueryRowContext(ctx, `SELECT event_hash FROM audit_events WHERE sequence=?`, after.sequence).Scan(&tail); err != nil || tail != after.hash {
			// The checkpoint no longer describes this chain; verify everything.
			after = nil
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT sequence,event_id,encoding,envelope,event_hash FROM audit_events ORDER BY sequence`)
	if err != nil {
		return result, err
	}
	type genesis struct {
		sequence          int64
		eventID, reviewID string
	}
	var geneses []genesis
	previous := strings.Repeat("0", 64)
	var sequence int64
	for rows.Next() {
		var e AuditEvent
		if err = rows.Scan(&e.Sequence, &e.EventID, &e.Encoding, &e.Envelope, &e.Hash); err != nil {
			rows.Close()
			return result, err
		}
		fail := func(code string) (AuditVerification, error) {
			rows.Close()
			return result, auditFailure(code, e.Sequence, e.EventID)
		}
		if e.Sequence != sequence+1 {
			return fail("sequence")
		}
		if e.Encoding != "contract-v1" {
			return fail("encoding")
		}
		if digest(e.Envelope) != e.Hash {
			return fail("event_hash")
		}
		if after != nil && e.Sequence <= after.sequence {
			// The checkpoint hash anchors this prefix to an earlier full
			// verification in this process. Any change to it breaks a hash or a
			// link, or changes the tail hash and falls back to full verification.
			var link struct {
				Sequence     int64  `json:"sequence"`
				EventID      string `json:"event_id"`
				PreviousHash string `json:"previous_hash"`
				Action       string `json:"action"`
				ObjectKind   string `json:"object_kind"`
				ObjectID     string `json:"object_id"`
			}
			if json.Unmarshal(e.Envelope, &link) != nil || link.Sequence != e.Sequence || link.EventID != e.EventID || link.PreviousHash != previous {
				return fail("envelope_binding")
			}
			if link.Action == "genesis" && link.ObjectKind == "protocol" {
				geneses = append(geneses, genesis{e.Sequence, e.EventID, link.ObjectID})
			}
			sequence, previous = e.Sequence, e.Hash
			continue
		}
		var fields map[string]any
		decoder := json.NewDecoder(bytes.NewReader(e.Envelope))
		decoder.UseNumber()
		if decoder.Decode(&fields) != nil {
			return fail("envelope")
		}
		if fields["action"] == "genesis" && fields["object_kind"] == "protocol" {
			payload, marshalErr := json.Marshal(fields["payload"])
			var receipt Confirmation
			if marshalErr != nil || json.Unmarshal(payload, &receipt) != nil {
				return fail("envelope")
			}
			fields["payload"] = receipt
		}
		canonical, ce := canonicalCreationJSON(fields)
		if ce != nil || !bytes.Equal(canonical, e.Envelope) {
			return fail("canonical_envelope")
		}
		var event struct {
			WorkspaceID    string          `json:"workspace_id"`
			Sequence       int64           `json:"sequence"`
			EventID        string          `json:"event_id"`
			PreviousHash   string          `json:"previous_hash"`
			Timestamp      string          `json:"timestamp"`
			ActorID        string          `json:"actor_id"`
			ActorKind      string          `json:"actor_kind"`
			ObjectID       string          `json:"object_id"`
			ObjectKind     string          `json:"object_kind"`
			Action         string          `json:"action"`
			OperationID    string          `json:"operation_id"`
			PayloadVersion int             `json:"payload_version"`
			Payload        json.RawMessage `json:"payload"`
		}
		if json.Unmarshal(e.Envelope, &event) != nil || event.Sequence != e.Sequence || event.EventID != e.EventID || event.WorkspaceID != workspaceID || event.PreviousHash != previous || event.ActorID == "" || event.ActorKind == "" || event.ObjectID == "" || event.ObjectKind == "" || event.Action == "" || event.OperationID == "" || event.PayloadVersion != 1 || len(event.Payload) == 0 || string(event.Payload) == "null" {
			return fail("envelope_binding")
		}
		t, te := time.Parse(time.RFC3339Nano, event.Timestamp)
		if te != nil || t.Location() != time.UTC {
			return fail("timestamp")
		}
		if event.Action == "genesis" && event.ObjectKind == "protocol" {
			geneses = append(geneses, genesis{e.Sequence, e.EventID, event.ObjectID})
		}
		sequence, previous = e.Sequence, e.Hash
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	if sequence == 0 {
		return result, auditFailure("sequence", 1, "")
	}
	if full && version < workspaceSchemaProtocols && len(geneses) > 0 {
		return result, auditFailure("genesis_evidence", geneses[0].sequence, geneses[0].eventID)
	}
	if full && version >= workspaceSchemaProtocols {
		var protocols, reviews, requests, confirmed int
		for _, item := range []struct {
			query string
			count *int
		}{{`SELECT count(*) FROM protocol_versions`, &protocols}, {`SELECT count(*) FROM reviews`, &reviews}, {`SELECT count(*) FROM confirmation_requests`, &requests}, {`SELECT count(*) FROM drafts WHERE state='confirmed'`, &confirmed}} {
			if err = tx.QueryRowContext(ctx, item.query).Scan(item.count); err != nil {
				return result, err
			}
		}
		if protocols != len(geneses) || reviews != len(geneses) || requests != len(geneses) || confirmed != len(geneses) {
			return result, auditFailure("genesis_count", 0, "")
		}
		seen := map[string]bool{}
		for _, g := range geneses {
			if seen[g.reviewID] {
				return result, auditFailure("genesis_evidence", g.sequence, g.eventID)
			}
			seen[g.reviewID] = true
			p, e := readProtocol(ctx, tx, workspaceID, g.reviewID)
			if e != nil || p.Confirmation.EventID != g.eventID {
				return result, auditFailure("genesis_evidence", g.sequence, g.eventID)
			}
		}
	}
	result.TailSequence = sequence
	result.TailHash = previous
	return result, nil
}

func (s *Store) checkpoint(id string) (auditCheckpoint, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	checkpoint, ok := s.checkpoints[id]
	return checkpoint, ok
}

func (s *Store) rememberCheckpoint(id string, verification AuditVerification) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.checkpoints == nil {
		s.checkpoints = map[string]auditCheckpoint{}
	}
	s.checkpoints[id] = auditCheckpoint{sequence: verification.TailSequence, hash: verification.TailHash}
}

// auditDB checks catalog authorization and storage identity independently of audit integrity.
func (s *Store) auditDB(ctx context.Context, actor, id string) (*sql.DB, error) {
	var op, state string
	err := s.db.QueryRowContext(ctx, `SELECT operation_id,state FROM workspace_catalog WHERE id=? AND actor=?`, id, actor).Scan(&op, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if state != "active" {
		return nil, ErrUnavailable
	}
	dir, err := s.directory(ctx, id)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrUnavailable
	}
	marker := filepath.Join(dir, "operation")
	info, err = os.Lstat(marker)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrUnavailable
	}
	raw, err := os.ReadFile(marker)
	if err != nil || string(raw) != op {
		return nil, ErrUnavailable
	}
	path := filepath.Join(dir, "workspace.sqlite")
	info, err = os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrUnavailable
	}
	return openDB(path, true)
}
func (s *Store) VerifyAudit(ctx context.Context, actor, workspaceID string) (AuditVerification, error) {
	db, err := s.auditDB(ctx, actor, workspaceID)
	if err != nil {
		return AuditVerification{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return AuditVerification{}, err
	}
	defer tx.Rollback()
	if err = s.auditIdentity(ctx, tx, actor, workspaceID, true); err != nil {
		return AuditVerification{Scope: "full", CheckpointStatus: "not_available"}, err
	}
	result, err := VerifyAuditSnapshot(ctx, tx, workspaceID)
	if err != nil {
		return result, err
	}
	return result, tx.Commit()
}
func (s *Store) AuditHistory(ctx context.Context, actor, workspaceID string, after int64, limit int) (AuditPage, error) {
	if after < 0 || limit < 1 || limit > 100 {
		return AuditPage{}, errors.New("invalid audit cursor or limit")
	}
	db, err := s.auditDB(ctx, actor, workspaceID)
	if err != nil {
		return AuditPage{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return AuditPage{}, err
	}
	defer tx.Rollback()
	if err = s.auditIdentity(ctx, tx, actor, workspaceID, false); err != nil {
		return AuditPage{}, err
	}
	page := AuditPage{Events: []AuditEvent{}}
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM audit_events WHERE sequence<=0`).Scan(&page.NonpositiveSequenceCount); err != nil {
		return AuditPage{}, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT sequence,substr(event_id,1,256),substr(encoding,1,256),substr(CAST(envelope AS BLOB),1,65536),substr(event_hash,1,256),length(CAST(envelope AS BLOB))>65536 FROM audit_events WHERE sequence>? ORDER BY sequence LIMIT ?`, after, limit+1)
	if err != nil {
		return AuditPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var e AuditEvent
		if err = rows.Scan(&e.Sequence, &e.EventID, &e.Encoding, &e.Envelope, &e.Hash, &e.Truncated); err != nil {
			return AuditPage{}, err
		}
		if len(page.Events) == limit {
			cursor := page.Events[len(page.Events)-1].Sequence
			page.NextCursor = &cursor
			break
		}
		if !e.Truncated {
			var parsed map[string]any
			decoder := json.NewDecoder(bytes.NewReader(e.Envelope))
			decoder.UseNumber()
			if json.Valid(e.Envelope) && decoder.Decode(&parsed) == nil {
				e.Parsed = parsed
			}
		}
		page.Events = append(page.Events, e)
	}
	return page, rows.Err()
}

func (s *Store) auditIdentity(ctx context.Context, tx *sql.Tx, actor, id string, full bool) error {
	var name, owner, op string
	if err := s.db.QueryRowContext(ctx, `SELECT name,actor,operation_id FROM workspace_catalog WHERE id=? AND actor=? AND state='active'`, id, actor).Scan(&name, &owner, &op); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	var foundID, foundName, foundOwner, foundOp string
	if err := tx.QueryRowContext(ctx, `SELECT id,name,owner,operation_id FROM workspace_metadata`).Scan(&foundID, &foundName, &foundOwner, &foundOp); err != nil || foundID != id {
		if full {
			return auditFailure("workspace_identity", 0, "")
		}
		return ErrUnavailable
	}
	if full && (foundName != name || foundOwner != owner || foundOp != op) {
		return auditFailure("workspace_identity", 0, "")
	}
	return nil
}
