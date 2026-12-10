package workspace

import (
	"context"
	"testing"
)

func TestLocalActorSurvivesReopen(t *testing.T) {
	root := t.TempDir()
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.LocalActor(context.Background())
	if err != nil || first == "" {
		t.Fatalf("first actor %q: %v", first, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	second, err := store.LocalActor(context.Background())
	if err != nil || first != second {
		t.Fatalf("reopened actor %q, want %q: %v", second, first, err)
	}
}
