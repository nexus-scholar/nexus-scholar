package feature_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"app/internal/workspace"

	_ "modernc.org/sqlite"
)

func TestResearchProtocolHTTPJourney(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w, err := store.Create(ctx, actor, "workspace", "Synthetic")
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.Create(ctx, actor, "other", "Other")
	if err != nil {
		t.Fatal(err)
	}
	h := startResearchHTTP(t, store, actor)
	drafts := "/api/v1/research/workspaces/" + w.ID + "/drafts"
	if status, body := h.request(t, "GET", "/research/launch", "", nil); status != 200 {
		t.Fatalf("launch: %d %s", status, body)
	}
	unauth := map[string]string{"Origin": h.server.URL, "X-XSRF-TOKEN": h.csrf(t), "Content-Type": "application/json"}
	if status, body := h.request(t, "POST", drafts+"/missing/previews", `{"expected_revision":1}`, unauth); status != 401 {
		t.Fatalf("unauthenticated preview: %d %s", status, body)
	}
	h.login(t)
	headers := map[string]string{"Origin": h.server.URL, "X-XSRF-TOKEN": h.csrf(t), "Content-Type": "application/json"}
	call := func(method, path, key string, input any, want int, out any) {
		t.Helper()
		headers["Idempotency-Key"] = key
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		status, body := h.request(t, method, path, string(raw), headers)
		if status != want {
			t.Fatalf("%s %s: %d, want %d: %s", method, path, status, want, body)
		}
		if out != nil {
			if err := json.Unmarshal(body, out); err != nil {
				t.Fatalf("decode %s: %v", body, err)
			}
		}
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "internal", "inception", "testdata", "native-unrestricted.intent.json"))
	if err != nil {
		t.Fatal(err)
	}
	var intent map[string]json.RawMessage
	if err := json.Unmarshal(raw, &intent); err != nil {
		t.Fatal(err)
	}
	delete(intent, "protocol_id")
	delete(intent, "genesis_timestamp")
	snapshot := map[string]any{"intent": intent, "field_origins": map[string]string{"language_scope": "researcher"}}
	create := map[string]any{"template_id": "PRISMA_SLR", "template_version": "1", "snapshot": snapshot}
	var d workspace.Draft
	call("POST", drafts, "create", create, 201, &d)
	path := drafts + "/" + d.ID
	var initialDraft map[string]json.RawMessage
	call("GET", path, "", nil, 200, &initialDraft)
	if _, ok := initialDraft["review_id"]; ok {
		t.Fatal("unconfirmed draft exposed review_id")
	}
	var old workspace.Preview
	call("POST", path+"/previews", "", map[string]int{"expected_revision": 1}, 201, &old)
	var concepts []map[string]any
	if err := json.Unmarshal(intent["core_concepts"], &concepts); err != nil {
		t.Fatal(err)
	}
	concepts[0]["synonyms"] = []string{"weed mapping", "crop row segmentation", "field weed detection"}
	editedConcepts, err := json.Marshal(concepts)
	if err != nil {
		t.Fatal(err)
	}
	intent["core_concepts"] = editedConcepts
	save := map[string]any{"expected_revision": 1, "template_id": "PRISMA_SLR", "template_version": "1", "snapshot": snapshot}
	call("PATCH", path, "save", save, 200, &d)
	command := func(p workspace.Preview, acks []string) map[string]any {
		return map[string]any{"preview_id": p.ID, "fingerprint": p.Fingerprint, "acknowledgments": acks}
	}
	call("POST", path+"/confirmations", "stale", command(old, old.RequiredAcknowledgments), 409, nil)
	var p workspace.Preview
	call("POST", path+"/previews", "", map[string]int{"expected_revision": 2}, 201, &p)
	if p.Status != "Planned, not run" || p.Fingerprint != fmt.Sprintf("sha256:%x", sha256.Sum256(p.CanonicalBytes)) || !strings.Contains(p.SearchPlan.QuerySummary, "field weed detection") ||
		!bytes.Contains(p.CanonicalBytes, []byte("field weed detection")) {
		t.Fatalf("incorrect preview: %+v", p)
	}
	if len(p.Effective) != 1 || p.Effective[0].Path != "/search_strategy/language_scope" || p.Effective[0].Origin != "researcher" || p.Effective[0].Value.Mode != "unrestricted" {
		t.Fatalf("language scope provenance lost: %+v", p.Effective)
	}
	if len(p.QuestionReferences) != 2 || p.QuestionReferences[0].SourceRowID != "q-missing-bands" || p.QuestionReferences[0].CanonicalID != "RQ1" ||
		p.QuestionReferences[1].SourceRowID != "q-band-misregistration" || p.QuestionReferences[1].CanonicalID != "RQ2" {
		t.Fatalf("question references lost: %+v", p.QuestionReferences)
	}
	var projected struct {
		Screening struct {
			Inclusion []struct {
				MapsTo []string `json:"maps_to_rqs"`
			} `json:"inclusion"`
		} `json:"screening_criteria"`
	}
	if err := json.Unmarshal(p.CanonicalBytes, &projected); err != nil || len(projected.Screening.Inclusion) != 1 || !reflect.DeepEqual(projected.Screening.Inclusion[0].MapsTo, []string{"RQ1"}) {
		t.Fatalf("criterion reference lost: %s (%v)", p.CanonicalBytes, err)
	}
	call("POST", "/api/v1/research/workspaces/"+other.ID+"/drafts/"+d.ID+"/confirmations", "cross", command(p, p.RequiredAcknowledgments), 404, nil)
	bad := command(p, p.RequiredAcknowledgments)
	bad["fingerprint"] = "sha256:wrong"
	call("POST", path+"/confirmations", "wrong", bad, 409, nil)
	if len(p.RequiredAcknowledgments) == 0 {
		t.Fatal("preview must require the immutable protocol acknowledgment")
	}
	call("POST", path+"/confirmations", "missing-ack", command(p, []string{}), 409, nil)
	var receipt, replay workspace.Confirmation
	call("POST", path+"/confirmations", "confirm", command(p, p.RequiredAcknowledgments), 201, &receipt)
	call("POST", path+"/confirmations", "confirm", command(p, p.RequiredAcknowledgments), 201, &replay)
	if !reflect.DeepEqual(receipt, replay) {
		t.Fatalf("replay differs: %+v %+v", receipt, replay)
	}
	call("POST", path+"/confirmations", "confirm", bad, 409, nil)
	call("POST", path+"/confirmations", "second", command(p, p.RequiredAcknowledgments), 409, nil)
	save["expected_revision"] = 2
	call("PATCH", path, "edit-confirmed", save, 409, nil)
	protocolPath := "/api/v1/research/workspaces/" + w.ID + "/reviews/" + receipt.ReviewID + "/protocols/1"
	var protocol workspace.Protocol
	call("GET", protocolPath, "", nil, 200, &protocol)
	if !reflect.DeepEqual(receipt, protocol.Confirmation) || !bytes.Equal(p.CanonicalBytes, protocol.CanonicalBytes) || protocol.Status != "Planned, not run" {
		t.Fatalf("read-back differs: %+v", protocol)
	}
	call("GET", "/api/v1/research/workspaces/"+other.ID+"/reviews/"+receipt.ReviewID+"/protocols/1", "", nil, 404, nil)
	h.close()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	h = startResearchHTTP(t, store, actor)
	h.login(t)
	headers["Origin"], headers["X-XSRF-TOKEN"] = h.server.URL, h.csrf(t)
	var reopened workspace.DraftView
	call("GET", path, "", nil, 200, &reopened)
	if reopened.State != "confirmed" || reopened.ReviewID != receipt.ReviewID {
		t.Fatalf("confirmed draft lost review link: %+v", reopened)
	}
	var listed struct {
		Items []workspace.DraftView `json:"items"`
	}
	call("GET", drafts, "", nil, 200, &listed)
	if len(listed.Items) != 1 || listed.Items[0].ReviewID != reopened.ReviewID {
		t.Fatalf("confirmed draft list lost review link: %+v", listed.Items)
	}
	call("GET", "/api/v1/research/workspaces/"+other.ID+"/drafts/"+d.ID, "", nil, 404, nil)
	var restored workspace.Protocol
	reopenedProtocolPath := "/api/v1/research/workspaces/" + w.ID + "/reviews/" + reopened.ReviewID + "/protocols/1"
	call("GET", reopenedProtocolPath, "", nil, 200, &restored)
	if !reflect.DeepEqual(protocol, restored) {
		t.Fatalf("protocol changed on restart: %+v", restored)
	}
	call("POST", path+"/confirmations", "confirm", command(p, p.RequiredAcknowledgments), 201, &replay)
	if !reflect.DeepEqual(receipt, replay) {
		t.Fatalf("receipt changed on restart: %+v", replay)
	}
	dbPath := filepath.ToSlash(filepath.Join(root, w.ID, "workspace.sqlite"))
	if len(dbPath) > 0 && dbPath[0] != '/' {
		dbPath = "/" + dbPath
	}
	dbURL := url.URL{Scheme: "file", Path: dbPath}
	db, err := sql.Open("sqlite", dbURL.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var events, reviews, protocols, receipts int
	for _, query := range []struct {
		sql   string
		count *int
	}{
		{"SELECT count(*) FROM audit_events", &events},
		{"SELECT count(*) FROM reviews", &reviews},
		{"SELECT count(*) FROM protocol_versions", &protocols},
		{"SELECT count(*) FROM confirmation_requests", &receipts},
	} {
		if err := db.QueryRow(query.sql).Scan(query.count); err != nil {
			t.Fatal(err)
		}
	}
	if events != 4 || reviews != 1 || protocols != 1 || receipts != 1 {
		t.Fatalf("unexpected authority or execution records: events=%d reviews=%d protocols=%d receipts=%d", events, reviews, protocols, receipts)
	}
	auditRows, err := db.Query(`SELECT envelope FROM audit_events ORDER BY sequence`)
	if err != nil {
		t.Fatal(err)
	}
	genesisCount := 0
	for auditRows.Next() {
		var raw []byte
		var event struct {
			ObjectKind string `json:"object_kind"`
			Action     string `json:"action"`
		}
		if err := auditRows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &event); err != nil {
			t.Fatal(err)
		}
		if event.ObjectKind != "workspace" && event.ObjectKind != "draft" && event.ObjectKind != "protocol" {
			t.Fatalf("unexpected audit event: %s", raw)
		}
		if strings.Contains(strings.ToLower(event.Action), "search") || strings.Contains(strings.ToLower(event.Action), "execut") {
			t.Fatalf("unexpected search execution event: %s", raw)
		}
		if event.Action == "genesis" {
			genesisCount++
			if event.ObjectKind != "protocol" {
				t.Fatalf("Genesis event is not a protocol event: %s", raw)
			}
		}
	}
	if err := auditRows.Err(); err != nil {
		t.Fatal(err)
	}
	auditRows.Close()
	if genesisCount != 1 {
		t.Fatalf("expected exactly one Genesis event, got %d", genesisCount)
	}
	var stored []byte
	var fingerprint string
	if err := db.QueryRow(`SELECT protocol,fingerprint FROM protocol_versions WHERE review_id=? AND version=1`, receipt.ReviewID).Scan(&stored, &fingerprint); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored, p.CanonicalBytes) || fingerprint != p.Fingerprint || fingerprint != fmt.Sprintf("sha256:%x", sha256.Sum256(stored)) {
		t.Fatalf("stored bytes or fingerprint differ from approved preview")
	}
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND (lower(name) LIKE '%search%' OR lower(name) LIKE '%execution%')`)
	if err != nil {
		t.Fatal(err)
	}
	var searchTables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		searchTables = append(searchTables, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	// The native schema currently has no search/execution tables. If they are
	// introduced later, this journey must still create no execution records.
	for _, name := range searchTables {
		var count int
		if err := db.QueryRow(`SELECT count(*) FROM "` + strings.ReplaceAll(name, `"`, `""`) + `"`).Scan(&count); err != nil || count != 0 {
			t.Fatalf("unexpected search records in %q: %d %v", name, count, err)
		}
	}
}
