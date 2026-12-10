package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"testing"
)

func TestDraftRevisionsIdempotencyAndIsolation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.Create(ctx, "owner", "workspace", "Workspace")
	if err != nil {
		t.Fatal(err)
	}
	raw := json.RawMessage(`{"intent":{"title":"Private","research_questions":[]},"field_origins":{}}`)
	d, err := s.CreateDraft(ctx, "owner", w.ID, "create", "PRISMA_SLR", "1", raw)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := s.CreateDraft(ctx, "owner", w.ID, "create", "PRISMA_SLR", "1", raw)
	if err != nil || replay.ID != d.ID || !bytes.Equal(replay.Snapshot, raw) {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	if _, err = s.CreateDraft(ctx, "owner", w.ID, "create", "PRISMA_SLR", "1", json.RawMessage(`{"intent":{},"field_origins":{}}`)); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflict: %v", err)
	}
	if _, err = s.GetDraft(ctx, "other", w.ID, d.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("isolation: %v", err)
	}
	next := json.RawMessage(`{"intent":{"title":"Revised","research_questions":[]},"field_origins":{}}`)
	d, err = s.SaveDraft(ctx, "owner", w.ID, d.ID, "save", 1, "PRISMA_SLR", "1", next)
	if err != nil || d.Revision != 2 {
		t.Fatalf("save: %+v %v", d, err)
	}
	_, err = s.SaveDraft(ctx, "owner", w.ID, d.ID, "other", 1, "PRISMA_SLR", "1", raw)
	var stale *StaleDraftError
	if !errors.As(err, &stale) || stale.CurrentRevision != 2 {
		t.Fatalf("stale: %v", err)
	}
	if _, err = s.SaveDraft(ctx, "owner", w.ID, d.ID, "template", 2, "RAPID_EVIDENCE", "1", next); err == nil {
		t.Fatal("changed pinned template")
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.GetDraft(ctx, "owner", w.ID, d.ID)
	if err != nil || got.Revision != 2 || !bytes.Equal(got.Snapshot, next) {
		t.Fatalf("reopen: %+v %v", got, err)
	}
}

func TestDraftConcurrentSaveAndTamperedAudit(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	w, err := s.Create(ctx, "owner", "create", "Workspace")
	if err != nil {
		t.Fatal(err)
	}
	raw := json.RawMessage(`{"intent":{},"field_origins":{}}`)
	d, err := s.CreateDraft(ctx, "owner", w.ID, "draft", "PRISMA_SLR", "1", raw)
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, key := range []string{"a", "b"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			_, e := s.SaveDraft(ctx, "owner", w.ID, d.ID, key, 1, "PRISMA_SLR", "1", raw)
			results <- e
		}(key)
	}
	wg.Wait()
	close(results)
	success, stale := 0, 0
	for e := range results {
		if e == nil {
			success++
		} else if errors.Is(e, ErrStaleDraft) {
			stale++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || stale != 1 {
		t.Fatalf("success=%d stale=%d", success, stale)
	}
	db, err := openDB(filepath.Join(root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE audit_events SET event_hash='tampered' WHERE sequence=2`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err = s.SaveDraft(ctx, "owner", w.ID, d.ID, "tamper", 2, "PRISMA_SLR", "1", raw); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("tampered chain: %v", err)
	}
	if _, err = s.CreateDraft(ctx, "owner", w.ID, "draft", "PRISMA_SLR", "1", raw); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("tampered chain replay: %v", err)
	}
	got, err := s.GetDraft(ctx, "owner", w.ID, d.ID)
	if err != nil || got.Revision != 2 {
		t.Fatalf("rollback: %+v %v", got, err)
	}
}

func TestDraftSnapshotDigest(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	w, err := s.Create(ctx, "owner", "w", "Workspace")
	if err != nil {
		t.Fatal(err)
	}
	raw := json.RawMessage(`{"intent":{},"field_origins":{}}`)
	d, err := s.CreateDraft(ctx, "owner", w.ID, "d", "PRISMA_SLR", "1", raw)
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(filepath.Join(root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	var event []byte
	if err = db.QueryRow(`SELECT envelope FROM audit_events WHERE sequence=2`).Scan(&event); err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Payload struct {
			RevisionDigest string `json:"revision_digest"`
		} `json:"payload"`
	}
	if err = json.Unmarshal(event, &envelope); err != nil || envelope.Payload.RevisionDigest != d.Digest {
		t.Fatalf("digest audit: %s %v", event, err)
	}
	if _, err = db.Exec(`UPDATE draft_revisions SET snapshot=? WHERE draft_id=?`, []byte(`{"intent":{"title":"altered"},"field_origins":{}}`), d.ID); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err = s.GetDraft(ctx, "owner", w.ID, d.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("get: %v", err)
	}
	if _, err = s.ListDrafts(ctx, "owner", w.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("list: %v", err)
	}
	if _, err = s.SaveDraft(ctx, "owner", w.ID, d.ID, "save", 1, "PRISMA_SLR", "1", raw); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("save: %v", err)
	}
	if _, err = s.CreateDraft(ctx, "owner", w.ID, "d", "PRISMA_SLR", "1", raw); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("replay: %v", err)
	}
}

func TestDraftAuditIdentityChecks(t *testing.T) {
	for _, field := range []string{"event_id", "workspace_id"} {
		t.Run(field, func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
			s, err := Open(root)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			w, err := s.Create(ctx, "owner", "w", "Workspace")
			if err != nil {
				t.Fatal(err)
			}
			raw := json.RawMessage(`{"intent":{},"field_origins":{}}`)
			d, err := s.CreateDraft(ctx, "owner", w.ID, "d", "PRISMA_SLR", "1", raw)
			if err != nil {
				t.Fatal(err)
			}
			db, err := openDB(filepath.Join(root, w.ID, "workspace.sqlite"), true)
			if err != nil {
				t.Fatal(err)
			}
			var original []byte
			if err = db.QueryRow(`SELECT envelope FROM audit_events WHERE sequence=2`).Scan(&original); err != nil {
				t.Fatal(err)
			}
			var event map[string]any
			if err = json.Unmarshal(original, &event); err != nil {
				t.Fatal(err)
			}
			event[field] = "other"
			altered, err := canonicalCreationJSON(event)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = db.Exec(`UPDATE audit_events SET envelope=?,event_hash=? WHERE sequence=2`, altered, digest(altered)); err != nil {
				t.Fatal(err)
			}
			db.Close()
			if _, err = s.SaveDraft(ctx, "owner", w.ID, d.ID, "save", 1, "PRISMA_SLR", "1", raw); !errors.Is(err, ErrUnavailable) {
				t.Fatalf("identity mismatch: %v", err)
			}
		})
	}
}

func TestWorkspaceRejectsFutureSchema(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	w, err := s.Create(ctx, "owner", "w", "Workspace")
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(filepath.Join(root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`PRAGMA user_version=999`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err = s.Get(ctx, "owner", w.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("future schema: %v", err)
	}
}
