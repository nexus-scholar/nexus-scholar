package workspace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestWorkspaceVerificationCacheInvalidatesOnChange(t *testing.T) {
	ctx := context.Background()
	s, w, _ := storageProtocolFixture(t)
	if _, err := s.Get(ctx, "owner", w.ID); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	first, ok := s.verified[w.ID]
	s.mu.Unlock()
	if !ok {
		t.Fatal("verification was not cached")
	}
	if _, err := s.Get(ctx, "owner", w.ID); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	second := s.verified[w.ID]
	s.mu.Unlock()
	if first.identity != second.identity || first.size != second.size || !first.modTime.Equal(second.modTime) ||
		first.marker != second.marker || !os.SameFile(first.file, second.file) {
		t.Fatal("unchanged workspace was verified again")
	}
	marker := filepath.Join(s.root, w.ID, "operation")
	if err := os.WriteFile(marker, []byte("different-operation"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, "owner", w.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("changed marker served from cache: %v", err)
	}
}

func TestWorkspaceVerificationCacheRejectsMetadataPreservingReplacement(t *testing.T) {
	ctx := context.Background()
	s, w, _ := storageProtocolFixture(t)
	if _, err := s.Get(ctx, "owner", w.ID); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.root, w.ID, "workspace.sqlite")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	replacement := append([]byte(nil), raw...)
	replacement[0] ^= 0xff
	temp := path + ".replacement"
	if err = os.WriteFile(temp, replacement, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(temp, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(temp, path); err != nil {
		t.Fatal(err)
	}
	replaced, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if replaced.Size() != info.Size() || !replaced.ModTime().Equal(info.ModTime()) {
		t.Fatal("replacement did not preserve metadata")
	}
	if _, err := s.Get(ctx, "owner", w.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("metadata-preserving replacement served from cache: %v", err)
	}
	if items, err := s.List(ctx, "owner"); err != nil || len(items) != 1 || items[0].State != "unavailable" {
		t.Fatalf("list after replacement: %+v %v", items, err)
	}
}

func TestCheckpointedWritesStillDetectPrefixTampering(t *testing.T) {
	ctx := context.Background()
	s, w, d := storageProtocolFixture(t)
	revision := d.Revision
	save := func(key string) error {
		_, err := s.SaveDraft(ctx, "owner", w.ID, d.ID, key, revision, d.TemplateID, d.TemplateVersion, d.Snapshot)
		revision++
		return err
	}
	if err := save("save-1"); err != nil {
		t.Fatal(err)
	}
	if err := save("save-2"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.checkpoint(w.ID); !ok {
		t.Fatal("no checkpoint recorded after writes")
	}
	db, err := openDB(filepath.Join(s.root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE audit_events SET envelope='{"changed":true}' WHERE sequence=2`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	if err := save("save-3"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("prefix tampering accepted with a checkpoint: %v", err)
	}
}

func TestStaleCheckpointFallsBackToFullVerification(t *testing.T) {
	ctx := context.Background()
	s, w, d := storageProtocolFixture(t)
	s.mu.Lock()
	if s.checkpoints == nil {
		s.checkpoints = map[string]auditCheckpoint{}
	}
	s.checkpoints[w.ID] = auditCheckpoint{sequence: 999, hash: strings.Repeat("0", 64)}
	s.mu.Unlock()
	if _, err := s.SaveDraft(ctx, "owner", w.ID, d.ID, "save", d.Revision, d.TemplateID, d.TemplateVersion, d.Snapshot); err != nil {
		t.Fatalf("stale checkpoint blocked a valid write: %v", err)
	}
	if checkpoint, _ := s.checkpoint(w.ID); checkpoint.sequence == 999 || checkpoint.hash == strings.Repeat("0", 64) {
		t.Fatalf("checkpoint not refreshed: %+v", checkpoint)
	}
}

func TestCheckpointVerificationMatchesFull(t *testing.T) {
	ctx := context.Background()
	s, w, d := storageProtocolFixture(t)
	if _, err := s.SaveDraft(ctx, "owner", w.ID, d.ID, "save", d.Revision, d.TemplateID, d.TemplateVersion, d.Snapshot); err != nil {
		t.Fatal(err)
	}
	db, err := openDB(filepath.Join(s.root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	full, err := verifyAuditSnapshot(ctx, tx, w.ID, true, nil)
	_ = tx.Rollback()
	if err != nil {
		t.Fatal(err)
	}
	checkpoint := &auditCheckpoint{sequence: full.TailSequence, hash: full.TailHash}
	tx, err = db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	incremental, err := verifyAuditSnapshot(ctx, tx, w.ID, true, checkpoint)
	_ = tx.Rollback()
	if err != nil || !reflect.DeepEqual(full, incremental) {
		t.Fatalf("incremental %+v, full %+v: %v", incremental, full, err)
	}
}

func BenchmarkAuditVerification(b *testing.B) {
	ctx := context.Background()
	s, err := Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	w, err := s.Create(ctx, "owner", "workspace", "Benchmark")
	if err != nil {
		b.Fatal(err)
	}
	db, err := openDB(filepath.Join(s.root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	appendBenchmarkEvents(b, db, w.ID, 10000)
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		b.Fatal(err)
	}
	full, err := VerifyAuditSnapshot(ctx, tx, w.ID)
	_ = tx.Rollback()
	if err != nil {
		b.Fatal(err)
	}
	checkpoint := &auditCheckpoint{sequence: full.TailSequence, hash: full.TailHash}
	b.Run("full", func(b *testing.B) { benchmarkVerify(b, db, w.ID, nil) })
	b.Run("checkpointed", func(b *testing.B) { benchmarkVerify(b, db, w.ID, checkpoint) })
}

func benchmarkVerify(b *testing.B, db *sql.DB, workspaceID string, after *auditCheckpoint) {
	b.Helper()
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := verifyAuditSnapshot(ctx, tx, workspaceID, true, after); err != nil {
			b.Fatal(err)
		}
		_ = tx.Rollback()
	}
}

func appendBenchmarkEvents(tb testing.TB, db *sql.DB, workspaceID string, count int) {
	tb.Helper()
	tx, err := db.Begin()
	if err != nil {
		tb.Fatal(err)
	}
	defer tx.Rollback()
	var sequence int64
	var previous string
	if err := tx.QueryRow(`SELECT sequence,event_hash FROM audit_events ORDER BY sequence DESC LIMIT 1`).Scan(&sequence, &previous); err != nil {
		tb.Fatal(err)
	}
	timestamp := time.Now().UTC().Format(time.RFC3339Nano)
	for i := 0; i < count; i++ {
		sequence++
		eventID := fmt.Sprintf("EVT-%032x", sequence)
		event := map[string]any{
			"action": "save", "actor_id": "ACT-benchmark", "actor_kind": "local", "event_id": eventID,
			"object_id": workspaceID, "object_kind": "draft", "operation_id": fmt.Sprintf("OP-%032x", sequence),
			"payload":         map[string]any{"revision": sequence, "revision_digest": fmt.Sprintf("%064x", sequence), "changed_fields": []string{}},
			"payload_version": 1, "previous_hash": previous, "sequence": sequence, "timestamp": timestamp, "workspace_id": workspaceID,
		}
		raw, err := canonicalCreationJSON(event)
		if err != nil {
			tb.Fatal(err)
		}
		if _, err = tx.Exec(`INSERT INTO audit_events(sequence,event_id,encoding,envelope,event_hash) VALUES(?,?,'contract-v1',?,?)`, sequence, eventID, raw, digest(raw)); err != nil {
			tb.Fatal(err)
		}
		previous = digest(raw)
	}
	if err := tx.Commit(); err != nil {
		tb.Fatal(err)
	}
}
