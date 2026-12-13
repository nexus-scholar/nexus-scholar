package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"app/internal/discovery"
	"app/internal/workspace"
)

func (h *researchHTTP) waitForRun(t *testing.T, path string, done func(workspace.DiscoveryRun) bool) workspace.DiscoveryRun {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		status, body := h.request(t, "GET", path, "", headersFor(h, t))
		if status != http.StatusOK {
			t.Fatalf("poll run: %d %s", status, body)
		}
		var run workspace.DiscoveryRun
		if err := json.Unmarshal(body, &run); err != nil {
			t.Fatal(err)
		}
		if done(run) {
			return run
		}
		if time.Now().After(deadline) {
			t.Fatalf("run did not reach a terminal state: %s", body)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type featureBlockingProvider struct{ started chan struct{} }

func (p *featureBlockingProvider) Describe() discovery.Descriptor {
	return discovery.Descriptor{
		Key: "openalex", Label: "OpenAlex", Version: "test-v1", Available: true,
		Purposes:   []string{discovery.PurposeHarvest, discovery.PurposeExploratory, discovery.PurposeRecall},
		Credential: "not_required",
		Capabilities: discovery.Capabilities{
			MaxPageSize: discovery.MaxPageSize, MaxRecords: discovery.GlobalCeiling,
		},
	}
}

func (p *featureBlockingProvider) Translate(query discovery.Query) (discovery.TranslatedQuery, error) {
	return discovery.TranslatedQuery{Provider: "openalex", Query: query.Boolean()}, nil
}

func (p *featureBlockingProvider) Fetch(ctx context.Context, _ discovery.TranslatedQuery, _ discovery.Cursor, _ int) (discovery.Batch, error) {
	select {
	case <-p.started:
	default:
		close(p.started)
	}
	<-ctx.Done()
	return discovery.Batch{}, ctx.Err()
}

func discoveryHTTPRegistry(records ...discovery.Record) *discovery.Registry {
	openalex := discovery.NewFake(records...)
	openalex.Key = "openalex"
	openalex.Label = "OpenAlex"
	crossref := discovery.NewFake()
	crossref.Key = "crossref"
	crossref.Label = "Crossref"
	return discovery.NewRegistry(openalex, crossref)
}

func discoveryHTTPDraft(t *testing.T, store *workspace.Store, actor, workspaceID string) workspace.Draft {
	t.Helper()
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
	draft, err := store.CreateDraft(context.Background(), actor, workspaceID, "discovery-draft", "PRISMA_SLR", "1", mustJSON(snapshot))
	if err != nil {
		t.Fatal(err)
	}
	return draft
}

func TestResearchDiscoveryHTTP(t *testing.T) {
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
		discovery.Record{ProviderID: "W1", Title: "Weed segmentation with UAVs", DOI: "10.1/one", Year: &year},
	))
	ws, err := store.Create(ctx, actor, "discovery-ws", "Discovery")
	if err != nil {
		t.Fatal(err)
	}
	draft := discoveryHTTPDraft(t, store, actor, ws.ID)
	other, err := store.Create(ctx, "another-owner", "other-ws", "Other")
	if err != nil {
		t.Fatal(err)
	}

	h := startResearchHTTP(t, store, actor)
	h.login(t)
	base := "/api/v1/research/workspaces/" + ws.ID + "/discovery"

	get := func(path string) (int, []byte) {
		t.Helper()
		return h.request(t, "GET", path, "", headersFor(h, t))
	}
	post := func(path, key string, payload any) (int, []byte) {
		t.Helper()
		headers := headersFor(h, t)
		headers["Content-Type"] = "application/json"
		if key != "" {
			headers["Idempotency-Key"] = key
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		return h.request(t, "POST", path, string(raw), headers)
	}
	scope := map[string]any{"kind": "draft", "id": draft.ID}

	status, body := get(base + "/providers")
	if status != http.StatusOK {
		t.Fatalf("providers: %d %s", status, body)
	}
	var providers struct {
		Items []discovery.Descriptor `json:"items"`
		Live  bool                   `json:"live"`
	}
	if err := json.Unmarshal(body, &providers); err != nil || len(providers.Items) != 2 || providers.Items[0].Key != "openalex" || !providers.Items[0].Available || !providers.Live {
		t.Fatalf("providers: %s %v", body, err)
	}

	status, body = post(base+"/plans", "", map[string]any{
		"scope": scope, "purpose": "exploratory",
	})
	if status != http.StatusOK {
		t.Fatalf("plan: %d %s", status, body)
	}
	var plan workspace.DiscoveryPlanView
	if err := json.Unmarshal(body, &plan); err != nil {
		t.Fatal(err)
	}
	if !plan.Derived || plan.ScopeDigest != draft.Digest || !strings.Contains(plan.Plan.QueryText, "weed segmentation") ||
		len(plan.Plan.Legs) != 2 || plan.Plan.Legs[0].Provider != "openalex" {
		t.Fatalf("unexpected plan: %+v", plan)
	}

	runRequest := map[string]any{"scope": scope, "purpose": "exploratory", "limit": 5, "page_size": 2}
	status, body = post(base+"/runs", "discovery-run-1", runRequest)
	if status != http.StatusAccepted {
		t.Fatalf("run: %d %s", status, body)
	}
	var started workspace.DiscoveryRun
	if err := json.Unmarshal(body, &started); err != nil {
		t.Fatal(err)
	}
	if started.Status != discovery.RunRunning || started.ID == "" {
		t.Fatalf("run was not queued: %+v", started)
	}
	run := h.waitForRun(t, base+"/runs/"+started.ID, func(run workspace.DiscoveryRun) bool {
		return run.Status != discovery.RunRunning
	})
	if run.Status != discovery.RunSucceeded || run.RecordCount != 1 || len(run.Records) != 1 ||
		run.Records[0].Provider != "openalex" || run.ScopeDigest != draft.Digest {
		t.Fatalf("unexpected run: %+v", run)
	}

	rawRequest, err := json.Marshal(runRequest)
	if err != nil {
		t.Fatal(err)
	}
	response, body := h.requestFull(t, "POST", base+"/runs", string(rawRequest), map[string]string{
		"Origin": h.server.URL, "X-XSRF-TOKEN": h.csrf(t), "Content-Type": "application/json",
		"Idempotency-Key": "discovery-run-1",
	})
	var replayed workspace.DiscoveryRun
	_ = json.Unmarshal(body, &replayed)
	if response.StatusCode != http.StatusOK || replayed.ID != run.ID || replayed.Replayed != true {
		t.Fatalf("replay: %d %s", response.StatusCode, body)
	}
	if response.Header.Get("X-Idempotency-Replayed") != "true" {
		t.Fatalf("replay header missing: %v", response.Header)
	}
	status, body = post(base+"/runs", "discovery-run-1", map[string]any{"scope": scope, "purpose": "exploratory", "limit": 6})
	if status != http.StatusConflict {
		t.Fatalf("changed payload: %d %s", status, body)
	}
	status, body = post(base+"/runs", "", runRequest)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("missing idempotency key: %d %s", status, body)
	}

	status, body = get(base + "/runs")
	if status != http.StatusOK {
		t.Fatalf("list runs: %d %s", status, body)
	}
	var runs struct {
		Items []workspace.DiscoveryRun `json:"items"`
	}
	if err := json.Unmarshal(body, &runs); err != nil || len(runs.Items) != 1 || runs.Items[0].ID != run.ID {
		t.Fatalf("runs: %s %v", body, err)
	}
	status, body = get(base + "/runs/" + run.ID)
	if status != http.StatusOK {
		t.Fatalf("show run: %d %s", status, body)
	}
	var shown workspace.DiscoveryRun
	if err := json.Unmarshal(body, &shown); err != nil || shown.RecordCount != 1 {
		t.Fatalf("shown run: %s %v", body, err)
	}
	status, body = get(base + "/runs/" + run.ID + "?records=0")
	var summary workspace.DiscoveryRun
	if err := json.Unmarshal(body, &summary); err != nil || status != http.StatusOK || len(summary.Records) != 0 || summary.RecordCount != 1 {
		t.Fatalf("run summary: %d %s %v", status, body, err)
	}

	status, body = get(base + "/runs/" + run.ID + "/records?offset=0&limit=1")
	if status != http.StatusOK {
		t.Fatalf("run records: %d %s", status, body)
	}
	var page struct {
		Items  []discovery.Record `json:"items"`
		Total  int                `json:"total"`
		Offset int                `json:"offset"`
		Limit  int                `json:"limit"`
	}
	if err := json.Unmarshal(body, &page); err != nil || len(page.Items) != 1 || page.Total != 1 || page.Offset != 0 || page.Limit != 1 {
		t.Fatalf("records page: %s %v", body, err)
	}
	if status, body = get(base + "/runs/" + run.ID + "/records?limit=501"); status != http.StatusUnprocessableEntity {
		t.Fatalf("oversized records page: %d %s", status, body)
	}

	reviewID, _, _ := confirmedReviewForCorpus(t, store, actor, ws.ID, "disc")
	reviewScope := map[string]any{"kind": "review", "id": reviewID}

	blocking := &featureBlockingProvider{started: make(chan struct{})}
	crossref := discovery.NewFake()
	crossref.Key = "crossref"
	store.SetDiscoveryProviders(discovery.NewRegistry(blocking, crossref))
	status, body = post(base+"/runs", "run-cancel", map[string]any{"scope": reviewScope, "purpose": "harvest"})
	if status != http.StatusAccepted {
		t.Fatalf("start cancellable run: %d %s", status, body)
	}
	var cancellable workspace.DiscoveryRun
	if err := json.Unmarshal(body, &cancellable); err != nil {
		t.Fatal(err)
	}
	select {
	case <-blocking.started:
	case <-time.After(10 * time.Second):
		t.Fatal("provider leg did not start")
	}
	status, body = post(base+"/runs/"+cancellable.ID+"/cancellations", "", map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("cancel: %d %s", status, body)
	}
	cancelled := h.waitForRun(t, base+"/runs/"+cancellable.ID, func(run workspace.DiscoveryRun) bool {
		return run.Status != discovery.RunRunning
	})
	if cancelled.Status != discovery.RunCancelled {
		t.Fatalf("cancelled run status = %q", cancelled.Status)
	}
	status, body = post(base+"/runs/"+cancellable.ID+"/cancellations", "", map[string]any{})
	if status != http.StatusConflict {
		t.Fatalf("cancel finished run: %d %s", status, body)
	}
	status, body = post("/api/v1/research/workspaces/"+ws.ID+"/reviews/"+reviewID+"/corpus/discovery-runs",
		"stage-cancelled", map[string]any{"discovery_run_id": cancellable.ID})
	if status != http.StatusConflict {
		t.Fatalf("stage cancelled run: %d %s", status, body)
	}

	store.SetDiscoveryProviders(discoveryHTTPRegistry(
		discovery.Record{ProviderID: "W2", Title: "Review-scoped result", DOI: "10.1/two", Year: &year},
	))
	status, body = post(base+"/runs", "run-handoff", map[string]any{"scope": reviewScope, "purpose": "harvest"})
	if status != http.StatusAccepted {
		t.Fatalf("start handoff run: %d %s", status, body)
	}
	var handoff workspace.DiscoveryRun
	if err := json.Unmarshal(body, &handoff); err != nil {
		t.Fatal(err)
	}
	handoff = h.waitForRun(t, base+"/runs/"+handoff.ID, func(run workspace.DiscoveryRun) bool {
		return run.Status != discovery.RunRunning
	})
	status, body = post("/api/v1/research/workspaces/"+ws.ID+"/reviews/"+reviewID+"/corpus/discovery-runs",
		"stage-handoff", map[string]any{"discovery_run_id": handoff.ID, "label": "Harvest"})
	if status != http.StatusCreated {
		t.Fatalf("stage handoff: %d %s", status, body)
	}
	var source workspace.CorpusSource
	if err := json.Unmarshal(body, &source); err != nil || source.DiscoveryRunID != handoff.ID || source.RecordCount != 1 || source.Label != "Harvest" {
		t.Fatalf("staged source: %s %v", body, err)
	}
	if len(source.Records) != 1 || source.Records[0].Title == nil || *source.Records[0].Title != "Review-scoped result" ||
		source.Records[0].DOINormalized == nil || *source.Records[0].DOINormalized != "10.1/two" ||
		source.Records[0].Year == nil || *source.Records[0].Year != 2023 {
		t.Fatalf("staged records lost provider fields: %+v", source.Records)
	}
	status, body = post("/api/v1/research/workspaces/"+ws.ID+"/reviews/"+reviewID+"/corpus/discovery-runs",
		"stage-handoff", map[string]any{"discovery_run_id": handoff.ID, "label": "Harvest"})
	var replayedSource workspace.CorpusSource
	_ = json.Unmarshal(body, &replayedSource)
	if status != http.StatusCreated || replayedSource.ID != source.ID {
		t.Fatalf("stage replay: %d %s", status, body)
	}
	status, body = post("/api/v1/research/workspaces/"+ws.ID+"/reviews/"+reviewID+"/corpus/discovery-runs",
		"stage-draft", map[string]any{"discovery_run_id": run.ID})
	if status != http.StatusConflict {
		t.Fatalf("stage draft-scoped run: %d %s", status, body)
	}

	status, body = post(base+"/plans", "", map[string]any{"scope": scope, "purpose": "harvest"})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("draft harvest: %d %s", status, body)
	}
	status, body = post(base+"/plans", "", map[string]any{"scope": scope, "purpose": "exploratory", "providers": []string{"unknown"}})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("unknown provider: %d %s", status, body)
	}
	status, body = post(base+"/plans", "", map[string]any{
		"scope": scope, "purpose": "exploratory",
		"query": map[string]any{"concepts": []map[string]any{{"terms": []string{""}}}},
	})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid query: %d %s", status, body)
	}
	status, body = post(base+"/lookups", "", map[string]any{"provider": "openalex", "doi": "https://doi.org/10.1/TWO"})
	if status != http.StatusOK {
		t.Fatalf("lookup: %d %s", status, body)
	}
	var resolved discovery.Record
	if err := json.Unmarshal(body, &resolved); err != nil || resolved.Provider != "openalex" || resolved.DOI != "10.1/two" {
		t.Fatalf("resolved record: %s %v", body, err)
	}
	if status, body = post(base+"/lookups", "", map[string]any{"provider": "unknown", "doi": "10.1/one"}); status != http.StatusUnprocessableEntity {
		t.Fatalf("unknown lookup provider: %d %s", status, body)
	}
	if status, body = post(base+"/lookups", "", map[string]any{"provider": "openalex"}); status != http.StatusUnprocessableEntity {
		t.Fatalf("missing lookup DOI: %d %s", status, body)
	}

	status, body = post("/api/v1/research/workspaces/"+other.ID+"/discovery/plans", "", map[string]any{
		"scope": scope, "purpose": "exploratory",
	})
	if status != http.StatusNotFound {
		t.Fatalf("cross-workspace plan: %d %s", status, body)
	}
}
