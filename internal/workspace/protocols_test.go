package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func storageProtocolFixture(t *testing.T) (*Store, Workspace, Draft) {
	t.Helper()
	ctx := context.Background()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	w, err := s.Create(ctx, "owner", "workspace", "Workspace")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../inception/testdata/native-unrestricted.intent.json")
	if err != nil {
		t.Fatal(err)
	}
	var intent map[string]any
	if err = json.Unmarshal(raw, &intent); err != nil {
		t.Fatal(err)
	}
	delete(intent, "protocol_id")
	delete(intent, "genesis_timestamp")
	snapshot, _ := json.Marshal(map[string]any{"intent": intent, "field_origins": map[string]string{}})
	d, err := s.CreateDraft(ctx, "owner", w.ID, "draft", "PRISMA_SLR", "1", snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return s, w, d
}

func TestProtocolConfirmationRaceReplayAndIntegrity(t *testing.T) {
	ctx := context.Background()
	s, w, d := storageProtocolFixture(t)
	p, err := s.CreatePreview(ctx, "owner", w.ID, d.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmDraft(ctx, "owner", w.ID, d.ID, "missing", p.ID, p.Fingerprint, nil); !errors.Is(err, ErrPreviewMismatch) {
		t.Fatalf("missing acknowledgment: %v", err)
	}
	results := make(chan error, 2)
	receipts := make(chan Confirmation, 2)
	var wg sync.WaitGroup
	for _, key := range []string{"a", "b"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			r, e := s.ConfirmDraft(ctx, "owner", w.ID, d.ID, key, p.ID, p.Fingerprint, []string{"IMMUTABLE_PROTOCOL_V1"})
			results <- e
			receipts <- r
		}(key)
	}
	wg.Wait()
	close(results)
	close(receipts)
	success, conflict := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, ErrAlreadyConfirmed) {
			conflict++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("success=%d conflict=%d", success, conflict)
	}
	var receipt Confirmation
	for r := range receipts {
		if r.ReviewID != "" {
			receipt = r
		}
	}
	got, err := s.GetProtocol(ctx, "owner", w.ID, receipt.ReviewID)
	if err != nil || !bytes.Equal(got.CanonicalBytes, p.CanonicalBytes) {
		t.Fatalf("read: %v", err)
	}
	db, err := openDB(filepath.Join(s.root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var key string
	if err = db.QueryRow(`SELECT request_key FROM confirmation_requests`).Scan(&key); err != nil {
		t.Fatal(err)
	}
	replayed, err := s.ConfirmDraft(ctx, "owner", w.ID, d.ID, key, p.ID, p.Fingerprint, []string{"IMMUTABLE_PROTOCOL_V1"})
	if err != nil || replayed.ReceiptID != receipt.ReceiptID {
		t.Fatalf("replay: %v", err)
	}
	if _, err = s.ConfirmDraft(ctx, "owner", w.ID, d.ID, key, p.ID, "sha256:bad", []string{"IMMUTABLE_PROTOCOL_V1"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflict: %v", err)
	}
	if _, err = db.Exec(`UPDATE protocol_versions SET protocol='tampered'`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetProtocol(ctx, "owner", w.ID, receipt.ReviewID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("tamper: %v", err)
	}
	if _, err = db.Exec(`UPDATE protocol_versions SET protocol=?`, p.CanonicalBytes); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE previews SET data='tampered' WHERE id=?`, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetProtocol(ctx, "owner", w.ID, receipt.ReviewID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("preview tamper: %v", err)
	}
}

func TestProtocolConfirmationRollsBackOnStorageFailure(t *testing.T) {
	ctx := context.Background()
	s, w, d := storageProtocolFixture(t)
	p, err := s.CreatePreview(ctx, "owner", w.ID, d.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(filepath.Join(s.root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`CREATE TRIGGER fail_confirmation BEFORE INSERT ON confirmation_requests BEGIN SELECT RAISE(ABORT,'injected'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmDraft(ctx, "owner", w.ID, d.ID, "key", p.ID, p.Fingerprint, []string{"IMMUTABLE_PROTOCOL_V1"}); err == nil {
		t.Fatal("expected failure")
	}
	var reviews, events int
	if err = db.QueryRow(`SELECT count(*) FROM reviews`).Scan(&reviews); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM audit_events WHERE sequence>2`).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if reviews != 0 || events != 0 {
		t.Fatalf("partial commit: reviews=%d events=%d", reviews, events)
	}
	d, err = s.GetDraft(ctx, "owner", w.ID, d.ID)
	if err != nil || d.State != "draft" {
		t.Fatalf("draft: %+v %v", d, err)
	}
}

func TestProtocolMigrationPreservesDraftAndReceipt(t *testing.T) {
	ctx := context.Background()
	s, w, d := storageProtocolFixture(t)
	db, err := openDB(filepath.Join(s.root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var before []byte
	if err = db.QueryRow(`SELECT response FROM draft_requests WHERE actor='owner' AND request_key='draft'`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`DROP TABLE chase_candidates; DROP TABLE citation_edges; DROP TABLE chase_legs; DROP TABLE chase_runs; DROP TABLE recon_bindings; DROP TABLE recon_sessions; DROP TABLE recon_pools; DROP TABLE discovery_records; DROP TABLE discovery_legs; DROP TABLE discovery_runs; DROP TABLE screening_collections; DROP TABLE screening_requests; DROP TABLE screening_events; DROP TABLE screening_batches; DROP TABLE corpus_requests; DROP TABLE corpus_study_records; DROP TABLE corpus_studies; DROP TABLE corpus_snapshots; DROP TABLE corpus_diagnostics; DROP TABLE corpus_records; DROP TABLE corpus_sources; DROP TABLE assistance_requests; DROP TABLE assistance_decisions; DROP TABLE assistance_proposals; DROP TABLE assistance_runs; DROP TABLE confirmation_requests; DROP TABLE protocol_versions; DROP TABLE reviews; DROP TABLE previews; PRAGMA user_version=2`); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetDraft(ctx, "owner", w.ID, d.ID)
	if err != nil || got.Revision != d.Revision || !bytes.Equal(got.Snapshot, d.Snapshot) {
		t.Fatalf("migrated draft: %+v %v", got, err)
	}
	var after []byte
	var version int
	if err = db.QueryRow(`SELECT response FROM draft_requests WHERE actor='owner' AND request_key='draft'`).Scan(&after); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("receipt changed: %v", err)
	}
	if err = db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != workspaceSchemaChases {
		t.Fatalf("version %d: %v", version, err)
	}
	if _, err = db.Exec(`PRAGMA user_version=999`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetDraft(ctx, "owner", w.ID, d.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("future schema: %v", err)
	}
}
