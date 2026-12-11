package workspace

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanupPreservesExpiredPreviewResponse(t *testing.T) {
	ctx := context.Background()
	s, w, confirmedDraft := storageProtocolFixture(t)
	confirmedPreview, err := s.CreatePreview(ctx, "owner", w.ID, confirmedDraft.ID, confirmedDraft.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmDraft(ctx, "owner", w.ID, confirmedDraft.ID, "confirm", confirmedPreview.ID, confirmedPreview.Fingerprint, confirmedPreview.RequiredAcknowledgments); err != nil {
		t.Fatal(err)
	}
	pendingDraft, err := s.CreateDraft(ctx, "owner", w.ID, "pending-draft", "PRISMA_SLR", "1", confirmedDraft.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	pendingPreview, err := s.CreatePreview(ctx, "owner", w.ID, pendingDraft.ID, pendingDraft.Revision)
	if err != nil {
		t.Fatal(err)
	}
	root := s.root
	db, err := openDB(filepath.Join(root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339Nano)
	if _, err = db.Exec(`UPDATE previews SET expires_at=? WHERE id=?`, past, pendingPreview.ID); err != nil {
		db.Close()
		t.Fatal(err)
	}
	var confirmedData []byte
	if err = db.QueryRow(`SELECT data FROM previews WHERE id=?`, confirmedPreview.ID).Scan(&confirmedData); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db, err = openDB(filepath.Join(root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	var pendingData []byte
	var pendingExpires string
	if err = db.QueryRow(`SELECT data,expires_at FROM previews WHERE id=?`, pendingPreview.ID).Scan(&pendingData, &pendingExpires); err != nil {
		db.Close()
		t.Fatal(err)
	}
	var confirmedAfter []byte
	if err = db.QueryRow(`SELECT data FROM previews WHERE id=?`, confirmedPreview.ID).Scan(&confirmedAfter); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	if !bytes.Equal(pendingData, expiredPreviewData) || pendingExpires != past {
		t.Fatalf("expired preview not tombstoned in place: %q %q", pendingData, pendingExpires)
	}
	if !bytes.Equal(confirmedAfter, confirmedData) {
		t.Fatal("confirmed preview payload was changed")
	}
	if _, err := s.ConfirmDraft(ctx, "owner", w.ID, pendingDraft.ID, "expired-key", pendingPreview.ID, "sha256:whatever", nil); !errors.Is(err, ErrExpiredPreview) {
		t.Fatalf("expired preview after restart: %v", err)
	}
	if _, err := s.ConfirmDraft(ctx, "owner", w.ID, pendingDraft.ID, "missing-key", "PRV-00000000000000000000000000000000", "sha256:whatever", nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown preview: %v", err)
	}
	if _, err := s.ConfirmDraft(ctx, "owner", w.ID, confirmedDraft.ID, "confirm", confirmedPreview.ID, confirmedPreview.Fingerprint, confirmedPreview.RequiredAcknowledgments); err != nil {
		t.Fatalf("receipt replay after cleanup: %v", err)
	}
}

func TestCleanupRemovesOldUnreferencedStagingOnly(t *testing.T) {
	ctx := context.Background()
	source, w, _, _, _, sourceActor := actorProtocolFixture(t)
	bundle := stagedBackup(t, source, sourceActor, w.ID)
	receiver, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	receiverActor, err := receiver.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	inspection := stageInto(t, receiver, receiverActor, bundle)
	var stagedDir string
	if err = receiver.db.QueryRow(`SELECT staged_directory FROM restore_operations WHERE id=?`, inspection.RestoreID).Scan(&stagedDir); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-48 * time.Hour)
	stagedPath := filepath.Join(receiver.root, stagedDir)
	if err = os.Chtimes(stagedPath, old, old); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(receiver.root, "restore-orphan")
	if err = os.Mkdir(orphan, 0700); err != nil {
		t.Fatal(err)
	}
	if err = markStaging(orphan); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(orphan, old, old); err != nil {
		t.Fatal(err)
	}
	fresh := filepath.Join(receiver.root, "backup-fresh")
	if err = os.Mkdir(fresh, 0700); err != nil {
		t.Fatal(err)
	}
	if err = markStaging(fresh); err != nil {
		t.Fatal(err)
	}
	userFolder := filepath.Join(receiver.root, "backup-before-upgrade")
	if err = os.Mkdir(userFolder, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(userFolder, old, old); err != nil {
		t.Fatal(err)
	}
	if err = receiver.Close(); err != nil {
		t.Fatal(err)
	}
	receiver, err = Open(receiver.root)
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	for path, want := range map[string]bool{stagedPath: true, orphan: false, fresh: true, userFolder: true} {
		_, statErr := os.Stat(path)
		if (statErr == nil) != want {
			t.Fatalf("%s exists=%v, want %v", filepath.Base(path), statErr == nil, want)
		}
	}
}
