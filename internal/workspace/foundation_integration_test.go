package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceCatalogDuplicateNamesAndUnavailableAfterRestart(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.Create(ctx, "owner", "first", "../same name")
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Create(ctx, "owner", "second", "../same name")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID {
		t.Fatal("distinct requests with duplicate names returned the same workspace")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, first.ID, "workspace.sqlite")); err != nil {
		t.Fatal(err)
	}
	store, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	items, err := store.List(ctx, "owner")
	if err != nil {
		t.Fatal(err)
	}
	states := make(map[string]string)
	for _, item := range items {
		states[item.ID] = item.State
		if item.Name != "../same name" {
			t.Fatalf("name changed: %q", item.Name)
		}
	}
	if len(items) != 2 || states[first.ID] != "unavailable" || states[second.ID] != "active" {
		t.Fatalf("workspace states = %v", states)
	}
	if _, err := store.Get(ctx, "owner", first.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("missing workspace: %v", err)
	}
	if _, err := store.Get(ctx, "owner", second.ID); err != nil {
		t.Fatalf("intact workspace: %v", err)
	}
	other, err := store.List(ctx, "other")
	if err != nil || len(other) != 0 {
		t.Fatalf("other actor list = %+v, %v", other, err)
	}
}

func TestReconcileDoesNotAttachOrOverwriteUnrelatedDirectory(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	id := "WSP-00000000000000000000000000000002"
	if _, err := store.db.Exec(`INSERT INTO workspace_catalog(id,name,actor,operation_id,request_key,state) VALUES(?,?,?,?,?,'pending')`, id, "Pending", "owner", "expected-operation", "key"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, id)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "operation")
	if err := os.WriteFile(marker, []byte("different-operation"), 0600); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dir, "keep")
	if err := os.WriteFile(keep, []byte("original data"), 0600); err != nil {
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
	if err := store.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ctx, "owner", id); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unrelated directory attached: %v", err)
	}
	for path, want := range map[string]string{marker: "different-operation", keep: "original data"} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s changed: %q, %v", path, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "workspace.sqlite")); !os.IsNotExist(err) {
		t.Fatalf("unexpected workspace database: %v", err)
	}
}
