package feature_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/workspace"
)

func TestResearchDraftRetryComparisonAndV2Receipts(t *testing.T) {
	root := t.TempDir()
	store, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	w, err := store.Create(context.Background(), actor, "workspace", "Research")
	if err != nil {
		t.Fatal(err)
	}
	h := startResearchHTTP(t, store, actor)
	h.login(t)
	headers := map[string]string{"Origin": h.server.URL, "X-XSRF-TOKEN": h.csrf(t), "Content-Type": "application/json", "Idempotency-Key": "create"}
	path := "/api/v1/research/workspaces/" + w.ID + "/drafts"
	snapshot := `{ "intent": {"title":"First","research_questions":[{"row_id":"a","text":"A"},{"row_id":"b","text":"B"}]}, "field_origins": {} }`
	input := `{"template_id":"PRISMA_SLR","template_version":"1","snapshot":` + snapshot + `}`
	status, original := h.request(t, http.MethodPost, path, input, headers)
	if status != 201 {
		t.Fatalf("create: %d %s", status, original)
	}
	var draft workspace.Draft
	if err := json.Unmarshal(original, &draft); err != nil {
		t.Fatal(err)
	}
	p := filepath.ToSlash(filepath.Join(root, w.ID, "workspace.sqlite"))
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var saved []byte
	var hash, storedDigest string
	if err := db.QueryRow(`SELECT r.snapshot,r.digest,q.request_hash FROM draft_revisions r JOIN draft_requests q ON q.draft_id=r.draft_id AND q.revision=r.revision WHERE q.request_key='create'`).Scan(&saved, &storedDigest, &hash); err != nil {
		t.Fatal(err)
	}
	legacy, _ := json.Marshal(struct {
		DraftID         string `json:"draft_id"`
		Expected        int    `json:"expected"`
		TemplateID      string `json:"template_id"`
		TemplateVersion string `json:"template_version"`
		Snapshot        []byte `json:"snapshot"`
	}{"", 0, "PRISMA_SLR", "1", []byte(snapshot)})
	sum := sha256.Sum256(legacy)
	if !strings.HasPrefix(hash, "v3:") || string(saved) != snapshot || storedDigest != draft.Digest {
		t.Fatal("new receipt or original snapshot bytes changed")
	}
	checkNew := func(body string, want int) {
		t.Helper()
		status, got := h.request(t, http.MethodPost, path, body, headers)
		if status != want {
			t.Fatalf("create envelope: got %d %s, want %d", status, got, want)
		}
	}
	checkNew(strings.Replace(input, `"template_id":`, `"expected_revision":null,"template_id":`, 1), 409)
	checkNew(strings.Replace(input, `"template_id":`, `"expected_revision":0,"template_id":`, 1), 409)
	checkNew(strings.Replace(input, `"template_id":`, `"expected_revision":1,"template_id":`, 1), 409)
	check := func(method, target, body string, want int, expected []byte) {
		t.Helper()
		status, got := h.request(t, method, target, body, headers)
		if status != want || (expected != nil && string(got) != string(expected)) {
			t.Fatalf("%s: got %d %s, want %d %s", method, status, got, want, expected)
		}
	}
	check("POST", path, input, 201, original)
	equivalent := `{"snapshot":{"field_origins":{},"intent":{"research_questions":[{"text":"A","row_id":"a"},{"text":"B","row_id":"b"}],"title":"First"}},"template_version":"1","template_id":"PRISMA_SLR"}`
	check("POST", path, equivalent, 201, original)
	// Seed the historical v2 hash explicitly so this remains a compatibility test.
	if _, err := db.Exec(`UPDATE draft_requests SET request_hash=? WHERE request_key='create'`, fmt.Sprintf("%x", sum)); err != nil {
		t.Fatal(err)
	}
	check("POST", path, input, 201, original)
	check("POST", path, equivalent, 201, original)
	for _, changed := range []string{
		`{"template_id":"PRISMA_SLR","template_version":"1","snapshot":{"intent":{"title":"First","research_questions":[{"row_id":"b","text":"B"},{"row_id":"a","text":"A"}]},"field_origins":{}}}`,
		`{"template_id":"PRISMA_SLR","template_version":"1","snapshot":{"intent":{"title":null,"research_questions":[{"row_id":"a","text":"A"},{"row_id":"b","text":"B"}]},"field_origins":{}}}`,
	} {
		check("POST", path, changed, 409, nil)
	}
	check("POST", path, `{"template_id":"PRISMA_SLR","template_version":"1","snapshot":{"intent":{"title":"First","title":"First","research_questions":[{"row_id":"a","text":"A"},{"row_id":"b","text":"B"}]},"field_origins":{}}}`, 400, nil)
	headers["Idempotency-Key"] = "save"
	target := path + "/" + draft.ID
	save := `{"expected_revision":1,"template_id":"PRISMA_SLR","template_version":"1","snapshot":{"intent":{"title":"Second"},"field_origins":{}}}`
	status, savedResponse := h.request(t, "PATCH", target, save, headers)
	if status != 200 {
		t.Fatalf("save: %d %s", status, savedResponse)
	}
	check("PATCH", target, `{"snapshot":{"field_origins":{},"intent":{"title":"Second"}},"template_version":"1","template_id":"PRISMA_SLR","expected_revision":1}`, 200, savedResponse)
	check("PATCH", target, strings.Replace(save, `"expected_revision":1`, `"expected_revision":2`, 1), 409, nil)
	var revisions, events, receipts int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM draft_revisions),(SELECT count(*) FROM audit_events),(SELECT count(*) FROM draft_requests)`).Scan(&revisions, &events, &receipts); err != nil {
		t.Fatal(err)
	}
	if revisions != 2 || events != 3 || receipts != 2 {
		t.Fatalf("unexpected writes: %d %d %d", revisions, events, receipts)
	}
	var after []byte
	var afterDigest string
	if err := db.QueryRow(`SELECT snapshot,digest FROM draft_revisions WHERE draft_id=? AND revision=1`, draft.ID).Scan(&after, &afterDigest); err != nil || string(after) != snapshot || afterDigest != storedDigest {
		t.Fatalf("snapshot changed: %q %s %v", after, afterDigest, err)
	}
}

func TestResearchDraftCreateExpectedPresence(t *testing.T) {
	store, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w, err := store.Create(ctx, actor, "workspace", "Research")
	if err != nil {
		t.Fatal(err)
	}
	h := startResearchHTTP(t, store, actor)
	h.login(t)
	headers := map[string]string{"Origin": h.server.URL, "X-XSRF-TOKEN": h.csrf(t), "Content-Type": "application/json"}
	path := "/api/v1/research/workspaces/" + w.ID + "/drafts"
	fields := []string{"", `"expected_revision":null,`, `"expected_revision":0,`, `"expected_revision":1,`}
	for i, initial := range fields {
		headers["Idempotency-Key"] = fmt.Sprintf("presence-%d", i)
		first := `{` + initial + `"template_id":"PRISMA_SLR","template_version":"1","snapshot":{"intent":{},"field_origins":{}}}`
		if status, response := h.request(t, "POST", path, first, headers); status != 201 {
			t.Fatalf("initial %q: %d %s", initial, status, response)
		}
		for j, field := range fields {
			body := `{` + field + `"template_id":"PRISMA_SLR","template_version":"1","snapshot":{"intent":{},"field_origins":{}}}`
			status, response := h.request(t, "POST", path, body, headers)
			want := 409
			if i == j {
				want = 201
			}
			if status != want {
				t.Fatalf("initial %q retry %q: got %d %s want %d", initial, field, status, response, want)
			}
		}
	}
	for i, titles := range [][2]string{{"", `"title":""`}, {`"title":""`, ""}} {
		headers["Idempotency-Key"] = fmt.Sprintf("snapshot-presence-%d", i)
		makeBody := func(title string) string {
			return `{"template_id":"PRISMA_SLR","template_version":"1","snapshot":{"intent":{` + title + `},"field_origins":{}}}`
		}
		if status, response := h.request(t, "POST", path, makeBody(titles[0]), headers); status != 201 {
			t.Fatalf("initial field presence: %d %s", status, response)
		}
		if status, response := h.request(t, "POST", path, makeBody(titles[1]), headers); status != 409 {
			t.Fatalf("changed field presence: %d %s", status, response)
		}
	}
}
