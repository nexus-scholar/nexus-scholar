package workspace

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"app/internal/citations"
	"app/internal/discovery"
)

func chaseFake(key string, pages map[string][]discovery.CitationBatch) *discovery.Fake {
	fake := discovery.NewFake()
	fake.Key = key
	fake.Label = key
	fake.CitationPages = pages
	return fake
}

func waitForChase(t *testing.T, s *Store, actor, workspaceID, runID string) ChaseRun {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		run, err := s.GetChaseRunSummary(context.Background(), actor, workspaceID, runID)
		if err != nil {
			t.Fatal(err)
		}
		if run.Status != discovery.RunRunning {
			return run
		}
		if time.Now().After(deadline) {
			t.Fatal("chase did not reach a terminal state")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type blockingChaseProvider struct {
	*discovery.Fake
	started chan struct{}
	once    sync.Once
}

func (p *blockingChaseProvider) CitationPage(ctx context.Context, _ discovery.CitationRequest, _ discovery.Cursor, _ int) (discovery.CitationBatch, error) {
	p.once.Do(func() { close(p.started) })
	<-ctx.Done()
	return discovery.CitationBatch{}, ctx.Err()
}

func TestChaseRunPersistsLegsEdgesCandidatesAndAudit(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	openalex := chaseFake("openalex", map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {{Records: []discovery.Record{{ProviderID: "W1", Title: "Shared", DOI: "10.1/shared"}}}},
	})
	crossref := chaseFake("crossref", map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {{Records: []discovery.Record{{ProviderID: "C1", Title: "Shared again", DOI: "https://doi.org/10.1/SHARED"}}}},
	})
	crossref.Capabilities.Citations = false
	s.SetDiscoveryProviders(discovery.NewRegistry(openalex, crossref))

	options := ChaseOptions{
		Scope:      DiscoveryScope{Kind: "draft", ID: d.ID},
		Seeds:      []discovery.Identifier{{DOI: "https://doi.org/10.1/SEED"}},
		Providers:  []string{"openalex", "crossref"},
		Directions: []string{discovery.DirectionBackward, discovery.DirectionForward},
		PageSize:   10,
	}
	run, err := s.StartChase(ctx, actor, w.ID, "chase-1", options)
	if err != nil {
		t.Fatal(err)
	}
	if run.ID == "" || run.Status != citations.StatusPartial || run.ScopeDigest != d.Digest || run.Purpose != chasePurpose {
		t.Fatalf("unexpected run: %+v", run)
	}
	if run.LegCount != 4 || len(run.Legs) != 4 {
		t.Fatalf("legs = %+v, want four persisted legs", run.Legs)
	}
	skipped := 0
	for _, leg := range run.Legs {
		if leg.Status == citations.LegSkipped {
			skipped++
			if leg.Provider != "crossref" || leg.Direction != discovery.DirectionForward || leg.SkipReason == "" {
				t.Fatalf("unexpected skipped leg: %+v", leg)
			}
		}
	}
	if skipped != 1 {
		t.Fatalf("skipped legs = %d, want the unsupported forward leg persisted", skipped)
	}
	if run.CandidateCount != 1 || len(run.Candidates) != 1 {
		t.Fatalf("candidates = %+v, want one merged candidate", run.Candidates)
	}
	if candidate := run.Candidates[0]; candidate.Merged != 1 || len(candidate.Legs) != 2 {
		t.Fatalf("candidate = %+v, want two-leg provenance and one merge", candidate)
	}
	if run.EdgeCount != 2 || len(run.Edges) != 2 {
		t.Fatalf("edges = %+v, want two persisted edges", run.Edges)
	}
	if run.AggregateStatus != citations.StatusPartial {
		t.Fatalf("aggregate status = %q", run.AggregateStatus)
	}

	summary, err := s.GetChaseRunSummary(ctx, actor, w.ID, run.ID)
	if err != nil || len(summary.Candidates) != 0 || len(summary.Edges) != 0 || len(summary.Legs) != 4 {
		t.Fatalf("summary = %+v %v", summary, err)
	}
	candidates, total, err := s.ListChaseCandidates(ctx, actor, w.ID, run.ID, 0, 1)
	if err != nil || total != 1 || len(candidates) != 1 || candidates[0].Identity() == "" {
		t.Fatalf("candidate page = %+v %d %v", candidates, total, err)
	}
	edges, total, err := s.ListChaseEdges(ctx, actor, w.ID, run.ID, 0, 1)
	if err != nil || total != 2 || len(edges) != 1 || edges[0].Leg.Provider == "" {
		t.Fatalf("edge page = %+v %d %v", edges, total, err)
	}
	runs, err := s.ListChases(ctx, actor, w.ID, d.ID)
	if err != nil || len(runs) != 1 || runs[0].ID != run.ID {
		t.Fatalf("list = %+v %v", runs, err)
	}
	if _, err := s.VerifyAudit(ctx, actor, w.ID); err != nil {
		t.Fatalf("chase broke the audit chain: %v", err)
	}

	replayed, err := s.StartChase(ctx, actor, w.ID, "chase-1", options)
	if err != nil || replayed.ID != run.ID || !replayed.Replayed {
		t.Fatalf("replay = %+v %v", replayed, err)
	}
	conflicting := options
	conflicting.PerLegCap = 3
	if _, err := s.StartChase(ctx, actor, w.ID, "chase-1", conflicting); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed payload was not refused: %v", err)
	}
}

