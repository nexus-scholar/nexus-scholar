package workspace

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
)

func actorProtocolFixture(t *testing.T) (*Store, Workspace, Draft, Draft, Confirmation, string) {
	t.Helper()
	ctx := context.Background()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w, err := store.Create(ctx, actor, "workspace", "Restorable")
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
	d, err := store.CreateDraft(ctx, actor, w.ID, "draft", "PRISMA_SLR", "1", snapshot)
	if err != nil {
		t.Fatal(err)
	}
	p, err := store.CreatePreview(ctx, actor, w.ID, d.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	confirmation, err := store.ConfirmDraft(ctx, actor, w.ID, d.ID, "confirm", p.ID, p.Fingerprint, p.RequiredAcknowledgments)
	if err != nil {
		t.Fatal(err)
	}
	d2, err := store.CreateDraft(ctx, actor, w.ID, "draft-two", "PRISMA_SLR", "1", snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return store, w, d, d2, confirmation, actor
}

func TestBackupRestorePreservesIdentityAndAppendsOneRecoveryEvent(t *testing.T) {
	ctx := context.Background()
	source, w, _, second, approval, sourceActor := actorProtocolFixture(t)
	if approval.ReviewID == "" {
		t.Fatal("missing approval review")
	}
	sourceTail := 0
	{
		verification, err := source.VerifyAudit(ctx, sourceActor, w.ID)
		if err != nil {
			t.Fatal(err)
		}
		sourceTail = int(verification.TailSequence)
	}
	bundle, err := source.Backup(ctx, sourceActor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Name == "" || len(bundle.Data) == 0 {
		t.Fatal("empty backup")
	}
	assertPackageContents(t, bundle.Data, w.ID)
	sourceProtocol, err := source.GetProtocol(ctx, sourceActor, w.ID, approval.ReviewID)
	if err != nil {
		t.Fatal(err)
	}

	receiver, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	receiverActor, err := receiver.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if receiverActor == sourceActor {
		t.Fatal("separate stores shared an actor")
	}
	items, err := receiver.List(ctx, receiverActor)
	if err != nil || len(items) != 0 {
		t.Fatalf("receiver catalog not empty: %+v %v", items, err)
	}
	inspection, err := receiver.StageRestore(ctx, receiverActor, bytes.NewReader(bundle.Data), int64(len(bundle.Data)))
	if err != nil {
		t.Fatal(err)
	}
	if inspection.WorkspaceID != w.ID || inspection.CreatedByActor != sourceActor || inspection.PreviousOwner != sourceActor || inspection.Recovery || inspection.ManifestDigest == "" || inspection.SnapshotDigest == "" {
		t.Fatalf("inspection: %+v", inspection)
	}
	if items, err = receiver.List(ctx, receiverActor); err != nil || len(items) != 0 {
		t.Fatalf("staged restore leaked into catalog: %+v %v", items, err)
	}
	status, err := receiver.ConfirmRestore(ctx, receiverActor, inspection.RestoreID, inspection.ManifestDigest)
	if err != nil {
		t.Fatal(err)
	}
	if status.State != restoreStatePublished || status.GrantedTo != receiverActor || status.RecoveryEventID == "" || status.Workspace.State != "active" {
		t.Fatalf("status: %+v", status)
	}
	if _, err = receiver.Get(ctx, receiverActor, w.ID); err != nil {
		t.Fatal(err)
	}
	restored, err := receiver.GetProtocol(ctx, receiverActor, w.ID, approval.ReviewID)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restored.CanonicalBytes, sourceProtocol.CanonicalBytes) || restored.Fingerprint != sourceProtocol.Fingerprint || !reflect.DeepEqual(restored.Confirmation, sourceProtocol.Confirmation) {
		t.Fatal("restored protocol differs from source")
	}
	history, err := receiver.AuditHistory(ctx, receiverActor, w.ID, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	recovery := 0
	for _, event := range history.Events {
		if event.Parsed["action"] == "ownership_recovered" {
			recovery++
			payload, _ := event.Parsed["payload"].(map[string]any)
			if payload["prior_owner"] != sourceActor || payload["recipient_actor"] != receiverActor || payload["manifest_digest"] != inspection.ManifestDigest || payload["restore_operation_id"] != inspection.RestoreID || event.Parsed["operation_id"] != inspection.RestoreID {
				t.Fatalf("recovery payload: %+v", event.Parsed)
			}
		}
	}
	if recovery != 1 || len(history.Events) != sourceTail+1 {
		t.Fatalf("recovery events=%d total=%d source tail=%d", recovery, len(history.Events), sourceTail)
	}
	replayed, err := receiver.ConfirmRestore(ctx, receiverActor, inspection.RestoreID, inspection.ManifestDigest)
	if err != nil || replayed.RecoveryEventID != status.RecoveryEventID {
		t.Fatalf("replay: %+v %v", replayed, err)
	}
	history, err = receiver.AuditHistory(ctx, receiverActor, w.ID, 0, 100)
	if err != nil || countRecovery(history) != 1 {
		t.Fatalf("replay appended event: %v", err)
	}
	if _, err = receiver.StageRestore(ctx, receiverActor, bytes.NewReader(bundle.Data), int64(len(bundle.Data))); !errors.Is(err, ErrActiveWorkspace) {
		t.Fatalf("second restore accepted: %v", err)
	}
	if err = receiver.Close(); err != nil {
		t.Fatal(err)
	}
	receiver, err = Open(receiver.root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = receiver.Close() })
	receiverActor, err = receiver.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = receiver.Get(ctx, receiverActor, w.ID); err != nil {
		t.Fatalf("reopen after restart: %v", err)
	}
	saved, err := receiver.SaveDraft(ctx, receiverActor, w.ID, second.ID, "edit-after-restore", second.Revision, second.TemplateID, second.TemplateVersion, second.Snapshot)
	if err != nil || saved.Revision != second.Revision+1 {
		t.Fatalf("save after restore: %+v %v", saved, err)
	}
	original, err := source.GetDraftView(ctx, sourceActor, w.ID, second.ID)
	if err != nil || original.Revision != second.Revision {
		t.Fatalf("source changed: %+v %v", original, err)
	}
}

func countRecovery(page AuditPage) int {
	count := 0
	for _, event := range page.Events {
		if event.Parsed["action"] == "ownership_recovered" {
			count++
		}
	}
	return count
}

func assertPackageContents(t *testing.T, data []byte, workspaceID string) {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, file := range reader.File {
		seen[file.Name] = true
	}
	if len(seen) != 2 || !seen["manifest.json"] || !seen["workspace.sqlite"] {
		t.Fatalf("package entries: %+v", seen)
	}
	manifestRaw, err := readZipFile(reader.File[0], maxManifestBytes)
	if err != nil {
		t.Fatal(err)
	}
	var manifest BackupManifest
	if err = json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.WorkspaceID != workspaceID || manifest.Format != BackupFormat || manifest.FormatVersion != BackupFormatVersion || len(manifest.Files) != 1 {
		t.Fatalf("manifest: %+v", manifest)
	}
	for _, excluded := range manifest.Excludes {
		if excluded == "device catalog" {
			return
		}
	}
	t.Fatalf("manifest does not disclose excluded device data: %+v", manifest.Excludes)
}
