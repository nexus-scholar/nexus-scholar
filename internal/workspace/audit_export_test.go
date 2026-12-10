package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditExportChainScopeAndIsolation(t *testing.T) {
	ctx := context.Background()
	s, w, d := storageProtocolFixture(t)
	p, err := s.CreatePreview(ctx, "owner", w.ID, d.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmDraft(ctx, "owner", w.ID, d.ID, "confirm", p.ID, p.Fingerprint, p.RequiredAcknowledgments); err != nil {
		t.Fatal(err)
	}
	db, err := openDB(filepath.Join(s.root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`UPDATE protocol_versions SET protocol='corrupt'`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.VerifyAudit(ctx, "owner", w.ID); err == nil {
		t.Fatal("full verification accepted corrupt protocol")
	}
	bundle, err := s.ExportAudit(ctx, "owner", w.ID)
	if err != nil || bundle.Manifest.Scope != "event_chain" || bundle.Manifest.Label != "Event chain checked" || len(bundle.Events) != 3 {
		t.Fatalf("chain export: %+v %v", bundle.Manifest, err)
	}
	for _, event := range bundle.Events {
		sum := sha256.Sum256(event.Envelope)
		if hex.EncodeToString(sum[:]) != event.Hash {
			t.Fatal("exported bytes do not match hash")
		}
	}
	if bundle.Manifest.FirstHash != bundle.Events[0].Hash || bundle.Manifest.TailHash != bundle.Events[2].Hash {
		t.Fatal("manifest hashes do not match events")
	}
	if _, err = s.ExportAudit(ctx, "intruder", w.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-owner export: %v", err)
	}
	if _, err = s.AuditHistory(ctx, "owner", w.ID, 0, 100); err != nil {
		t.Fatalf("history unavailable: %v", err)
	}
	if _, err = db.Exec(`DELETE FROM audit_events WHERE sequence=2`); err != nil {
		t.Fatal(err)
	}
	var integrity *AuditIntegrityError
	if _, err = s.ExportAudit(ctx, "owner", w.ID); !errors.As(err, &integrity) {
		t.Fatalf("gap accepted: %v", err)
	}
}

func TestAuditExportSerializedSizeBound(t *testing.T) {
	ctx := context.Background()
	s, w, _ := storageProtocolFixture(t)
	db, err := openDB(filepath.Join(s.root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var sequence int64
	var raw []byte
	if err = db.QueryRow(`SELECT sequence,envelope FROM audit_events ORDER BY sequence DESC LIMIT 1`).Scan(&sequence, &raw); err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err = decoder.Decode(&fields); err != nil {
		t.Fatal(err)
	}
	fields["payload"] = strings.Repeat("x", 6<<20)
	raw, err = canonicalCreationJSON(fields)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE audit_events SET envelope=?,event_hash=? WHERE sequence=?`, raw, digest(raw), sequence); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ExportAudit(ctx, "owner", w.ID); !errors.Is(err, ErrAuditExportTooLarge) {
		t.Fatalf("base64-expanded export should exceed limit: %v", err)
	}
}

func TestAuditExportSizeBound(t *testing.T) {
	ctx := context.Background()
	s, w, _ := storageProtocolFixture(t)
	db, err := openDB(filepath.Join(s.root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`UPDATE audit_events SET envelope=zeroblob(?) WHERE sequence=1`, MaxAuditExportBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ExportAudit(ctx, "owner", w.ID); !errors.Is(err, ErrAuditExportTooLarge) {
		t.Fatalf("oversized export: %v", err)
	}
}
