package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCurrentWorkspaceAndDraftReadsWithWriteReservation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	w, err := store.Create(ctx, "owner", "workspace", "Workspace")
	if err != nil {
		t.Fatal(err)
	}
	draft, err := store.CreateDraft(ctx, "owner", w.ID, "draft", "PRISMA_SLR", "1", json.RawMessage(`{"intent":{},"field_origins":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(filepath.Join(root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE workspace_metadata SET name=name WHERE 0`); err != nil {
		t.Fatal(err)
	}
	readCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if _, err := store.Get(readCtx, "owner", w.ID); err != nil {
		t.Fatalf("read workspace with reserved writer: %v", err)
	}
	if _, err := store.ListDrafts(readCtx, "owner", w.ID); err != nil {
		t.Fatalf("list drafts with reserved writer: %v", err)
	}
	if _, err := store.GetDraft(readCtx, "owner", w.ID, draft.ID); err != nil {
		t.Fatalf("read draft with reserved writer: %v", err)
	}
}

func TestDraftMigrationPreservesFoundationWorkspace(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	const id = "WSP-00000000000000000000000000000001"
	const actor, op, name, eventID = "ACT-original", "OP-original", "Foundation", "EVT-original"
	if _, err := store.db.Exec(`INSERT INTO workspace_catalog(id,name,actor,operation_id,request_key,state) VALUES(?,?,?,?,?,'active')`, id, name, actor, op, "original"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, id)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "operation"), []byte(op), 0600); err != nil {
		t.Fatal(err)
	}
	db, err := openDB(filepath.Join(dir, "workspace.sqlite"), false)
	if err != nil {
		t.Fatal(err)
	}
	const foundationSchema = `
CREATE TABLE workspace_metadata (id TEXT PRIMARY KEY, name TEXT NOT NULL, owner TEXT NOT NULL, operation_id TEXT NOT NULL UNIQUE);
CREATE TABLE audit_events (sequence INTEGER PRIMARY KEY, event_id TEXT NOT NULL UNIQUE, encoding TEXT NOT NULL, envelope BLOB NOT NULL, event_hash TEXT NOT NULL);
CREATE TABLE creation_receipt(workspace_id TEXT PRIMARY KEY, name TEXT NOT NULL, actor_id TEXT NOT NULL, operation_id TEXT NOT NULL UNIQUE, event_id TEXT NOT NULL UNIQUE, event_hash TEXT NOT NULL, FOREIGN KEY(event_id) REFERENCES audit_events(event_id));
PRAGMA user_version=1;`
	if _, err := db.Exec(foundationSchema); err != nil {
		t.Fatal(err)
	}
	raw, err := canonicalCreationJSON(map[string]any{
		"action": "created", "actor_id": actor, "actor_kind": "local", "event_id": eventID,
		"object_id": id, "object_kind": "workspace", "operation_id": op,
		"payload": map[string]any{"name": name}, "payload_version": 1,
		"previous_hash": strings.Repeat("0", 64), "sequence": 1,
		"timestamp": "2026-12-10T12:00:00Z", "workspace_id": id,
	})
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(raw)
	digest := hex.EncodeToString(hash[:])
	if _, err := db.Exec(`INSERT INTO workspace_metadata VALUES(?,?,?,?)`, id, name, actor, op); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO audit_events VALUES(1,?,'contract-v1',?,?)`, eventID, raw, digest); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO creation_receipt VALUES(?,?,?,?,?,?)`, id, name, actor, op, eventID, digest); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	const openers = 8
	start := make(chan struct{})
	results := make(chan error, openers)
	var ready sync.WaitGroup
	ready.Add(openers)
	for range openers {
		go func() {
			ready.Done()
			<-start
			opened, err := store.Get(ctx, actor, id)
			if err == nil && opened.ID != id {
				err = fmt.Errorf("unexpected workspace ID %q", opened.ID)
			}
			results <- err
		}()
	}
	ready.Wait()
	close(start)
	for range openers {
		if err := <-results; err != nil {
			t.Errorf("concurrent foundation workspace open: %v", err)
		}
	}
	if t.Failed() {
		t.FailNow()
	}
	if _, err := store.ListDrafts(ctx, actor, id); err != nil {
		t.Fatalf("migrate drafts: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if opened, err := store.Get(ctx, actor, id); err != nil || opened.ID != id {
		t.Fatalf("reopen migrated workspace: %+v %v", opened, err)
	}
	db, err = openDB(filepath.Join(dir, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version int
	var savedRaw []byte
	var savedID, savedName, savedActor, savedOp, savedEvent, savedHash string
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version <= 1 {
		t.Fatalf("workspace schema version %d: %v", version, err)
	}
	if err := db.QueryRow(`SELECT envelope FROM audit_events WHERE sequence=1`).Scan(&savedRaw); err != nil || !bytes.Equal(raw, savedRaw) {
		t.Fatalf("creation bytes changed: %v", err)
	}
	if err := db.QueryRow(`SELECT workspace_id,name,actor_id,operation_id,event_id,event_hash FROM creation_receipt`).Scan(&savedID, &savedName, &savedActor, &savedOp, &savedEvent, &savedHash); err != nil {
		t.Fatal(err)
	}
	if savedID != id || savedName != name || savedActor != actor || savedOp != op || savedEvent != eventID || savedHash != digest {
		t.Fatal("creation receipt changed")
	}
}
