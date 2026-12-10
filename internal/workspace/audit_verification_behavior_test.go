package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestAuditVerificationHistoryIsolationAndRestart(t *testing.T) {
	ctx := context.Background()
	s, w, d := storageProtocolFixture(t)
	p, err := s.CreatePreview(ctx, "owner", w.ID, d.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmDraft(ctx, "owner", w.ID, d.ID, "confirm", p.ID, p.Fingerprint, p.RequiredAcknowledgments); err != nil {
		t.Fatal(err)
	}
	verified, err := s.VerifyAudit(ctx, "owner", w.ID)
	if err != nil || verified.Scope != "full" || verified.TailSequence != 3 || verified.TailHash == "" {
		t.Fatalf("verification: %+v, %v", verified, err)
	}
	first, err := s.AuditHistory(ctx, "owner", w.ID, 0, 2)
	if err != nil || len(first.Events) != 2 || first.NextCursor == nil || *first.NextCursor != 2 {
		t.Fatalf("first page: %+v, %v", first, err)
	}
	last, err := s.AuditHistory(ctx, "owner", w.ID, *first.NextCursor, 2)
	if err != nil || len(last.Events) != 1 || last.Events[0].Sequence != 3 || last.NextCursor != nil || last.Events[0].Hash != verified.TailHash {
		t.Fatalf("last page: %+v, %v", last, err)
	}
	encoded, err := json.Marshal(append(first.Events, last.Events...))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encoded, d.Snapshot) || bytes.Contains(encoded, p.CanonicalBytes) {
		t.Fatal("history exposed the draft snapshot or protocol bytes")
	}
	for _, args := range [][2]int64{{-1, 1}, {0, 0}, {0, 101}} {
		if _, err := s.AuditHistory(ctx, "owner", w.ID, args[0], int(args[1])); err == nil {
			t.Fatalf("accepted invalid cursor/limit %v", args)
		}
	}
	if _, err := s.VerifyAudit(ctx, "intruder", w.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-owner verification: %v", err)
	}
	if _, err := s.AuditHistory(ctx, "intruder", w.ID, 0, 2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-owner history: %v", err)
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
	again, err := reopened.VerifyAudit(ctx, "owner", w.ID)
	if err != nil || !reflect.DeepEqual(verified, again) {
		t.Fatalf("verification after restart: %+v, %v", again, err)
	}
	after, err := reopened.AuditHistory(ctx, "owner", w.ID, 0, 2)
	if err != nil || !reflect.DeepEqual(first, after) {
		t.Fatalf("history after restart: %+v, %v", after, err)
	}
}

func TestAuditHistoryRejectsSwappedWorkspaceDatabase(t *testing.T) {
	ctx := context.Background()
	s, first, _ := storageProtocolFixture(t)
	second, err := s.Create(ctx, "another-owner", "other", "Private workspace")
	if err != nil {
		t.Fatal(err)
	}
	privateSnapshot := json.RawMessage(`{"intent":{"title":"private-other-owner-data"},"field_origins":{}}`)
	if _, err := s.CreateDraft(ctx, "another-owner", second.ID, "private", "PRISMA_SLR", "1", privateSnapshot); err != nil {
		t.Fatal(err)
	}
	otherBytes, err := os.ReadFile(filepath.Join(s.root, second.ID, "workspace.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.root, first.ID, "workspace.sqlite"), otherBytes, 0600); err != nil {
		t.Fatal(err)
	}
	page, err := s.AuditHistory(ctx, "owner", first.ID, 0, 100)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("history of swapped database must be unavailable; got page %+v, error %v", page, err)
	}
	if len(page.Events) != 0 {
		t.Fatalf("history leaked events from another workspace: %+v", page.Events)
	}
}

func TestAuditHistoryHandlesCorruptCreationEventSafely(t *testing.T) {
	ctx := context.Background()
	s, w, _ := storageProtocolFixture(t)
	db, err := openDB(filepath.Join(s.root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE audit_events SET envelope='not json' WHERE sequence=1`); err != nil {
		t.Fatal(err)
	}
	page, err := s.AuditHistory(ctx, "owner", w.ID, 0, 100)
	if err != nil || len(page.Events) < 1 || !bytes.Equal(page.Events[0].Envelope, []byte("not json")) || page.Events[0].Parsed != nil {
		t.Fatalf("history must retain corrupt bytes without parsing: %+v, %v", page, err)
	}
	encoded, err := json.Marshal(page)
	if err != nil || !bytes.Contains(encoded, []byte(`"envelope_base64":"bm90IGpzb24="`)) {
		t.Fatalf("history did not safely encode corrupt bytes: %s, %v", encoded, err)
	}
	_, err = s.VerifyAudit(ctx, "owner", w.ID)
	var failure *AuditIntegrityError
	if !errors.As(err, &failure) || !errors.Is(err, ErrUnavailable) || failure.Code == "" || failure.Sequence != 1 {
		t.Fatalf("verification did not identify corrupt creation event: %v", err)
	}
}

func TestAuditVerificationDetectsTampering(t *testing.T) {
	for _, tc := range []struct {
		name, sql string
	}{
		{"event", `UPDATE audit_events SET event_hash='bad' WHERE sequence=2`},
		{"gap", `DELETE FROM audit_events WHERE sequence=2`},
		{"protocol", `UPDATE protocol_versions SET protocol='bad'`},
		{"receipt", `UPDATE confirmation_requests SET response='bad'`},
		{"draft", `UPDATE draft_revisions SET snapshot='bad'`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s, w, d := storageProtocolFixture(t)
			p, err := s.CreatePreview(ctx, "owner", w.ID, d.ID, 1)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.ConfirmDraft(ctx, "owner", w.ID, d.ID, "confirm", p.ID, p.Fingerprint, p.RequiredAcknowledgments); err != nil {
				t.Fatal(err)
			}
			db, err := openDB(filepath.Join(s.root, w.ID, "workspace.sqlite"), true)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err := db.Exec(tc.sql); err != nil {
				t.Fatal(err)
			}
			_, err = s.VerifyAudit(ctx, "owner", w.ID)
			var integrity *AuditIntegrityError
			if !errors.As(err, &integrity) || !errors.Is(err, ErrUnavailable) || integrity.Code == "" {
				t.Fatalf("verification after %s tamper: %v", tc.name, err)
			}
		})
	}
}
