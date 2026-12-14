package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"app/internal/citations"
	"app/internal/discovery"
	"app/internal/workspace"
)

type featureBlockingCitationProvider struct {
	*discovery.Fake
	started chan struct{}
	once    sync.Once
}

func (p *featureBlockingCitationProvider) CitationPage(ctx context.Context, _ discovery.CitationRequest, _ discovery.Cursor, _ int) (discovery.CitationBatch, error) {
	p.once.Do(func() { close(p.started) })
	<-ctx.Done()
	return discovery.CitationBatch{}, ctx.Err()
}

func waitForChaseHTTP(t *testing.T, h *researchHTTP, path string) workspace.ChaseRun {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		status, body := h.request(t, "GET", path, "", headersFor(h, t))
		if status != http.StatusOK {
			t.Fatalf("poll chase: %d %s", status, body)
		}
		var run workspace.ChaseRun
		if err := json.Unmarshal(body, &run); err != nil {
			t.Fatal(err)
		}
		if run.Status != discovery.RunRunning {
			return run
		}
		if time.Now().After(deadline) {
			t.Fatalf("chase did not reach a terminal state: %s", body)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestResearchChaseHTTP(t *testing.T) {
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
	year := 2023
	openalex := discovery.NewFake()
	openalex.Key = "openalex"
	openalex.Label = "OpenAlex"
	openalex.CitationPages = map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {{Records: []discovery.Record{{ProviderID: "W1", Title: "Backward work", DOI: "10.1/back", Year: &year}}}},
		discovery.DirectionForward:  {{Records: []discovery.Record{{ProviderID: "W2", Title: "Forward work", DOI: "10.1/forward"}}}},
	}
	crossref := discovery.NewFake()
	crossref.Key = "crossref"
	crossref.Label = "Crossref"
	store.SetDiscoveryProviders(discovery.NewRegistry(openalex, crossref))
	ws, err := store.Create(ctx, actor, "chase-ws", "Chases")
	if err != nil {
		t.Fatal(err)
	}
	draft := discoveryHTTPDraft(t, store, actor, ws.ID)
	other, err := store.Create(ctx, "another-owner", "other-chase-ws", "Other")
	if err != nil {
		t.Fatal(err)
	}
	h := startResearchHTTP(t, store, actor)
	h.login(t)
	base := "/api/v1/research/workspaces/" + ws.ID + "/discovery/chases"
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

	request := map[string]any{
		"scope":       map[string]any{"kind": "draft", "id": draft.ID},
		"seeds":       []map[string]any{{"doi": "https://doi.org/10.1/SEED"}},
		"providers":   []string{"openalex"},
		"directions":  []string{"backward", "forward"},
		"per_leg_cap": 5, "limit": 10, "page_size": 2,
	}
	status, body := post(base, "chase-http-1", request)
	if status != http.StatusAccepted {
		t.Fatalf("start chase: %d %s", status, body)
	}
	var started workspace.ChaseRun
	if err := json.Unmarshal(body, &started); err != nil || started.ID == "" || started.Status != discovery.RunRunning {
		t.Fatalf("chase was not queued: %s %v", body, err)
	}
	run := waitForChaseHTTP(t, h, base+"/"+started.ID)
	if run.Status != citations.StatusSucceeded || run.LegCount != 2 || run.CandidateCount != 2 || run.EdgeCount != 2 ||
		run.ScopeDigest != draft.Digest || run.Options.Seeds[0].DOI != "10.1/seed" {
		t.Fatalf("unexpected chase: %+v", run)
	}

	status, body = get(base + "/" + run.ID + "/candidates?offset=0&limit=1")
	var candidatePage struct {
		Items  []citations.Candidate `json:"items"`
		Total  int                   `json:"total"`
		Offset int                   `json:"offset"`
		Limit  int                   `json:"limit"`
	}
	if err := json.Unmarshal(body, &candidatePage); err != nil || status != http.StatusOK ||
		len(candidatePage.Items) != 1 || candidatePage.Total != 2 || candidatePage.Offset != 0 || candidatePage.Limit != 1 {
		t.Fatalf("candidate page: %d %s %v", status, body, err)
	}
	status, body = get(base + "/" + run.ID + "/edges?offset=0&limit=2")
	var edgePage struct {
		Items []citations.Edge `json:"items"`
		Total int              `json:"total"`
	}
	if err := json.Unmarshal(body, &edgePage); err != nil || status != http.StatusOK || len(edgePage.Items) != 2 || edgePage.Total != 2 {
		t.Fatalf("edge page: %d %s %v", status, body, err)
	}
	if status, body = get(base + "/" + run.ID + "/candidates?limit=501"); status != http.StatusUnprocessableEntity {
		t.Fatalf("oversized candidate page: %d %s", status, body)
	}
	status, body = get(base + "/" + run.ID + "?content=0")
	var summary workspace.ChaseRun
	if err := json.Unmarshal(body, &summary); err != nil || status != http.StatusOK ||
		summary.CandidateCount != 2 || len(summary.Candidates) != 0 || len(summary.Edges) != 0 || len(summary.Legs) != 2 {
		t.Fatalf("chase summary: %d %s %v", status, body, err)
	}

	rawRequest, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	response, body := h.requestFull(t, "POST", base, string(rawRequest), map[string]string{
		"Origin": h.server.URL, "X-XSRF-TOKEN": h.csrf(t), "Content-Type": "application/json",
		"Idempotency-Key": "chase-http-1",
	})
	var replayed workspace.ChaseRun
	_ = json.Unmarshal(body, &replayed)
	if response.StatusCode != http.StatusOK || replayed.ID != run.ID || !replayed.Replayed {
		t.Fatalf("replay: %d %s", response.StatusCode, body)
	}
	if response.Header.Get("X-Idempotency-Replayed") != "true" {
		t.Fatalf("replay header missing: %v", response.Header)
	}
	changed := map[string]any{}
	for key, value := range request {
		changed[key] = value
	}
	changed["per_leg_cap"] = 6
	if status, body = post(base, "chase-http-1", changed); status != http.StatusConflict {
		t.Fatalf("changed payload: %d %s", status, body)
	}
	if status, body = post(base, "", request); status != http.StatusUnprocessableEntity {
		t.Fatalf("missing idempotency key: %d %s", status, body)
	}

	status, body = get(base)
	var listed struct {
		Items []workspace.ChaseRun `json:"items"`
	}
	if err := json.Unmarshal(body, &listed); err != nil || status != http.StatusOK || len(listed.Items) != 1 || listed.Items[0].ID != run.ID {
		t.Fatalf("list chases: %d %s %v", status, body, err)
	}
	status, body = post("/api/v1/research/workspaces/"+other.ID+"/discovery/chases", "chase-cross", request)
	if status != http.StatusNotFound {
		t.Fatalf("cross-workspace chase: %d %s", status, body)
	}

	blocking := &featureBlockingCitationProvider{Fake: discovery.NewFake(), started: make(chan struct{})}
	blocking.Key = "openalex"
	plainCrossref := discovery.NewFake()
	plainCrossref.Key = "crossref"
	store.SetDiscoveryProviders(discovery.NewRegistry(blocking, plainCrossref))
	reviewID, _, _ := confirmedReviewForCorpus(t, store, actor, ws.ID, "chase")
	status, body = post(base, "chase-cancel", map[string]any{
		"scope":     map[string]any{"kind": "review", "id": reviewID},
		"seeds":     []map[string]any{{"doi": "10.1/seed"}},
		"providers": []string{"openalex"},
	})
	if status != http.StatusAccepted {
		t.Fatalf("start cancellable chase: %d %s", status, body)
	}
	var cancellable workspace.ChaseRun
	if err := json.Unmarshal(body, &cancellable); err != nil {
		t.Fatal(err)
	}
	select {
	case <-blocking.started:
	case <-time.After(10 * time.Second):
		t.Fatal("citation leg did not start")
	}
	status, body = post(base+"/"+cancellable.ID+"/cancellations", "", map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("cancel: %d %s", status, body)
	}
	cancelled := waitForChaseHTTP(t, h, base+"/"+cancellable.ID)
	if cancelled.Status != citations.StatusCancelled {
		t.Fatalf("cancelled chase status = %q", cancelled.Status)
	}
	status, body = post(base+"/"+cancellable.ID+"/cancellations", "", map[string]any{})
	if status != http.StatusConflict {
		t.Fatalf("cancel finished chase: %d %s", status, body)
	}
}