func TestChaseRunRejectsTamperedContent(t *testing.T) {
	for _, tc := range []struct {
		name string
		sql  string
	}{
		{"candidate", `UPDATE chase_candidates SET record='{"provider_id":"W1","title":"Tampered"}'`},
		{"leg", `UPDATE chase_legs SET fetched=fetched+1`},
		{"edge", `UPDATE citation_edges SET from_endpoint='{"provider":"openalex","provider_id":"other"}'`},
		{"options", `UPDATE chase_runs SET options='{"scope":{"kind":"draft","id":"forged"},"seeds":[{"doi":"10.1/forged"}]}'`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, s, actor, w, d := acceptanceProtocolFixture(t)
			openalex := chaseFake("openalex", map[string][]discovery.CitationBatch{
				discovery.DirectionBackward: {{Records: []discovery.Record{{ProviderID: "W1", Title: "Original", DOI: "10.1/original"}}}},
			})
			s.SetDiscoveryProviders(discovery.NewRegistry(openalex))
			run, err := s.StartChase(ctx, actor, w.ID, "chase-tamper", ChaseOptions{
				Scope:     DiscoveryScope{Kind: "draft", ID: d.ID},
				Seeds:     []discovery.Identifier{{DOI: "10.1/seed"}},
				Providers: []string{"openalex"}, Directions: []string{discovery.DirectionBackward},
			})
			if err != nil || run.CandidateCount != 1 || run.EdgeCount != 1 {
				t.Fatalf("run: %+v %v", run, err)
			}
			db, err := s.draftDB(ctx, actor, w.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = db.ExecContext(ctx, tc.sql); err != nil {
				db.Close()
				t.Fatal(err)
			}
			db.Close()
			if _, err := s.GetChaseRun(ctx, actor, w.ID, run.ID); !errors.Is(err, ErrUnavailable) {
				t.Fatalf("tampered %s was trusted: %v", tc.name, err)
			}
		})
	}
}

func TestChaseRunCancelPersistsPartialResult(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	blocking := &blockingChaseProvider{Fake: discovery.NewFake(), started: make(chan struct{})}
	blocking.Key = "openalex"
	crossref := chaseFake("crossref", nil)
	s.SetDiscoveryProviders(discovery.NewRegistry(blocking, crossref))

	options := ChaseOptions{
		Scope:     DiscoveryScope{Kind: "draft", ID: d.ID},
		Seeds:     []discovery.Identifier{{DOI: "10.1/seed"}},
		Providers: []string{"openalex", "crossref"},
	}
	run, err := s.StartChaseAsync(ctx, actor, w.ID, "chase-cancel", options)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-blocking.started:
	case <-time.After(10 * time.Second):
		t.Fatal("citation leg did not start")
	}
	if _, err := s.StartChase(ctx, actor, w.ID, "chase-cancel", options); !errors.Is(err, ErrChaseRunActive) {
		t.Fatalf("active replay was not refused: %v", err)
	}
	replayed, err := s.StartChaseAsync(ctx, actor, w.ID, "chase-cancel", options)
	if err != nil || replayed.ID != run.ID || !replayed.Replayed || replayed.Status != discovery.RunRunning {
		t.Fatalf("async active replay = %+v %v", replayed, err)
	}
	if _, err := s.CancelChase(ctx, actor, w.ID, run.ID); err != nil {
		t.Fatal(err)
	}
	finished := waitForChase(t, s, actor, w.ID, run.ID)
	if finished.Status != citations.StatusCancelled || len(finished.Legs) != 1 || finished.Legs[0].FailureReason != "cancelled" {
		t.Fatalf("cancelled run = %+v", finished)
	}
	if _, err := s.CancelChase(ctx, actor, w.ID, run.ID); !errors.Is(err, ErrChaseRunNotRunning) {
		t.Fatalf("finished run was cancellable: %v", err)
	}
	if _, err := s.GetChaseRun(ctx, actor, w.ID, run.ID); err != nil {
		t.Fatalf("cancelled run digest was not readable: %v", err)
	}
	if _, err := s.VerifyAudit(ctx, actor, w.ID); err != nil {
		t.Fatalf("cancelled chase broke the audit chain: %v", err)
	}
}

