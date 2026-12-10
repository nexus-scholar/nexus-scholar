package feature_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"app/internal/workspace"
)

// The native acceptance fixture is synthetic and must never acquire protocol
// authority merely by being saved as a draft.
func TestResearchNativeFixtureDraftRoundTrip(t *testing.T) {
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
	snapshot, err := json.Marshal(map[string]any{
		"intent": intent, "field_origins": map[string]string{"language_scope": "researcher"},
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	root := t.TempDir()
	store, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w, err := store.Create(ctx, actor, "workspace", "Synthetic fixture")
	if err != nil {
		t.Fatal(err)
	}
	h := startResearchHTTP(t, store, actor)
	h.login(t)
	path := "/api/v1/research/workspaces/" + w.ID + "/drafts"
	headers := map[string]string{
		"Origin": h.server.URL, "X-XSRF-TOKEN": h.csrf(t),
		"Content-Type": "application/json", "Idempotency-Key": "fixture",
	}
	payload, err := json.Marshal(map[string]any{
		"template_id": "PRISMA_SLR", "template_version": "1", "snapshot": json.RawMessage(snapshot),
	})
	if err != nil {
		t.Fatal(err)
	}
	status, body := h.request(t, "POST", path, string(payload), headers)
	if status != 201 {
		t.Fatalf("create synthetic draft: %d %s", status, body)
	}
	var created workspace.Draft
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Revision != 1 {
		t.Fatalf("invalid draft: %+v", created)
	}
	status, replay := h.request(t, "POST", path, string(payload), headers)
	if status != 201 {
		t.Fatalf("replay synthetic draft: %d %s", status, replay)
	}
	var replayed workspace.Draft
	if err := json.Unmarshal(replay, &replayed); err != nil || !reflect.DeepEqual(created, replayed) {
		t.Fatalf("replay changed draft: %s (%v)", replay, err)
	}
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
	status, body = h.request(t, "GET", path+"/"+created.ID, "", nil)
	if status != 200 {
		t.Fatalf("read synthetic draft after restart: %d %s", status, body)
	}
	var restored workspace.Draft
	if err := json.Unmarshal(body, &restored); err != nil || !reflect.DeepEqual(created, restored) {
		t.Fatalf("draft changed after restart: %s (%v)", body, err)
	}
	var got struct {
		Intent struct {
			Language  json.RawMessage `json:"language_scope"`
			Questions []struct {
				ID string `json:"row_id"`
			} `json:"research_questions"`
			Includes []struct {
				MapsTo []string `json:"maps_to_rqs"`
			} `json:"inclusion_criteria"`
		} `json:"intent"`
		Origins map[string]string `json:"field_origins"`
	}
	if err := json.Unmarshal(restored.Snapshot, &got); err != nil {
		t.Fatal(err)
	}
	if string(got.Intent.Language) != `{"mode":"unrestricted"}` ||
		got.Origins["language_scope"] != "researcher" ||
		len(got.Intent.Questions) != 2 || got.Intent.Questions[0].ID != "q-missing-bands" ||
		len(got.Intent.Includes) != 1 || !reflect.DeepEqual(got.Intent.Includes[0].MapsTo, []string{"q-missing-bands"}) {
		t.Fatalf("fixture lost its language scope or row references: %s", restored.Snapshot)
	}
}
