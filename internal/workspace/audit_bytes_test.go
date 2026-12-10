package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCreationEventStoredBytesHash(t *testing.T) {
	root := t.TempDir()
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	w, err := store.Create(context.Background(), "actor", "key", "Research")
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(filepath.Join(root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var raw []byte
	var digest string
	if err := db.QueryRow(`SELECT envelope,event_hash FROM audit_events WHERE sequence=1`).Scan(&raw, &digest); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != digest {
		t.Fatalf("stored digest = %s; SHA-256 of stored bytes = %s", digest, got)
	}
}

func TestMismatchedWorkspaceDatabaseIsPreserved(t *testing.T) {
	root := t.TempDir()
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	first, err := store.Create(ctx, "actor", "first", "First")
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Create(ctx, "actor", "second", "Second")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, first.ID, "workspace.sqlite")
	other, err := os.ReadFile(filepath.Join(root, second.ID, "workspace.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, other, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ctx, "actor", first.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("mismatched database: %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(other) {
		t.Fatal("mismatched database was modified")
	}
}
