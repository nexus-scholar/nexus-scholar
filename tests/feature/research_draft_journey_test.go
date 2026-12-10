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
	"reflect"
	"strings"
	"testing"

	"app/internal/workspace"
	_ "modernc.org/sqlite"
)

func TestResearchDraftJourney(t *testing.T) {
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
	h := startResearchHTTP(t, store, actor)
	h.login(t)
	const base = "/api/v1/research/workspaces"
	headers := map[string]string{"Origin": h.server.URL, "X-XSRF-TOKEN": h.csrf(t), "Content-Type": "application/json"}
	call := func(method, path, key, input string, expected int, output any) {
		t.Helper()
		headers["Idempotency-Key"] = key
		status, body := h.request(t, method, path, input, headers)
		if status != expected {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, status, expected, body)
		}
		if output != nil {
			if err := json.Unmarshal(body, output); err != nil {
				t.Fatalf("decode %s: %v", body, err)
			}
		}
	}
	createWorkspace := func(key, name string) workspace.Workspace {
		t.Helper()
		var w workspace.Workspace
		call("POST", base, key, `{"name":"`+name+`"}`, 201, &w)
		if w.ID == "" {
			t.Fatal("workspace has no ID")
		}
		return w
	}
	w := createWorkspace("w1", "One")
	w2 := createWorkspace("w2", "Two")
	path := base + "/" + w.ID + "/drafts"
	initial := `{"template_id":"PRISMA_SLR","template_version":"1","snapshot":{"field_origins":{},"intent":{"title":"One","research_questions":[{"row_id":"q-a","text":"First"},{"row_id":"q-b","text":"Second"}],"inclusion_criteria":[{"criterion":"Include","maps_to_rqs":["q-a"]}]}}}`
	second := `{"template_id":"PRISMA_SLR","template_version":"1","snapshot":{"field_origins":{},"intent":{"title":"Two"}}}`
	var a, b, replay workspace.Draft
	call("POST", path, "create-a", initial, 201, &a)
	call("POST", path, "create-b", second, 201, &b)
	if a.ID == "" || b.ID == "" || a.ID == b.ID || a.Revision != 1 || b.Revision != 1 {
		t.Fatalf("drafts not independent: %+v %+v", a, b)
	}
	call("POST", path, "create-a", initial, 201, &replay)
	if !reflect.DeepEqual(a, replay) {
		t.Fatalf("create replay differs: %+v %+v", a, replay)
	}
	reordered := `{"expected_revision":1,"template_id":"PRISMA_SLR","template_version":"1","snapshot":{"field_origins":{},"intent":{"title":"One","research_questions":[{"row_id":"q-b","text":"Second"},{"row_id":"q-a","text":"First"}],"inclusion_criteria":[{"criterion":"Include","maps_to_rqs":["q-a"]}]}}}`
	var saved workspace.Draft
	call("PATCH", path+"/"+a.ID, "save-a", reordered, 200, &saved)
	if saved.Revision != 2 || saved.ID != a.ID || saved.Digest == a.Digest {
		t.Fatalf("save did not advance: %+v", saved)
	}
	call("PATCH", path+"/"+a.ID, "save-a", reordered, 200, &replay)
	if !reflect.DeepEqual(saved, replay) {
		t.Fatalf("save replay differs: %+v %+v", saved, replay)
	}
	counts := func() [3]int {
		t.Helper()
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
		var result [3]int
		for i, table := range []string{"draft_revisions", "audit_events", "draft_requests"} {
			if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&result[i]); err != nil {
				t.Fatal(err)
			}
		}
		rows, err := db.Query("SELECT sequence, envelope, event_hash FROM audit_events ORDER BY sequence")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		previous := strings.Repeat("0", 64)
		sequence := 0
		for rows.Next() {
			var n int
			var raw []byte
			var hash string
			if err := rows.Scan(&n, &raw, &hash); err != nil {
				t.Fatal(err)
			}
			var event struct {
				Sequence     int    `json:"sequence"`
				PreviousHash string `json:"previous_hash"`
			}
			sum := sha256.Sum256(raw)
			if err := json.Unmarshal(raw, &event); err != nil || n != sequence+1 || event.Sequence != n || event.PreviousHash != previous || hash != fmt.Sprintf("%x", sum) {
				t.Fatalf("invalid audit chain at %d: %s (hash %s)", n, raw, hash)
			}
			sequence, previous = n, hash
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return result
	}
	before := counts()
	if before != [3]int{3, 4, 3} {
		t.Fatalf("unexpected revision/event/receipt counts after replay: %v", before)
	}
	var stale struct {
		Detail struct {
			Code     string `json:"code"`
			Revision int    `json:"current_revision"`
		} `json:"detail"`
	}
	call("PATCH", path+"/"+a.ID, "other-tab", reordered, http.StatusConflict, &stale)
	if stale.Detail.Code != "STALE_DRAFT" || stale.Detail.Revision != 2 {
		t.Fatalf("bad stale response: %+v", stale)
	}
	call("POST", path, "create-a", second, 409, nil)
	call("PATCH", path+"/"+a.ID, "save-a", `{"expected_revision":1,"template_id":"PRISMA_SLR","template_version":"1","snapshot":{"field_origins":{},"intent":{"title":"Changed"}}}`, 409, nil)
	call("GET", base+"/"+w2.ID+"/drafts/"+a.ID, "", "", 404, nil)
	call("PATCH", base+"/"+w2.ID+"/drafts/"+a.ID, "wrong-workspace", reordered, 404, nil)
	if after := counts(); before != after {
		t.Fatalf("rejected requests wrote revisions/events/receipts: before %v after %v", before, after)
	}
	var current workspace.Draft
	call("GET", path+"/"+a.ID, "", "", 200, &current)
	var snapshot struct {
		Intent struct {
			Questions []struct {
				ID string `json:"row_id"`
			} `json:"research_questions"`
			Criteria []struct {
				MapsTo []string `json:"maps_to_rqs"`
			} `json:"inclusion_criteria"`
		} `json:"intent"`
	}
	if err := json.Unmarshal(current.Snapshot, &snapshot); err != nil || len(snapshot.Intent.Questions) != 2 ||
		snapshot.Intent.Questions[0].ID != "q-b" || snapshot.Intent.Questions[1].ID != "q-a" ||
		len(snapshot.Intent.Criteria) != 1 || !reflect.DeepEqual(snapshot.Intent.Criteria[0].MapsTo, []string{"q-a"}) {
		t.Fatalf("reordering lost stable link: %s (%v)", current.Snapshot, err)
	}
	var snapshotFields struct {
		Intent map[string]json.RawMessage `json:"intent"`
	}
	if err := json.Unmarshal(current.Snapshot, &snapshotFields); err != nil {
		t.Fatal(err)
	}
	if _, ok := snapshotFields.Intent["language_scope"]; ok {
		t.Fatal("unset language scope was materialized")
	}
	h.close()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	h = startResearchHTTP(t, reopened, actor)
	h.login(t)
	headers["Origin"], headers["X-XSRF-TOKEN"] = h.server.URL, h.csrf(t)
	var a2, b2 workspace.Draft
	call("GET", path+"/"+a.ID, "", "", 200, &a2)
	call("GET", path+"/"+b.ID, "", "", 200, &b2)
	if !reflect.DeepEqual(a2, saved) || !reflect.DeepEqual(b2, b) {
		t.Fatalf("drafts changed after restart: %+v %+v", a2, b2)
	}
	var listed struct {
		Items []workspace.Draft `json:"items"`
	}
	call("GET", path, "", "", 200, &listed)
	if len(listed.Items) != 2 {
		t.Fatalf("expected both drafts after restart: %+v", listed.Items)
	}
	call("PATCH", path+"/"+a.ID, "save-a", reordered, 200, &replay)
	if !reflect.DeepEqual(replay, saved) {
		t.Fatalf("replay after restart differs: %+v %+v", saved, replay)
	}
	if after := counts(); after != before {
		t.Fatalf("restart changed revision/event/receipt counts: %v vs %v", before, after)
	}
}
