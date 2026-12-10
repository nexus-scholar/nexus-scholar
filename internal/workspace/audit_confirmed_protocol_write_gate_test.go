package workspace

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCorruptConfirmedProtocolRefusesOtherDraftWrites(t *testing.T) {
	ctx := context.Background()
	s, w, first := storageProtocolFixture(t)
	firstPreview, err := s.CreatePreview(ctx, "owner", w.ID, first.ID, first.Revision)
	if err != nil {
		t.Fatal(err)
	}
	confirmed, err := s.ConfirmDraft(ctx, "owner", w.ID, first.ID, "confirm-first", firstPreview.ID, firstPreview.Fingerprint, firstPreview.RequiredAcknowledgments)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.CreateDraft(ctx, "owner", w.ID, "second-draft", "PRISMA_SLR", "1", first.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	secondPreview, err := s.CreatePreview(ctx, "owner", w.ID, second.ID, second.Revision)
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(filepath.Join(s.root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE protocol_versions SET protocol='tampered' WHERE review_id=?`, confirmed.ReviewID); err != nil {
		t.Fatal(err)
	}
	before, err := s.AuditHistory(ctx, "owner", w.ID, 0, 100)
	if err != nil || len(before.Events) == 0 {
		t.Fatalf("history after protocol tamper: %+v, %v", before, err)
	}
	_, err = s.SaveDraft(ctx, "owner", w.ID, second.ID, "save-after-tamper", second.Revision, "PRISMA_SLR", "1", second.Snapshot)
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("save with corrupted confirmed protocol: %v", err)
	}
	_, err = s.CreatePreview(ctx, "owner", w.ID, second.ID, second.Revision)
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("preview with corrupted confirmed protocol: %v", err)
	}
	_, err = s.ConfirmDraft(ctx, "owner", w.ID, second.ID, "confirm-after-tamper", secondPreview.ID, secondPreview.Fingerprint, secondPreview.RequiredAcknowledgments)
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("confirmation with corrupted confirmed protocol: %v", err)
	}
	after, err := s.AuditHistory(ctx, "owner", w.ID, 0, 100)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Errorf("refused writes changed history: before=%+v after=%+v err=%v", before, after, err)
	}
	var revisions, previews, reviews, confirmations int
	for query, count := range map[string]*int{
		`SELECT count(*) FROM draft_revisions`:       &revisions,
		`SELECT count(*) FROM previews`:              &previews,
		`SELECT count(*) FROM reviews`:               &reviews,
		`SELECT count(*) FROM confirmation_requests`: &confirmations,
	} {
		if err := db.QueryRow(query).Scan(count); err != nil {
			t.Fatal(err)
		}
	}
	if revisions != 2 || previews != 2 || reviews != 1 || confirmations != 1 {
		t.Fatalf("refused writes changed state: revisions=%d previews=%d reviews=%d confirmations=%d", revisions, previews, reviews, confirmations)
	}
}
