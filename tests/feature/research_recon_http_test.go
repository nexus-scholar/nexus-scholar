package feature_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"app/internal/discovery"
	"app/internal/workspace"
)

func TestResearchReconHTTP(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	year := 2023
	store.SetDiscoveryProviders(discoveryHTTPRegistry(
		discovery.Record{ProviderID: "W1", Title: "Weed segmentation with UAVs", Abstract: "Multispectral segmentation with mAP@0.5.", DOI: "10.1/one", Year: &year},
	))
	ws, err := store.Create(ctx, actor, "recon-ws", "Recon")
	if err != nil {
		t.Fatal(err)
	}
	draft := discoveryHTTPDraft(t, store, actor, ws.ID)
	other, err := store.Create(ctx, "another-owner", "other-recon-ws", "Other")
	if err != nil {
		t.Fatal(err)
	}
	options := workspace.DiscoveryOptions{
		Scope: workspace.DiscoveryScope{Kind: "draft", ID: draft.ID}, Purpose: discovery.PurposeExploratory,
	}
	run, err := store.StartDiscovery(ctx, actor, ws.ID, "recon-source-run", options)
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != discovery.RunSucceeded || run.RecordCount != 1 {
		t.Fatalf("source run: %+v", run)
	}

	h := startResearchHTTP(t, store, actor)
	h.login(t)
	base := "/api/v1/research/workspaces/" + ws.ID + "/recon"

	get := func(path string) (int, []byte) {
		t.Helper()
		return h.request(t, "GET", path, "", headersFor(h, t))
	}
	post := func(path string, payload any) (int, []byte) {
		t.Helper()
		headers := headersFor(h, t)
		headers["Content-Type"] = "application/json"
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		return h.request(t, "POST", path, string(raw), headers)
	}

	status, body := post(base+"/sessions", map[string]any{
		"draft_id": draft.ID, "draft_revision": draft.Revision, "discovery_run_id": run.ID,
	})
	if status != http.StatusCreated {
		t.Fatalf("freeze: %d %s", status, body)
	}
	var session workspace.ReconSession
	if err := json.Unmarshal(body, &session); err != nil {
		t.Fatal(err)
	}
	if session.ID == "" || session.Status != "current" || session.DraftRevision != draft.Revision ||
		session.Pool.RecordCount != 1 || session.Pool.SourceDiscoveryRunID != run.ID || session.Pool.Fingerprint == "" ||
		session.Pool.Scope.Topic == "" || session.Payload != nil {
		t.Fatalf("unexpected session: %+v", session)
	}

	replayHeaders := headersFor(h, t)
	replayHeaders["Content-Type"] = "application/json"
	replayBody, err := json.Marshal(map[string]any{
		"draft_id": draft.ID, "draft_revision": draft.Revision, "discovery_run_id": run.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	replayResponse, body := h.requestFull(t, "POST", base+"/sessions", string(replayBody), replayHeaders)
	var replayed workspace.ReconSession
	_ = json.Unmarshal(body, &replayed)
	if replayResponse.StatusCode != http.StatusOK || !replayed.Replayed || replayed.ID != session.ID {
		t.Fatalf("replay: %d %s", replayResponse.StatusCode, body)
	}
	if replayResponse.Header.Get("X-Idempotency-Replayed") != "true" {
		t.Fatalf("replay header missing: %v", replayResponse.Header)
	}

	secondRun, err := store.StartDiscovery(ctx, actor, ws.ID, "recon-source-run-2", options)
	if err != nil {
		t.Fatal(err)
	}
	status, body = post(base+"/sessions", map[string]any{
		"draft_id": draft.ID, "draft_revision": draft.Revision, "discovery_run_id": secondRun.ID,
	})
	if status != http.StatusConflict {
		t.Fatalf("second origin: %d %s", status, body)
	}

	status, body = get(base + "/sessions/" + session.ID)
	if status != http.StatusOK {
		t.Fatalf("show: %d %s", status, body)
	}
	var shown workspace.ReconSession
	if err := json.Unmarshal(body, &shown); err != nil || shown.Pool.Fingerprint != session.Pool.Fingerprint || shown.Payload != nil {
		t.Fatalf("shown session: %s %v", body, err)
	}

	status, body = post(base+"/sessions/"+session.ID+"/distillations", map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("distill: %d %s", status, body)
	}
	var distilled workspace.ReconSession
	if err := json.Unmarshal(body, &distilled); err != nil {
		t.Fatal(err)
	}
	if distilled.Payload == nil || distilled.PayloadDigest == "" || distilled.DistillerVersion == "" || len(distilled.Payload.MicroTaxonomy) == 0 {
		t.Fatalf("distilled session: %+v", distilled)
	}
	status, body = get(base + "/sessions/" + session.ID)
	var readBack workspace.ReconSession
	_ = json.Unmarshal(body, &readBack)
	if status != http.StatusOK || readBack.Payload == nil || readBack.PayloadDigest != distilled.PayloadDigest {
		t.Fatalf("distilled read-back: %d %s", status, body)
	}

	status, body = post(base+"/sessions", map[string]any{"draft_id": draft.ID, "draft_revision": draft.Revision})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("missing run: %d %s", status, body)
	}
	status, body = post(base+"/sessions", map[string]any{
		"draft_id": draft.ID, "draft_revision": draft.Revision, "discovery_run_id": run.ID, "extra": true,
	})
	if status != http.StatusBadRequest {
		t.Fatalf("unknown field: %d %s", status, body)
	}
	status, body = get(base + "/sessions/RCS-missing")
	if status != http.StatusNotFound {
		t.Fatalf("missing session: %d %s", status, body)
	}
	status, body = post("/api/v1/research/workspaces/"+other.ID+"/recon/sessions", map[string]any{
		"draft_id": draft.ID, "draft_revision": draft.Revision, "discovery_run_id": run.ID,
	})
	if status != http.StatusNotFound {
		t.Fatalf("cross-workspace freeze: %d %s", status, body)
	}
}

func TestResearchReconBindingHTTP(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	year := 2022
	records := make([]discovery.Record, 0, 12)
	for i := 0; i < 12; i++ {
		records = append(records, discovery.Record{
			ProviderID: fmt.Sprintf("W%d", i), Title: fmt.Sprintf("Weed detection trial %d", i),
			Abstract: "Weed detection improves precision mapping.", DOI: fmt.Sprintf("10.1000/bind-%02d", i), Year: &year,
		})
	}
	store.SetDiscoveryProviders(discoveryHTTPRegistry(records...))
	ws, err := store.Create(ctx, actor, "recon-bind-ws", "Recon bind")
	if err != nil {
		t.Fatal(err)
	}
	draft := discoveryHTTPDraft(t, store, actor, ws.ID)
	options := workspace.DiscoveryOptions{
		Scope: workspace.DiscoveryScope{Kind: "draft", ID: draft.ID}, Purpose: discovery.PurposeExploratory,
	}
	run, err := store.StartDiscovery(ctx, actor, ws.ID, "recon-bind-run", options)
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != discovery.RunSucceeded || run.RecordCount != 12 {
		t.Fatalf("source run: %+v", run)
	}

	h := startResearchHTTP(t, store, actor)
	h.login(t)
	base := "/api/v1/research/workspaces/" + ws.ID + "/recon"

	get := func(path string) (int, []byte) {
		t.Helper()
		return h.request(t, "GET", path, "", headersFor(h, t))
	}
	post := func(path string, payload any) (int, []byte) {
		t.Helper()
		headers := headersFor(h, t)
		headers["Content-Type"] = "application/json"
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		return h.request(t, "POST", path, string(raw), headers)
	}
	postKey := func(path, key string, payload any) (int, []byte) {
		t.Helper()
		headers := headersFor(h, t)
		headers["Content-Type"] = "application/json"
		headers["Idempotency-Key"] = key
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		return h.request(t, "POST", path, string(raw), headers)
	}

	status, body := post(base+"/sessions", map[string]any{
		"draft_id": draft.ID, "draft_revision": draft.Revision, "discovery_run_id": run.ID,
	})
	if status != http.StatusCreated {
		t.Fatalf("freeze: %d %s", status, body)
	}
	var session workspace.ReconSession
	if err := json.Unmarshal(body, &session); err != nil {
		t.Fatal(err)
	}
	if status, body = post(base+"/sessions/"+session.ID+"/distillations", map[string]any{}); status != http.StatusOK {
		t.Fatalf("distill: %d %s", status, body)
	}
	var distilled workspace.ReconSession
	if err := json.Unmarshal(body, &distilled); err != nil || distilled.Payload == nil {
		t.Fatalf("distilled: %s %v", body, err)
	}
	if len(distilled.Directions) == 0 {
		t.Fatal("the distilled session exposed no directions")
	}
	status, body = get(base + "/sessions/" + session.ID)
	var readSession workspace.ReconSession
	if err := json.Unmarshal(body, &readSession); err != nil || status != http.StatusOK {
		t.Fatalf("directions read-back: %d %s %v", status, body, err)
	}
	if !reflect.DeepEqual(readSession.Directions, distilled.Directions) {
		t.Fatalf("directions are not deterministic: %+v then %+v", distilled.Directions, readSession.Directions)
	}
	bindings := base + "/sessions/" + session.ID + "/bindings"

	if status, body = get(bindings); status != http.StatusNotFound {
		t.Fatalf("missing binding: %d %s", status, body)
	}
	if status, body = post(bindings, map[string]any{}); status != http.StatusUnprocessableEntity || problemCode(body) != "NO_DIRECTION" {
		t.Fatalf("no direction: %d %s", status, body)
	}
	if status, body = post(bindings, map[string]any{"direction": "not a derived direction"}); status != http.StatusUnprocessableEntity || problemCode(body) != "DIRECTION_UNKNOWN" {
		t.Fatalf("unknown direction: %d %s", status, body)
	}
	status, body = post(bindings, map[string]any{"direction": distilled.Directions[0].Label, "base_updated_at": draft.Digest})
	if status != http.StatusCreated {
		t.Fatalf("bind: %d %s", status, body)
	}
	var binding workspace.ReconBinding
	if err := json.Unmarshal(body, &binding); err != nil {
		t.Fatal(err)
	}
	if binding.ID == "" || binding.Choice != "pool" || !binding.Direction.Grounded || len(binding.Anchors) < 2 ||
		binding.PoolFingerprint != session.Pool.Fingerprint || binding.Status != "current" {
		t.Fatalf("unexpected binding: %+v", binding)
	}
	if !reflect.DeepEqual(binding.Direction, distilled.Directions[0]) {
		t.Fatalf("the bound direction %+v differs from the exposed one %+v", binding.Direction, distilled.Directions[0])
	}
	if status, body = get(bindings); status != http.StatusOK {
		t.Fatalf("read binding: %d %s", status, body)
	}
	var read workspace.ReconBinding
	if err := json.Unmarshal(body, &read); err != nil || read.ID != binding.ID || read.Stale {
		t.Fatalf("read binding: %s %v", body, err)
	}

	// A second choice supersedes the first inside the same revision.
	if status, body = post(bindings, map[string]any{"skip": true}); status != http.StatusCreated {
		t.Fatalf("skip: %d %s", status, body)
	}
	if status, body = get(bindings); status != http.StatusOK {
		t.Fatalf("read skip: %d %s", status, body)
	}
	if err := json.Unmarshal(body, &read); err != nil || read.Choice != "none" || len(read.Anchors) != 0 {
		t.Fatalf("skip binding: %s %v", body, err)
	}

	// Moving the draft's language scope makes the bound direction stale.
	var snapshot struct {
		Intent       map[string]json.RawMessage `json:"intent"`
		FieldOrigins map[string]string          `json:"field_origins"`
	}
	if err := json.Unmarshal(draft.Snapshot, &snapshot); err != nil {
		t.Fatal(err)
	}
	snapshot.Intent["language_scope"] = json.RawMessage(`{"mode":"restricted","languages":["en","fr"]}`)
	changedSnapshot, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	edited, err := store.SaveDraft(ctx, actor, ws.ID, draft.ID, "recon-bind-save", draft.Revision, draft.TemplateID, draft.TemplateVersion, changedSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	if status, body = get(bindings); status != http.StatusOK {
		t.Fatalf("stale read: %d %s", status, body)
	}
	if err := json.Unmarshal(body, &read); err != nil || !read.Stale || read.StaleCode != "SCOPE_CHANGED" {
		t.Fatalf("stale binding: %s %v", body, err)
	}
	draftBase := "/api/v1/research/workspaces/" + ws.ID + "/drafts/" + draft.ID
	if status, body = post(draftBase+"/previews", map[string]any{"expected_revision": edited.Revision}); status != http.StatusConflict || problemCode(body) != "STALE_BINDING" {
		t.Fatalf("preview after a scope change: %d %s", status, body)
	}
	if status, body = postKey(draftBase+"/confirmations", "recon-bind-confirm", map[string]any{
		"preview_id": "PRV-missing", "fingerprint": "sha256:missing", "acknowledgments": []string{"IMMUTABLE_PROTOCOL_V1"},
	}); status != http.StatusConflict || problemCode(body) != "STALE_BINDING" {
		t.Fatalf("confirmation after a scope change: %d %s", status, body)
	}

	// A fresh session on the new revision can bind again and unblock preview.
	nextRun, err := store.StartDiscovery(ctx, actor, ws.ID, "recon-bind-run-2", options)
	if err != nil {
		t.Fatal(err)
	}
	if status, body = post(base+"/sessions", map[string]any{
		"draft_id": draft.ID, "draft_revision": edited.Revision, "discovery_run_id": nextRun.ID,
	}); status != http.StatusCreated {
		t.Fatalf("second freeze: %d %s", status, body)
	}
	var next workspace.ReconSession
	if err := json.Unmarshal(body, &next); err != nil {
		t.Fatal(err)
	}
	if status, body = post(base+"/sessions/"+next.ID+"/bindings", map[string]any{"skip": true}); status != http.StatusCreated {
		t.Fatalf("second bind: %d %s", status, body)
	}
	if status, body = post(draftBase+"/previews", map[string]any{"expected_revision": edited.Revision}); status != http.StatusCreated {
		t.Fatalf("preview after rebinding: %d %s", status, body)
	}
}

func problemCode(body []byte) string {
	var problem struct {
		Detail struct {
			Code string `json:"code"`
		} `json:"detail"`
	}
	_ = json.Unmarshal(body, &problem)
	return problem.Detail.Code
}
