package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
)

func TestAuditGapRefusesWritesWithoutAffectingAnotherWorkspace(t *testing.T) {
	ctx := context.Background()
	s, w, d := storageProtocolFixture(t)
	snapshot := json.RawMessage(`{"intent":{},"field_origins":{}}`)
	if _, err := s.SaveDraft(ctx, "owner", w.ID, d.ID, "save-before-gap", 1, "PRISMA_SLR", "1", snapshot); err != nil {
		t.Fatal(err)
	}
	other, err := s.Create(ctx, "owner", "other-workspace", "Other")
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(filepath.Join(s.root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`DELETE FROM audit_events WHERE sequence=2`); err != nil {
		t.Fatal(err)
	}
	var before int
	if err := db.QueryRow(`SELECT count(*) FROM audit_events`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveDraft(ctx, "owner", w.ID, d.ID, "save-after-gap", 2, "PRISMA_SLR", "1", snapshot); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("save against a gap: got %v, want ErrUnavailable", err)
	}
	if _, err := s.CreateDraft(ctx, "owner", w.ID, "create-after-gap", "PRISMA_SLR", "1", snapshot); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("create against a gap: got %v, want ErrUnavailable", err)
	}
	var events, revisions, drafts int
	for query, dest := range map[string]*int{
		`SELECT count(*) FROM audit_events`:    &events,
		`SELECT count(*) FROM draft_revisions`: &revisions,
		`SELECT count(*) FROM drafts`:          &drafts,
	} {
		if err := db.QueryRow(query).Scan(dest); err != nil {
			t.Fatal(err)
		}
	}
	if events != before || revisions != 2 || drafts != 1 {
		t.Fatalf("refused writes changed state: events=%d (was %d), revisions=%d, drafts=%d", events, before, revisions, drafts)
	}
	if _, err := s.CreateDraft(ctx, "owner", other.ID, "independent", "PRISMA_SLR", "1", snapshot); err != nil {
		t.Fatalf("other workspace should remain writable: %v", err)
	}
}
