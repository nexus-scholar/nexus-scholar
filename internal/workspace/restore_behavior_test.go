package workspace

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func stagedBackup(t *testing.T, source *Store, actor string, workspaceID string) BackupPackage {
	t.Helper()
	bundle, err := source.Backup(context.Background(), actor, workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	return bundle
}

func stageInto(t *testing.T, store *Store, actor string, bundle BackupPackage) RestoreInspection {
	t.Helper()
	inspection, err := store.StageRestore(context.Background(), actor, bytes.NewReader(bundle.Data), int64(len(bundle.Data)))
	if err != nil {
		t.Fatal(err)
	}
	return inspection
}

func TestRestoreInterruptionAfterPendingAndAfterOwnershipGrant(t *testing.T) {
	ctx := context.Background()
	source, w, _, _, _, sourceActor := actorProtocolFixture(t)
	bundle := stagedBackup(t, source, sourceActor, w.ID)

	t.Run("after pending catalog operation", func(t *testing.T) {
		receiver, err := Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		receiverActor, _ := receiver.LocalActor(ctx)
		inspection := stageInto(t, receiver, receiverActor, bundle)
		row, err := receiver.restoreRow(ctx, receiverActor, inspection.RestoreID)
		if err != nil {
			t.Fatal(err)
		}
		if err = receiver.prepareRestore(ctx, row); err != nil {
			t.Fatal(err)
		}
		if err = receiver.Close(); err != nil {
			t.Fatal(err)
		}
		receiver, err = Open(receiver.root)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = receiver.Close() })
		if _, err = receiver.Get(ctx, receiverActor, w.ID); err != nil {
			t.Fatalf("interrupted restore not published: %v", err)
		}
		history, err := receiver.AuditHistory(ctx, receiverActor, w.ID, 0, 100)
		if err != nil || countRecovery(history) != 1 {
			t.Fatalf("recovery events: %v", err)
		}
	})

	t.Run("after ownership grant", func(t *testing.T) {
		receiver, err := Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		receiverActor, _ := receiver.LocalActor(ctx)
		inspection := stageInto(t, receiver, receiverActor, bundle)
		row, err := receiver.restoreRow(ctx, receiverActor, inspection.RestoreID)
		if err != nil {
			t.Fatal(err)
		}
		if err = receiver.prepareRestore(ctx, row); err != nil {
			t.Fatal(err)
		}
		eventID, err := receiver.grantOwnership(ctx, row)
		if err != nil {
			t.Fatal(err)
		}
		if err = receiver.markGranted(ctx, row, eventID); err != nil {
			t.Fatal(err)
		}
		var state string
		if err = receiver.db.QueryRow(`SELECT state FROM workspace_catalog WHERE id=?`, w.ID).Scan(&state); err != nil || state != "pending" {
			t.Fatalf("catalog before restart: %q %v", state, err)
		}
		if err = receiver.Close(); err != nil {
			t.Fatal(err)
		}
		receiver, err = Open(receiver.root)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = receiver.Close() })
		if _, err = receiver.Get(ctx, receiverActor, w.ID); err != nil {
			t.Fatalf("granted restore not published: %v", err)
		}
		history, err := receiver.AuditHistory(ctx, receiverActor, w.ID, 0, 100)
		if err != nil || countRecovery(history) != 1 {
			t.Fatalf("recovery events after grant: %v", err)
		}
	})
}

