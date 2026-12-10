package feature_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"app/internal/workspace"
)

func TestResearchDraftHTTP(t *testing.T) {
	ctx := context.Background()
	store, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w, err := store.Create(ctx, actor, "workspace", "Research")
	if err != nil {
		t.Fatal(err)
	}
	h := startResearchHTTP(t, store, actor)
	path := "/api/v1/research/workspaces/" + w.ID + "/drafts"
	if status, body := h.request(t, http.MethodGet, path, "", nil); status != 401 {
		t.Fatalf("unauthenticated: %d %s", status, body)
	}
	h.login(t)
	headers := map[string]string{"Origin": h.server.URL, "X-XSRF-TOKEN": h.csrf(t), "Content-Type": "application/json", "Idempotency-Key": "create"}
	for _, invalid := range []string{
		`{"template_id":"PRISMA_SLR","template_id":"PRISMA_SLR","template_version":"1","snapshot":{"intent":{},"field_origins":{}}}`,
		`{"template_id":"PRISMA_SLR","template_version":"1","snapshot":{"intent":{},"field_origins":{}},"extra":true}`,
		`{"template_id":"PRISMA_SLR","template_version":"1","snapshot":{"intent":{},"field_origins":{}}} {}`,
		`[]`,
	} {
		if status, body := h.request(t, http.MethodPost, path, invalid, headers); status != 400 {
			t.Fatalf("invalid envelope: %d %s", status, body)
		}
	}
	input := `{"template_id":"PRISMA_SLR","template_version":"1","snapshot":{"intent":{"title":"First"},"field_origins":{"title":"researcher"}}}`
	status, body := h.request(t, http.MethodPost, path, input, headers)
	if status != 201 {
		t.Fatalf("create: %d %s", status, body)
	}
	var draft workspace.Draft
	if err := json.Unmarshal(body, &draft); err != nil || draft.ID == "" || draft.Revision != 1 {
		t.Fatalf("created draft: %s (%v)", body, err)
	}
	if status, body = h.request(t, http.MethodPost, path, `{"template_id":"PRISMA_SLR","template_version":"1","snapshot":null}`, headers); status != 409 {
		t.Fatalf("reused key with invalid snapshot: %d %s", status, body)
	}
	draftPath := path + "/" + draft.ID
	if status, body = h.request(t, http.MethodGet, draftPath, "", nil); status != 200 {
		t.Fatalf("read: %d %s", status, body)
	}
	if status, body = h.request(t, http.MethodGet, path, "", nil); status != 200 {
		t.Fatalf("list: %d %s", status, body)
	}
	headers["Idempotency-Key"] = "save"
	save := `{"expected_revision":1,"template_id":"PRISMA_SLR","template_version":"1","snapshot":{"intent":{"title":"Second"},"field_origins":{"title":"researcher"}}}`
	if status, body = h.request(t, http.MethodPatch, draftPath, save, headers); status != 200 {
		t.Fatalf("save: %d %s", status, body)
	}
	headers["Idempotency-Key"] = "stale"
	if status, body = h.request(t, http.MethodPatch, draftPath, save, headers); status != 409 {
		t.Fatalf("stale: %d %s", status, body)
	}
	var conflict struct {
		Detail struct {
			Code     string `json:"code"`
			Revision int    `json:"current_revision"`
			Reload   string `json:"reload_path"`
		} `json:"detail"`
	}
	if err := json.Unmarshal(body, &conflict); err != nil || conflict.Detail.Code != "STALE_DRAFT" || conflict.Detail.Revision != 2 || conflict.Detail.Reload != draftPath {
		t.Fatalf("stale body: %s (%v)", body, err)
	}
	otherPath := fmt.Sprintf("/api/v1/research/workspaces/%s/drafts/%s", "WSP-missing", draft.ID)
	if status, body = h.request(t, http.MethodGet, otherPath, "", nil); status != 404 {
		t.Fatalf("inaccessible workspace: %d %s", status, body)
	}
	if status, body = h.request(t, http.MethodPost, "/api/v1/research/workspaces/WSP-missing/drafts", `{"template_id":"PRISMA_SLR","template_version":"1","snapshot":null}`, headers); status != 404 {
		t.Fatalf("inaccessible workspace with invalid snapshot: %d %s", status, body)
	}
	headers["Idempotency-Key"] = "bad"
	if status, body = h.request(t, http.MethodPost, path, `{"template_id":"PRISMA_SLR","template_version":"1","snapshot":null}`, headers); status != 422 {
		t.Fatalf("invalid snapshot: %d %s", status, body)
	}
}
