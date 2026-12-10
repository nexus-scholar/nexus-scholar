package workspace

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestDraftWriteRollsBackAfterAuditFailure(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	w, err := store.Create(ctx, "actor", "workspace", "Research")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ListDrafts(ctx, "actor", w.ID); err != nil {
		t.Fatal(err)
	}
	db, err := openDB(filepath.Join(root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TRIGGER fail_draft_receipt BEFORE INSERT ON draft_requests BEGIN SELECT RAISE(ABORT, 'injected receipt failure'); END`); err != nil {
		t.Fatal(err)
	}
	snapshot := json.RawMessage(`{"intent":{},"field_origins":{}}`)
	if _, err := store.CreateDraft(ctx, "actor", w.ID, "draft", "PRISMA_SLR", "1", snapshot); err == nil {
		t.Fatal("expected receipt failure")
	}
	for table, want := range map[string]int{"drafts": 0, "draft_revisions": 0, "draft_requests": 0, "audit_events": 1} {
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&count); err != nil || count != want {
			t.Fatalf("%s count %d, want %d: %v", table, count, want, err)
		}
	}
}