func TestChaseRequiresOwnershipAndValidScope(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	s.SetDiscoveryProviders(discovery.NewRegistry(chaseFake("openalex", nil)))
	valid := ChaseOptions{
		Scope: DiscoveryScope{Kind: "draft", ID: d.ID},
		Seeds: []discovery.Identifier{{DOI: "10.1/seed"}},
	}
	if _, err := s.StartChase(ctx, "another-owner", w.ID, "chase-other", valid); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-actor chase was not refused: %v", err)
	}
	unknown := valid
	unknown.Scope = DiscoveryScope{Kind: "draft", ID: "DRF-00000000000000000000000000000000"}
	if _, err := s.StartChase(ctx, actor, w.ID, "chase-unknown", unknown); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown draft was not refused: %v", err)
	}
	preview, err := s.CreatePreview(ctx, actor, w.ID, d.ID, d.Revision)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := s.ConfirmDraft(ctx, actor, w.ID, d.ID, "confirm", preview.ID, preview.Fingerprint, preview.RequiredAcknowledgments)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartChase(ctx, actor, w.ID, "chase-confirmed-draft", valid); err == nil {
		t.Fatal("a confirmed draft was accepted as a chase scope")
	} else {
		var invalid *ChaseInvalid
		if !errors.As(err, &invalid) || invalid.Field != "scope.id" {
			t.Fatalf("confirmed draft refusal = %v", err)
		}
	}
	reviewed := valid
	reviewed.Scope = DiscoveryScope{Kind: "review", ID: receipt.ReviewID}
	run, err := s.StartChase(ctx, actor, w.ID, "chase-review", reviewed)
	if err != nil || run.ScopeDigest != receipt.Fingerprint {
		t.Fatalf("review chase = %+v %v", run, err)
	}

	for name, options := range map[string]ChaseOptions{
		"missing scope":      {Seeds: []discovery.Identifier{{DOI: "10.1/seed"}}},
		"unknown scope kind": {Scope: DiscoveryScope{Kind: "protocol", ID: d.ID}, Seeds: []discovery.Identifier{{DOI: "10.1/seed"}}},
		"no seeds":           {Scope: DiscoveryScope{Kind: "draft", ID: d.ID}},
		"empty seed":         {Scope: DiscoveryScope{Kind: "draft", ID: d.ID}, Seeds: []discovery.Identifier{{}}},
		"unknown provider":   {Scope: DiscoveryScope{Kind: "draft", ID: d.ID}, Seeds: []discovery.Identifier{{DOI: "10.1/seed"}}, Providers: []string{"missing"}},
		"bad direction":      {Scope: DiscoveryScope{Kind: "draft", ID: d.ID}, Seeds: []discovery.Identifier{{DOI: "10.1/seed"}}, Directions: []string{"sideways"}},
		"negative leg cap":   {Scope: DiscoveryScope{Kind: "draft", ID: d.ID}, Seeds: []discovery.Identifier{{DOI: "10.1/seed"}}, PerLegCap: -1},
		"inverted window":    {Scope: DiscoveryScope{Kind: "draft", ID: d.ID}, Seeds: []discovery.Identifier{{DOI: "10.1/seed"}}, FromYear: intPointer(2020), ToYear: intPointer(2010)},
	} {
		if _, err := s.StartChase(ctx, actor, w.ID, "chase-invalid-"+name, options); err == nil {
			t.Fatalf("%s was accepted", name)
		} else {
			var invalid *ChaseInvalid
			if !errors.As(err, &invalid) {
				t.Fatalf("%s error = %v, want ChaseInvalid", name, err)
			}
		}
	}
}

func intPointer(value int) *int { return &value }