func TestRestoreRefusesActiveWorkspaceAndRecoversUnavailableEntry(t *testing.T) {
	ctx := context.Background()
	source, w, _, _, _, sourceActor := actorProtocolFixture(t)
	bundle := stagedBackup(t, source, sourceActor, w.ID)
	receiver, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	receiverActor, _ := receiver.LocalActor(ctx)
	first := stageInto(t, receiver, receiverActor, bundle)
	if _, err = receiver.ConfirmRestore(ctx, receiverActor, first.RestoreID, first.ManifestDigest); err != nil {
		t.Fatal(err)
	}
	if _, err = receiver.StageRestore(ctx, receiverActor, bytes.NewReader(bundle.Data), int64(len(bundle.Data))); !errors.Is(err, ErrActiveWorkspace) {
		t.Fatalf("active workspace overwritten: %v", err)
	}
	var damagedPath string
	if err = receiver.db.QueryRow(`SELECT path FROM workspace_catalog WHERE id=?`, w.ID).Scan(&damagedPath); err != nil {
		t.Fatal(err)
	}
	damagedDir := filepath.Join(receiver.root, damagedPath)
	sentinel := filepath.Join(damagedDir, "keep.txt")
	if err = os.WriteFile(sentinel, []byte("damaged but preserved"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(damagedDir, "workspace.sqlite")); err != nil {
		t.Fatal(err)
	}
	items, err := receiver.List(ctx, receiverActor)
	if err != nil || len(items) != 1 || items[0].State != "unavailable" {
		t.Fatalf("unavailable state: %+v %v", items, err)
	}
	second := stageInto(t, receiver, receiverActor, bundle)
	if !second.Recovery {
		t.Fatalf("expected recovery inspection: %+v", second)
	}
	status, err := receiver.ConfirmRestore(ctx, receiverActor, second.RestoreID, second.ManifestDigest)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Recovery || status.Workspace.State != "active" {
		t.Fatalf("recovery status: %+v", status)
	}
	if _, err = os.Stat(sentinel); err != nil {
		t.Fatalf("damaged directory was not preserved: %v", err)
	}
	if _, err = receiver.Get(ctx, receiverActor, w.ID); err != nil {
		t.Fatal(err)
	}
	var newPath string
	if err = receiver.db.QueryRow(`SELECT path FROM workspace_catalog WHERE id=?`, w.ID).Scan(&newPath); err != nil {
		t.Fatal(err)
	}
	if newPath == damagedPath {
		t.Fatal("catalog was not repointed")
	}
}

func TestRestoreRejectsCorruptIncompleteUnsafeAndUnsupportedPackages(t *testing.T) {
	ctx := context.Background()
	source, w, _, _, approval, sourceActor := actorProtocolFixture(t)
	bundle := stagedBackup(t, source, sourceActor, w.ID)
	manifestRaw, snapshotRaw := unzipPackage(t, bundle.Data)

	receiver, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	receiverActor, _ := receiver.LocalActor(ctx)

	t.Run("corrupt snapshot", func(t *testing.T) {
		corrupt := append([]byte(nil), snapshotRaw...)
		corrupt[len(corrupt)/2] ^= 0xff
		data := zipPackage(t, map[string][]byte{"manifest.json": manifestRaw, "workspace.sqlite": corrupt})
		if _, err := receiver.StageRestore(ctx, receiverActor, bytes.NewReader(data), int64(len(data))); !errors.Is(err, ErrInvalidPackage) {
			t.Fatalf("corrupt snapshot accepted: %v", err)
		}
	})

	t.Run("unsafe path", func(t *testing.T) {
		data := zipPackage(t, map[string][]byte{"manifest.json": manifestRaw, "../workspace.sqlite": snapshotRaw})
		if _, err := receiver.StageRestore(ctx, receiverActor, bytes.NewReader(data), int64(len(data))); !errors.Is(err, ErrInvalidPackage) {
			t.Fatalf("unsafe path accepted: %v", err)
		}
	})

	t.Run("duplicate entry", func(t *testing.T) {
		data := zipPackageDuplicates(t, manifestRaw, snapshotRaw)
		if _, err := receiver.StageRestore(ctx, receiverActor, bytes.NewReader(data), int64(len(data))); !errors.Is(err, ErrInvalidPackage) {
			t.Fatalf("duplicate entry accepted: %v", err)
		}
	})

	t.Run("incomplete package", func(t *testing.T) {
		data := zipPackage(t, map[string][]byte{"manifest.json": manifestRaw})
		if _, err := receiver.StageRestore(ctx, receiverActor, bytes.NewReader(data), int64(len(data))); !errors.Is(err, ErrInvalidPackage) {
			t.Fatalf("incomplete package accepted: %v", err)
		}
	})

	t.Run("unsupported version", func(t *testing.T) {
		var manifest BackupManifest
		if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
			t.Fatal(err)
		}
		manifest.FormatVersion = 99
		raw, _ := json.Marshal(manifest)
		data := zipPackage(t, map[string][]byte{"manifest.json": raw, "workspace.sqlite": snapshotRaw})
		if _, err := receiver.StageRestore(ctx, receiverActor, bytes.NewReader(data), int64(len(data))); !errors.Is(err, ErrUnsupportedPackage) {
			t.Fatalf("unsupported version accepted: %v", err)
		}
	})

	t.Run("altered protocol with recomputed checksums", func(t *testing.T) {
		altered := append([]byte(nil), snapshotRaw...)
		path := filepath.Join(t.TempDir(), "workspace.sqlite")
		if err := os.WriteFile(path, altered, 0600); err != nil {
			t.Fatal(err)
		}
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		result, err := db.Exec(`UPDATE protocol_versions SET protocol=?`, []byte("altered but checksummed"))
		if err != nil {
			t.Fatal(err)
		}
		if affected, _ := result.RowsAffected(); affected != 1 {
			t.Fatalf("expected one protocol, affected %d", affected)
		}
		db.Close()
		altered, err = os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var manifest BackupManifest
		if err = json.Unmarshal(manifestRaw, &manifest); err != nil {
			t.Fatal(err)
		}
		manifest.Files[0].Size = int64(len(altered))
		manifest.Files[0].SHA256 = digestBytes(altered)
		raw, _ := json.Marshal(manifest)
		data := zipPackage(t, map[string][]byte{"manifest.json": raw, "workspace.sqlite": altered})
		if _, err := receiver.StageRestore(ctx, receiverActor, bytes.NewReader(data), int64(len(data))); !errors.Is(err, ErrInvalidPackage) {
			t.Fatalf("altered protocol with recomputed checksums accepted: %v", err)
		}
		if approval.ReviewID == "" {
			t.Fatal("missing approval")
		}
	})
}

