package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"
)

func acceptanceProtocolFixture(t *testing.T) (context.Context, *Store, string, Workspace, Draft) {
	t.Helper()
	ctx := context.Background()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	actor := "fixture-owner"
	w, err := s.Create(ctx, actor, "workspace", "Synthetic")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "inception", "testdata", "native-unrestricted.intent.json"))
	if err != nil {
		t.Fatal(err)
	}
	var intent map[string]json.RawMessage
	if err := json.Unmarshal(raw, &intent); err != nil {
		t.Fatal(err)
	}
	delete(intent, "protocol_id")
	delete(intent, "genesis_timestamp")
	snapshot, err := json.Marshal(map[string]any{"intent": intent, "field_origins": map[string]string{"language_scope": "researcher"}})
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.CreateDraft(ctx, actor, w.ID, "fixture", "PRISMA_SLR", "1", snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return ctx, s, actor, w, d
}

func TestProtocolFixtureGenesisAndReplay(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	p, err := s.CreatePreview(ctx, actor, w.ID, d.ID, d.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != "Planned, not run" || p.Fingerprint != fmt.Sprintf("sha256:%x", sha256.Sum256(p.CanonicalBytes)) {
		t.Fatalf("invalid preview: %+v", p)
	}
	r, err := s.ConfirmDraft(ctx, actor, w.ID, d.ID, "confirm", p.ID, p.Fingerprint, p.RequiredAcknowledgments)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := s.ConfirmDraft(ctx, actor, w.ID, d.ID, "confirm", p.ID, p.Fingerprint, p.RequiredAcknowledgments)
	if err != nil || !reflect.DeepEqual(r, replay) {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	if _, err = s.ConfirmDraft(ctx, actor, w.ID, d.ID, "confirm", p.ID, "wrong", p.RequiredAcknowledgments); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed replay: %v", err)
	}
	if _, err = s.ConfirmDraft(ctx, actor, w.ID, d.ID, "another", p.ID, p.Fingerprint, p.RequiredAcknowledgments); !errors.Is(err, ErrAlreadyConfirmed) {
		t.Fatalf("second confirmation: %v", err)
	}
	got, err := s.GetProtocol(ctx, actor, w.ID, r.ReviewID)
	if err != nil || !bytes.Equal(got.CanonicalBytes, p.CanonicalBytes) || !reflect.DeepEqual(got.Confirmation, r) || got.Status != "Planned, not run" {
		t.Fatalf("read-back: %+v %v", got, err)
	}
	db, err := s.draftDB(ctx, actor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var eventBytes []byte
	var eventHash string
	if err := db.QueryRow(`SELECT envelope,event_hash FROM audit_events WHERE event_id=?`, r.EventID).Scan(&eventBytes, &eventHash); err != nil {
		t.Fatal(err)
	}
	var event struct {
		WorkspaceID string       `json:"workspace_id"`
		ActorID     string       `json:"actor_id"`
		ObjectID    string       `json:"object_id"`
		Payload     Confirmation `json:"payload"`
	}
	if err := json.Unmarshal(eventBytes, &event); err != nil {
		t.Fatal(err)
	}
	if eventHash != fmt.Sprintf("%x", sha256.Sum256(eventBytes)) || event.WorkspaceID != w.ID || event.ActorID != actor || event.ObjectID != r.ReviewID ||
		!reflect.DeepEqual(event.Payload, r) || r.DraftDigest != d.Digest || r.DraftDigest != fmt.Sprintf("%x", sha256.Sum256(d.Snapshot)) ||
		r.DraftRevision != d.Revision || r.PreviewID != p.ID || r.Fingerprint != p.Fingerprint || r.ReceiptID == "" {
		t.Fatalf("Genesis binding mismatch: event=%s receipt=%+v draft=%+v", eventBytes, r, d)
	}
	for _, table := range []string{"reviews", "protocol_versions", "confirmation_requests"} {
		var count int
		if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil || count != 1 {
			t.Fatalf("%s count %d: %v", table, count, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	root := s.root
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	afterRestart, err := reopened.GetProtocol(ctx, actor, w.ID, r.ReviewID)
	if err != nil || !reflect.DeepEqual(afterRestart, got) {
		t.Fatalf("protocol changed after restart: %+v %v", afterRestart, err)
	}
	replay, err = reopened.ConfirmDraft(ctx, actor, w.ID, d.ID, "confirm", p.ID, p.Fingerprint, p.RequiredAcknowledgments)
	if err != nil || !reflect.DeepEqual(replay, r) {
		t.Fatalf("replay after restart: %+v %v", replay, err)
	}
}

func TestAuditRejectsChangedConfirmationRequestHash(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	p, err := s.CreatePreview(ctx, actor, w.ID, d.ID, d.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmDraft(ctx, actor, w.ID, d.ID, "confirm", p.ID, p.Fingerprint, p.RequiredAcknowledgments); err != nil {
		t.Fatal(err)
	}
	if _, err = s.VerifyAudit(ctx, actor, w.ID); err != nil {
		t.Fatalf("valid confirmation: %v", err)
	}
	db, err := s.draftDB(ctx, actor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE confirmation_requests SET request_hash='corrupt'`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	_, err = s.VerifyAudit(ctx, actor, w.ID)
	var integrity *AuditIntegrityError
	if !errors.As(err, &integrity) || integrity.Code != "genesis_evidence" {
		t.Fatalf("expected genesis evidence failure, got %v", err)
	}
	if _, err = s.ConfirmDraft(ctx, actor, w.ID, d.ID, "confirm", p.ID, p.Fingerprint, p.RequiredAcknowledgments); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected replay blocked by integrity failure, got %v", err)
	}
}

func TestAuditRejectsDowngradedOrMissingProtocolSchema(t *testing.T) {
	for _, tc := range []struct {
		name string
		sql  string
	}{
		{"downgrade", `PRAGMA user_version=2; DELETE FROM audit_events WHERE sequence=(SELECT max(sequence) FROM audit_events)`},
		{"missing table", `DROP TABLE protocol_versions`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, s, actor, w, d := acceptanceProtocolFixture(t)
			p, err := s.CreatePreview(ctx, actor, w.ID, d.ID, d.Revision)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.ConfirmDraft(ctx, actor, w.ID, d.ID, "confirm", p.ID, p.Fingerprint, p.RequiredAcknowledgments); err != nil {
				t.Fatal(err)
			}
			db, err := s.draftDB(ctx, actor, w.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = db.ExecContext(ctx, `PRAGMA foreign_keys=OFF`); err == nil {
				_, err = db.ExecContext(ctx, tc.sql)
			}
			db.Close()
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.VerifyAudit(ctx, actor, w.ID)
			var integrity *AuditIntegrityError
			if !errors.As(err, &integrity) || integrity.Code != "schema_mismatch" {
				t.Fatalf("expected schema mismatch, got %v", err)
			}
		})
	}
}

func TestDraftWriteReportsCorruptCreationIntegrity(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	db, err := s.draftDB(ctx, actor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `UPDATE audit_events SET envelope='corrupt' WHERE sequence=1`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.SaveDraft(ctx, actor, w.ID, d.ID, "save", d.Revision, d.TemplateID, d.TemplateVersion, d.Snapshot)
	var integrity *AuditIntegrityError
	if !errors.As(err, &integrity) || integrity.Code != "creation_receipt" {
		t.Fatalf("expected creation integrity failure, got %v", err)
	}
	_, err = s.SaveDraft(ctx, "other", w.ID, d.ID, "save", d.Revision, d.TemplateID, d.TemplateVersion, d.Snapshot)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected scoped not found, got %v", err)
	}
}

func TestAuditRejectsDraftTablesInVersionOne(t *testing.T) {
	ctx, s, actor, w, _ := acceptanceProtocolFixture(t)
	db, err := s.draftDB(ctx, actor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `PRAGMA foreign_keys=OFF;
DROP TABLE confirmation_requests;
DROP TABLE protocol_versions;
DROP TABLE reviews;
DROP TABLE previews;
PRAGMA user_version=1`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.VerifyAudit(ctx, actor, w.ID)
	var integrity *AuditIntegrityError
	if !errors.As(err, &integrity) || integrity.Code != "schema_mismatch" {
		t.Fatalf("expected schema mismatch, got %v", err)
	}
}

func TestProtocolReadRejectsTampering(t *testing.T) {
	for _, tc := range []struct {
		name string
		sql  string
	}{
		{"protocol", `UPDATE protocol_versions SET protocol='tampered'`},
		{"draft", `UPDATE draft_revisions SET snapshot='tampered'`},
		{"receipt", `UPDATE protocol_versions SET receipt='{}'`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, s, actor, w, d := acceptanceProtocolFixture(t)
			p, err := s.CreatePreview(ctx, actor, w.ID, d.ID, d.Revision)
			if err != nil {
				t.Fatal(err)
			}
			r, err := s.ConfirmDraft(ctx, actor, w.ID, d.ID, "confirm", p.ID, p.Fingerprint, p.RequiredAcknowledgments)
			if err != nil {
				t.Fatal(err)
			}
			db, err := s.draftDB(ctx, actor, w.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = db.Exec(tc.sql); err != nil {
				t.Fatal(err)
			}
			db.Close()
			if _, err := s.GetProtocol(ctx, actor, w.ID, r.ReviewID); !errors.Is(err, ErrUnavailable) {
				t.Fatalf("tampered %s accepted: %v", tc.name, err)
			}
			if _, err := s.ConfirmDraft(ctx, actor, w.ID, d.ID, "confirm", p.ID, p.Fingerprint, p.RequiredAcknowledgments); !errors.Is(err, ErrUnavailable) {
				t.Fatalf("tampered %s replay accepted: %v", tc.name, err)
			}
		})
	}
}

func TestProtocolConfirmationBoundaries(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	p, err := s.CreatePreview(ctx, actor, w.ID, d.ID, d.Revision)
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.Create(ctx, actor, "other", "Other")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmDraft(ctx, actor, other.ID, d.ID, "cross", p.ID, p.Fingerprint, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-workspace: %v", err)
	}
	if _, err = s.ConfirmDraft(ctx, "other-actor", w.ID, d.ID, "cross", p.ID, p.Fingerprint, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-actor: %v", err)
	}
	if _, err = s.ConfirmDraft(ctx, actor, w.ID, d.ID, "bad-fingerprint", p.ID, "sha256:wrong", p.RequiredAcknowledgments); !errors.Is(err, ErrPreviewMismatch) {
		t.Fatalf("bad fingerprint: %v", err)
	}
	if _, err = s.ConfirmDraft(ctx, actor, w.ID, d.ID, "bad-ack", p.ID, p.Fingerprint, []string{"not-required"}); !errors.Is(err, ErrPreviewMismatch) {
		t.Fatalf("unexpected acknowledgment: %v", err)
	}
	if _, err = s.SaveDraft(ctx, actor, w.ID, d.ID, "save", d.Revision, d.TemplateID, d.TemplateVersion, d.Snapshot); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmDraft(ctx, actor, w.ID, d.ID, "stale", p.ID, p.Fingerprint, nil); !errors.Is(err, ErrStaleDraft) {
		t.Fatalf("stale preview: %v", err)
	}
}

func TestProtocolConcurrentConfirmationAndRollback(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	p, err := s.CreatePreview(ctx, actor, w.ID, d.ID, d.Revision)
	if err != nil {
		t.Fatal(err)
	}
	db, err := s.draftDB(ctx, actor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TRIGGER fail_confirmation BEFORE INSERT ON confirmation_requests BEGIN SELECT RAISE(ABORT,'injected failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmDraft(ctx, actor, w.ID, d.ID, "retry", p.ID, p.Fingerprint, p.RequiredAcknowledgments); err == nil {
		t.Fatal("injected failure unexpectedly committed")
	}
	for _, table := range []string{"reviews", "protocol_versions", "confirmation_requests"} {
		var count int
		if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("partial %s after failure: %d %v", table, count, err)
		}
	}
	var events int
	if err := db.QueryRow(`SELECT count(*) FROM audit_events`).Scan(&events); err != nil || events != 2 {
		t.Fatalf("partial audit after failure: %d %v", events, err)
	}
	current, err := s.GetDraft(ctx, actor, w.ID, d.ID)
	if err != nil || current.State != "draft" {
		t.Fatalf("draft after failure: %+v %v", current, err)
	}
	if _, err := db.Exec(`DROP TRIGGER fail_confirmation`); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, key := range []string{"retry", "concurrent"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			_, err := s.ConfirmDraft(ctx, actor, w.ID, d.ID, key, p.ID, p.Fingerprint, p.RequiredAcknowledgments)
			results <- err
		}(key)
	}
	wg.Wait()
	close(results)
	success, confirmed := 0, 0
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, ErrAlreadyConfirmed):
			confirmed++
		default:
			t.Fatalf("concurrent confirmation: %v", err)
		}
	}
	if success != 1 || confirmed != 1 {
		t.Fatalf("success=%d already-confirmed=%d", success, confirmed)
	}
}

func TestProtocolPreviewExpiryAndRequiredAcknowledgment(t *testing.T) {
	for _, expired := range []bool{false, true} {
		t.Run(fmt.Sprintf("expired=%v", expired), func(t *testing.T) {
			ctx, s, actor, w, d := acceptanceProtocolFixture(t)
			p, err := s.CreatePreview(ctx, actor, w.ID, d.ID, d.Revision)
			if err != nil {
				t.Fatal(err)
			}
			db, err := s.draftDB(ctx, actor, w.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			p.RequiredAcknowledgments = []string{"review-warning"}
			if expired {
				p.ExpiresAt = time.Now().UTC().Add(-time.Minute).Format(time.RFC3339Nano)
			}
			data, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`UPDATE previews SET expires_at=?,data=?,data_digest=? WHERE id=?`, p.ExpiresAt, data, digest(data), p.ID); err != nil {
				t.Fatal(err)
			}
			acks := []string(nil)
			if expired {
				acks = p.RequiredAcknowledgments
			}
			_, err = s.ConfirmDraft(ctx, actor, w.ID, d.ID, "confirm", p.ID, p.Fingerprint, acks)
			if expired && !errors.Is(err, ErrExpiredPreview) || !expired && !errors.Is(err, ErrPreviewMismatch) {
				t.Fatalf("confirmation should be rejected: %v", err)
			}
			if !expired {
				if _, err := s.ConfirmDraft(ctx, actor, w.ID, d.ID, "valid", p.ID, p.Fingerprint, []string{"review-warning"}); err != nil {
					t.Fatalf("required acknowledgment: %v", err)
				}
			}
		})
	}
}

func TestConfirmationReplayAfterPreviewExpiry(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	p, err := s.CreatePreview(ctx, actor, w.ID, d.ID, d.Revision)
	if err != nil {
		t.Fatal(err)
	}
	original, err := s.ConfirmDraft(ctx, actor, w.ID, d.ID, "confirm", p.ID, p.Fingerprint, p.RequiredAcknowledgments)
	if err != nil {
		t.Fatal(err)
	}
	db, err := s.draftDB(ctx, actor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p.ExpiresAt = time.Now().UTC().Add(-time.Minute).Format(time.RFC3339Nano)
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE previews SET expires_at=?,data=?,data_digest=? WHERE id=?`, p.ExpiresAt, data, digest(data), p.ID); err != nil {
		t.Fatal(err)
	}
	replay, err := s.ConfirmDraft(ctx, actor, w.ID, d.ID, "confirm", p.ID, p.Fingerprint, p.RequiredAcknowledgments)
	if err != nil {
		t.Fatalf("receipt replay after expiry and confirmation: %v", err)
	}
	want, _ := json.Marshal(original)
	got, _ := json.Marshal(replay)
	if !bytes.Equal(got, want) {
		t.Fatalf("receipt changed: got %s want %s", got, want)
	}
	var reviews, events int
	if err := db.QueryRow(`SELECT count(*) FROM reviews`).Scan(&reviews); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM audit_events`).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if reviews != 1 || events != 3 {
		t.Fatalf("replay wrote additional records: reviews=%d events=%d", reviews, events)
	}
}
