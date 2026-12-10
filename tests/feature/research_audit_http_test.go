package feature_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"

	"app/internal/workspace"
)

func TestResearchAuditHTTP(t *testing.T) {
	root := t.TempDir()
	store, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w, err := store.Create(ctx, actor, "create", "Audit")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.CreateDraft(ctx, actor, w.ID, "draft", "PRISMA_SLR", "1", json.RawMessage(`{"intent":{"title":"Private","research_questions":[]},"field_origins":{}}`)); err != nil {
		t.Fatal(err)
	}
	other, err := store.Create(ctx, "another-actor", "create", "Private")
	if err != nil {
		t.Fatal(err)
	}
	h := startResearchHTTP(t, store, actor)
	path := "/api/v1/research/workspaces/" + w.ID + "/audit"
	if status, body := h.request(t, "GET", path, "", nil); status != 401 {
		t.Fatalf("guest: %d %s", status, body)
	}
	h.login(t)
	headers := map[string]string{"Origin": h.server.URL, "X-XSRF-TOKEN": h.csrf(t)}
	if status, body := h.request(t, "GET", "/api/v1/research/workspaces/"+other.ID+"/audit", "", nil); status != 404 {
		t.Fatalf("cross workspace: %d %s", status, body)
	}
	if status, body := h.request(t, "POST", "/api/v1/research/workspaces/"+other.ID+"/audit/verifications", "", headers); status != 404 {
		t.Fatalf("cross workspace verification: %d %s", status, body)
	}
	if status, body := h.request(t, "GET", path+"?limit=101", "", nil); status != 422 {
		t.Fatalf("invalid page: %d %s", status, body)
	}
	status, body := h.request(t, "GET", path+"?after=0&limit=1", "", nil)
	var page struct {
		Events []struct {
			Envelope map[string]any `json:"envelope"`
		} `json:"events"`
		NextCursor *int64 `json:"next_cursor"`
	}
	if status != 200 || json.Unmarshal(body, &page) != nil || len(page.Events) != 1 || page.Events[0].Envelope["workspace_id"] != w.ID || page.NextCursor == nil || *page.NextCursor != 1 {
		t.Fatalf("first page: %d %s", status, body)
	}
	status, body = h.request(t, "GET", path+"?after=1&limit=1", "", nil)
	if status != 200 || json.Unmarshal(body, &page) != nil || len(page.Events) != 1 || page.NextCursor != nil {
		t.Fatalf("second page: %d %s", status, body)
	}
	verify := func(want string) {
		t.Helper()
		status, body := h.request(t, "POST", path+"/verifications", "", headers)
		var result map[string]any
		if status != 200 || json.Unmarshal(body, &result) != nil || result["status"] != want || result["checkpoint_status"] != "not_available" || result["checkpoint_limitation"] == "" {
			t.Fatalf("verify: %d %s", status, body)
		}
		if want == "failed" && result["failure"] == nil {
			t.Fatalf("missing failure: %s", body)
		}
	}
	verify("verified")
	db, err := sql.Open("sqlite", filepath.Join(root, w.ID, "workspace.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE audit_events SET envelope='not JSON' WHERE sequence=1`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO audit_events(sequence,event_id,encoding,envelope,event_hash) VALUES(-1,'invalid-sequence','contract-v1','{}','invalid')`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	verify("failed")
	status, body = h.request(t, "GET", path, "", nil)
	var corrupt struct {
		NonpositiveSequenceCount int64 `json:"nonpositive_sequence_count"`
		Events                   []struct {
			Envelope any    `json:"envelope"`
			Base64   string `json:"envelope_base64"`
		} `json:"events"`
	}
	if status != 200 || json.Unmarshal(body, &corrupt) != nil || corrupt.NonpositiveSequenceCount != 1 || len(corrupt.Events) != 2 || corrupt.Events[0].Envelope != nil || corrupt.Events[0].Base64 != "bm90IEpTT04=" {
		t.Fatalf("corrupt history: %d %s", status, body)
	}
}