func TestBackupIsConsistentDuringUncommittedWrite(t *testing.T) {
	ctx := context.Background()
	source, w, _, _, _, sourceActor := actorProtocolFixture(t)
	before, err := source.VerifyAudit(ctx, sourceActor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	writer, err := sql.Open("sqlite", filepath.Join(source.root, w.ID, "workspace.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	tx, err := writer.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var sequence int64
	var previous string
	if err = tx.QueryRow(`SELECT sequence,event_hash FROM audit_events ORDER BY sequence DESC LIMIT 1`).Scan(&sequence, &previous); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(`INSERT INTO audit_events(sequence,event_id,encoding,envelope,event_hash) VALUES(?,?,'contract-v1',?,?)`, sequence+1, "EVT-00000000000000000000000000000000", []byte(`{"partial":true}`), digestBytes([]byte(`{"partial":true}`))); err != nil {
		t.Fatal(err)
	}
	bundle := stagedBackup(t, source, sourceActor, w.ID)
	var manifest BackupManifest
	manifestRaw, snapshotRaw := unzipPackage(t, bundle.Data)
	if err = json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.AuditTailSequence != before.TailSequence || manifest.AuditTailHash != before.TailHash {
		t.Fatalf("backup captured a partial write: %+v", manifest)
	}
	if bytes.Contains(snapshotRaw, []byte(`partial`)) {
		t.Fatal("uncommitted bytes leaked into the snapshot")
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreRejectsInvalidInputAndForeignActor(t *testing.T) {
	ctx := context.Background()
	source, w, _, _, _, sourceActor := actorProtocolFixture(t)
	bundle := stagedBackup(t, source, sourceActor, w.ID)
	receiver, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	receiverActor, _ := receiver.LocalActor(ctx)
	if _, err = receiver.StageRestore(ctx, "", bytes.NewReader(bundle.Data), int64(len(bundle.Data))); !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("empty actor accepted: %v", err)
	}
	if _, err = receiver.StageRestore(ctx, receiverActor, bytes.NewReader(bundle.Data), MaxRestorePackageBytes+1); !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("oversized report accepted: %v", err)
	}
	inspection := stageInto(t, receiver, receiverActor, bundle)
	if _, err = receiver.RestoreStatus(ctx, "ACT-00000000000000000000000000000000", inspection.RestoreID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign status: %v", err)
	}
	if _, err = receiver.ConfirmRestore(ctx, "ACT-00000000000000000000000000000000", inspection.RestoreID, inspection.ManifestDigest); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign confirmation: %v", err)
	}
	if _, err = receiver.ConfirmRestore(ctx, receiverActor, inspection.RestoreID, "wrong"); !errors.Is(err, ErrRestoreMismatch) {
		t.Fatalf("manifest mismatch: %v", err)
	}
}

func TestRestoreRejectsOversizedUploadAndManifest(t *testing.T) {
	ctx := context.Background()
	receiver, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	receiverActor, err := receiver.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = receiver.StageRestore(ctx, receiverActor, bytes.NewReader([]byte("x")), MaxRestorePackageBytes+1); !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("declared oversized upload accepted: %v", err)
	}
	data := zipPackage(t, map[string][]byte{
		"manifest.json":    bytes.Repeat([]byte("x"), maxManifestBytes+1),
		"workspace.sqlite": []byte("x"),
	})
	if _, err = receiver.StageRestore(ctx, receiverActor, bytes.NewReader(data), int64(len(data))); !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("oversized manifest accepted: %v", err)
	}
	entries, err := os.ReadDir(receiver.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "restore-") {
			t.Fatalf("failed stage left %s behind", entry.Name())
		}
	}
}

func unzipPackage(t *testing.T, data []byte) ([]byte, []byte) {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var manifestRaw, snapshotRaw []byte
	for _, file := range reader.File {
		raw, err := readZipFile(file, MaxRestorePackageBytes)
		if err != nil {
			t.Fatal(err)
		}
		switch file.Name {
		case "manifest.json":
			manifestRaw = raw
		case "workspace.sqlite":
			snapshotRaw = raw
		}
	}
	if len(manifestRaw) == 0 || len(snapshotRaw) == 0 {
		t.Fatal("package is missing expected entries")
	}
	return manifestRaw, snapshotRaw
}

func zipPackage(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, data := range entries {
		if err := addZipFile(writer, name, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func zipPackageDuplicates(t *testing.T, manifestRaw, snapshotRaw []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, entry := range []struct {
		name string
		data []byte
	}{{"manifest.json", manifestRaw}, {"workspace.sqlite", snapshotRaw}, {"workspace.sqlite", snapshotRaw}} {
		if err := addZipFile(writer, entry.name, entry.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
