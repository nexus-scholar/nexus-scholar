package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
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
