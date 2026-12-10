package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCreationCanonicalUnicode(t *testing.T) {
	value := map[string]any{"z": "literal \\u2028", "a": "😀\u2028\u2029<&"}
	got, err := canonicalCreationJSON(value)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("{\"a\":\"😀\u2028\u2029<&\",\"z\":\"literal \\\\u2028\"}")
	if !bytes.Equal(got, want) {
		t.Fatalf("canonical bytes %q, want %q", got, want)
	}
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	w, err := s.Create(context.Background(), "actor", "key", "😀\u2028\u2029")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Get(context.Background(), "actor", w.ID); err != nil {
		t.Fatal(err)
	}
}

func TestCreateInterruptedAtCommitBoundaries(t *testing.T) {
	for _, boundary := range []string{"catalog", "workspace"} {
		t.Run(boundary, func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
			s, err := Open(root)
			if err != nil {
				t.Fatal(err)
			}
			injected := errors.New("interrupted")
			s.afterCommit = func(point string) error {
				if point == boundary {
					return injected
				}
				return nil
			}
			if _, err = s.Create(ctx, "actor", "key", "Name"); err == nil {
				t.Fatal("expected interruption")
			}
			var id string
			if err = s.db.QueryRow(`SELECT id FROM workspace_catalog`).Scan(&id); err != nil {
				t.Fatal(err)
			}
			if err = s.Close(); err != nil {
				t.Fatal(err)
			}
			s, err = Open(root)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			w, err := s.Create(ctx, "actor", "key", "Name")
			if err != nil || w.ID != id {
				t.Fatalf("retry: %+v %v", w, err)
			}
			db, err := openDB(filepath.Join(root, id, "workspace.sqlite"), true)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			var events, receipts int
			if err = db.QueryRow(`SELECT count(*) FROM audit_events`).Scan(&events); err != nil {
				t.Fatal(err)
			}
			if err = db.QueryRow(`SELECT count(*) FROM creation_receipt`).Scan(&receipts); err != nil {
				t.Fatal(err)
			}
			if events != 1 || receipts != 1 {
				t.Fatalf("events=%d receipts=%d", events, receipts)
			}
		})
	}
}

func TestProvisionReopenAndIsolation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.Create(ctx, "actor", "request", "Research")
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.Create(ctx, "actor", "request", "Research")
	if err != nil || again.ID != w.ID {
		t.Fatalf("retry: %+v %v", again, err)
	}
	if _, err = s.Create(ctx, "actor", "request", "Different"); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflict: %v", err)
	}
	if _, err = s.Get(ctx, "other", w.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("scope: %v", err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.Get(ctx, "actor", w.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := s.List(ctx, "actor"); err != nil || len(list) != 1 || list[0].State != "active" {
		t.Fatalf("list: %+v %v", list, err)
	}
	if err = os.Remove(filepath.Join(root, w.ID, "workspace.sqlite")); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Get(ctx, "actor", w.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("missing: %v", err)
	}
	if list, err := s.List(ctx, "actor"); err != nil || len(list) != 1 || list[0].State != "unavailable" {
		t.Fatalf("missing list: %+v %v", list, err)
	}
	if _, err = os.Stat(filepath.Join(root, w.ID, "workspace.sqlite")); !os.IsNotExist(err) {
		t.Fatalf("missing database recreated: %v", err)
	}
}

func TestPendingCommittedDatabaseMissingNeverRecreated(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.Create(ctx, "actor", "key", "Name")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`UPDATE workspace_catalog SET state='pending' WHERE id=?`, w.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.RemoveAll(filepath.Join(root, w.ID)); err != nil {
		t.Fatal(err)
	}
	s, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.Create(ctx, "actor", "key", "Name"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("retry: %v", err)
	}
	if list, err := s.List(ctx, "actor"); err != nil || len(list) != 1 || list[0].State != "unavailable" {
		t.Fatalf("missing pending list: %+v %v", list, err)
	}
	if _, err = os.Stat(filepath.Join(root, w.ID)); !os.IsNotExist(err) {
		t.Fatalf("directory recreated: %v", err)
	}
}

func TestCreationReceiptRejectsRehashedChangedEvent(t *testing.T) {
	ctx := context.Background()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	w, err := s.Create(ctx, "actor", "key", "Name")
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(filepath.Join(s.root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	var raw []byte
	if err = db.QueryRow(`SELECT envelope FROM audit_events WHERE sequence=1`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var event map[string]any
	if err = json.Unmarshal(raw, &event); err != nil {
		t.Fatal(err)
	}
	event["object_id"] = "different"
	raw, err = json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	if _, err = db.Exec(`UPDATE audit_events SET envelope=?, event_hash=?`, raw, hash); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE creation_receipt SET event_hash=?`, hash); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err = s.Get(ctx, "actor", w.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("tampered event: %v", err)
	}
}

func TestPendingReconciliationAndTamper(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	id := "WSP-00000000000000000000000000000001"
	_, err = s.db.Exec(`INSERT INTO workspace_catalog(id,name,actor,operation_id,request_key,state) VALUES(?,?,?,?,?,'pending')`, id, "Pending", "actor", "operation", "key")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.Get(ctx, "actor", id); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.root, id, "workspace.sqlite")
	db, err := openDB(path, true)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`UPDATE audit_events SET event_hash='tampered'`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Get(ctx, "actor", id); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("tamper: %v", err)
	}
}

func TestRestartAfterWorkspaceCommitBeforePublication(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.Create(ctx, "actor", "key", "Pending publication")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`UPDATE workspace_catalog SET state='pending' WHERE id=?`, w.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.Get(ctx, "actor", w.ID); err != nil {
		t.Fatal(err)
	}
	db, err := openDB(filepath.Join(root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM audit_events`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("event count %d: %v", count, err)
	}
}
