package citations

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"app/internal/discovery"
)

func newFake(key string) *discovery.Fake {
	fake := discovery.NewFake()
	fake.Key = key
	return fake
}

func newEngine(providers ...discovery.Provider) *discovery.Engine {
	return discovery.NewEngine(discovery.NewRegistry(providers...))
}

func seedIdentifier(doi string) discovery.Identifier {
	return discovery.Identifier{DOI: doi}
}

func intPointer(value int) *int { return &value }

func legFor(result Result, provider, direction string, anchor discovery.Identifier) (LegResult, bool) {
	for _, leg := range result.Legs {
		if leg.Provider == provider && leg.Direction == direction && leg.Seed == anchor {
			return leg, true
		}
	}
	return LegResult{}, false
}

func candidateFor(result Result, doi string) (Candidate, bool) {
	for _, candidate := range result.Candidates {
		if discovery.NormalizeDOI(candidate.Record.DOI) == discovery.NormalizeDOI(doi) {
			return candidate, true
		}
	}
	return Candidate{}, false
}

func citationEdge(from, to string) discovery.CitationEdge {
	return discovery.CitationEdge{
		From: discovery.CitationEndpoint{Provider: "graph", ProviderID: from},
		To:   discovery.CitationEndpoint{Provider: "graph", ProviderID: to},
	}
}

// plainProvider is a search-only adapter: it never implements CitationProvider.
type plainProvider struct {
	key          string
	capabilities discovery.Capabilities
}

func (p *plainProvider) Describe() discovery.Descriptor {
	return discovery.Descriptor{
		Key: p.key, Label: p.key, Version: "test-v1", Available: true,
		Purposes:   []string{discovery.PurposeHarvest},
		Credential: "not_required", Capabilities: p.capabilities,
	}
}

func (p *plainProvider) Translate(query discovery.Query) (discovery.TranslatedQuery, error) {
	return discovery.TranslatedQuery{Provider: p.key, Query: query.Boolean()}, nil
}

func (p *plainProvider) Fetch(context.Context, discovery.TranslatedQuery, discovery.Cursor, int) (discovery.Batch, error) {
	return discovery.Batch{}, nil
}

// failingCitation fails a chosen call so a leg can fail after it already read a page.
type failingCitation struct {
	*discovery.Fake
	failAt int
	calls  int
	err    error
}

func (f *failingCitation) CitationPage(ctx context.Context, request discovery.CitationRequest, cursor discovery.Cursor, size int) (discovery.CitationBatch, error) {
	f.calls++
	if f.calls == f.failAt {
		return discovery.CitationBatch{}, f.err
	}
	return f.Fake.CitationPage(ctx, request, cursor, size)
}

// blockingCitation signals that it started and then waits for cancellation.
type blockingCitation struct {
	*discovery.Fake
	started chan struct{}
}

func (b *blockingCitation) CitationPage(ctx context.Context, _ discovery.CitationRequest, _ discovery.Cursor, _ int) (discovery.CitationBatch, error) {
	close(b.started)
	<-ctx.Done()
	return discovery.CitationBatch{}, ctx.Err()
}

func TestRunValidatesOptions(t *testing.T) {
	engine := newEngine(newFake("fake"))
	for name, options := range map[string]Options{
		"no seeds":         {},
		"empty seed":       {Seeds: []discovery.Identifier{{}}},
		"unknown provider": {Seeds: []discovery.Identifier{seedIdentifier("10.1/x")}, Providers: []string{"missing"}},
		"bad direction":    {Seeds: []discovery.Identifier{seedIdentifier("10.1/x")}, Directions: []string{"sideways"}},
		"negative leg cap": {Seeds: []discovery.Identifier{seedIdentifier("10.1/x")}, PerLegCap: -1},
		"inverted window":  {Seeds: []discovery.Identifier{seedIdentifier("10.1/x")}, FromYear: intPointer(2020), ToYear: intPointer(2010)},
	} {
		if _, err := Run(context.Background(), engine, options); err == nil {
			t.Fatalf("%s: invalid options were accepted", name)
		}
	}
	if _, err := Run(context.Background(), nil, Options{Seeds: []discovery.Identifier{seedIdentifier("10.1/x")}}); err == nil {
		t.Fatal("a nil engine was accepted")
	}
}

func TestRunSkipsUnsupportedProvidersAndDirections(t *testing.T) {
	capable := newFake("capable")
	backwardOnly := newFake("backward-only")
	backwardOnly.Capabilities.Citations = false
	plain := &plainProvider{key: "plain", capabilities: discovery.Capabilities{References: true, Citations: true}}
	disabled := newFake("disabled")
	disabled.Available = false
	disabled.Disabled = "offline"
	anchor := seedIdentifier("10.1/seed")

	result, err := Run(context.Background(), newEngine(capable, backwardOnly, plain, disabled), Options{
		Seeds:      []discovery.Identifier{anchor},
		Providers:  []string{"capable", "backward-only", "plain", "disabled"},
		Directions: []string{discovery.DirectionForward},
	})
	if err != nil {
		t.Fatal(err)
	}
	for provider, want := range map[string]string{
		"capable":       "",
		"backward-only": "does not support forward",
		"plain":         "does not implement citation reads",
		"disabled":      "offline",
	} {
		leg, ok := legFor(result, provider, discovery.DirectionForward, anchor)
		if !ok {
			t.Fatalf("missing leg for %s", provider)
		}
		if want == "" {
			if leg.Status != LegComplete {
				t.Fatalf("%s leg = %+v, want complete", provider, leg)
			}
			continue
		}
		if leg.Status != LegSkipped || !strings.Contains(leg.SkipReason, want) {
			t.Fatalf("%s leg = %+v, want a skip containing %q", provider, leg, want)
		}
	}
	if result.Status != StatusPartial {
		t.Fatalf("aggregate status = %q, want partial", result.Status)
	}
}

func TestRunReadsBothDirections(t *testing.T) {
	fake := newFake("fake")
	fake.CitationPages = map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {{Records: []discovery.Record{{Title: "Back", DOI: "10.1/back"}}}},
		discovery.DirectionForward:  {{Records: []discovery.Record{{Title: "Forward", DOI: "10.1/forward"}}}},
	}
	result, err := Run(context.Background(), newEngine(fake), Options{Seeds: []discovery.Identifier{seedIdentifier("10.1/seed")}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Legs) != 2 || len(result.Candidates) != 2 || len(result.Edges) != 2 {
		t.Fatalf("result = %+v, want two legs, candidates and edges", result)
	}
	directions := map[string]bool{}
	for _, leg := range result.Legs {
		if leg.Status != LegComplete {
			t.Fatalf("leg = %+v, want complete", leg)
		}
		directions[leg.Direction] = true
	}
	for _, edge := range result.Edges {
		directions[edge.Leg.Direction] = true
	}
	if !directions[discovery.DirectionBackward] || !directions[discovery.DirectionForward] {
		t.Fatalf("directions = %+v, want both", directions)
	}
	if result.Status != StatusSucceeded {
		t.Fatalf("aggregate status = %q, want succeeded", result.Status)
	}
}

func TestRunCoversEverySeedProviderDirection(t *testing.T) {
	first := newFake("first")
	first.CitationPages = map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {{Records: []discovery.Record{
			{Title: "Shared", DOI: "10.1/shared"},
			{Title: "First only", DOI: "10.1/first"},
		}}},
	}
	second := newFake("second")
	second.CitationPages = map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {{Records: []discovery.Record{
			{Title: "Shared", DOI: "10.1/shared"},
			{Title: "Second only", DOI: "10.1/second"},
		}}},
	}
	seeds := []discovery.Identifier{seedIdentifier("10.1/seed-a"), seedIdentifier("10.1/seed-b")}
	result, err := Run(context.Background(), newEngine(first, second), Options{
		Seeds: seeds, Directions: []string{discovery.DirectionBackward},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Legs) != 4 {
		t.Fatalf("legs = %d, want 2 seeds x 2 providers", len(result.Legs))
	}
	shared, ok := candidateFor(result, "10.1/shared")
	if !ok || len(shared.Legs) != 4 || shared.Merged != 3 {
		t.Fatalf("shared candidate = %+v, want four legs and three merges", shared)
	}
	for _, doi := range []string{"10.1/first", "10.1/second"} {
		candidate, ok := candidateFor(result, doi)
		if !ok || len(candidate.Legs) != 2 {
			t.Fatalf("%s candidate = %+v, want two legs", doi, candidate)
		}
	}
	if result.Status != StatusSucceeded {
		t.Fatalf("aggregate status = %q, want succeeded", result.Status)
	}
}

func TestRunPagesWithContinuation(t *testing.T) {
	total := 2
	fake := newFake("fake")
	fake.CitationPages = map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {
			{Records: []discovery.Record{{Title: "One", DOI: "10.1/one"}}, HasMore: true, Next: discovery.Cursor{Offset: 1}, Total: &total},
			{Records: []discovery.Record{{Title: "Two", DOI: "10.1/two"}}},
		},
	}
	result, err := Run(context.Background(), newEngine(fake), Options{
		Seeds: []discovery.Identifier{seedIdentifier("10.1/seed")}, Directions: []string{discovery.DirectionBackward},
	})
	if err != nil {
		t.Fatal(err)
	}
	leg := result.Legs[0]
	if leg.Status != LegComplete || leg.Fetched != 2 || leg.ReportedTotal == nil || *leg.ReportedTotal != 2 {
		t.Fatalf("leg = %+v, want a complete two-record read with total 2", leg)
	}
	if len(result.Candidates) != 2 {
		t.Fatalf("candidates = %d, want both pages staged", len(result.Candidates))
	}
}

func TestRunStopsAtPerLegCap(t *testing.T) {
	fake := newFake("fake")
	fake.CitationPages = map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {{
			Records: []discovery.Record{
				{Title: "One", DOI: "10.1/one"},
				{Title: "Two", DOI: "10.1/two"},
				{Title: "Three", DOI: "10.1/three"},
			},
			HasMore: true, Next: discovery.Cursor{Offset: 1},
		}},
	}
	result, err := Run(context.Background(), newEngine(fake), Options{
		Seeds: []discovery.Identifier{seedIdentifier("10.1/seed")}, Directions: []string{discovery.DirectionBackward},
		PerLegCap: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	leg := result.Legs[0]
	if leg.Status != LegCapped || leg.CapSource != CapPerLeg || leg.Fetched != 2 || !leg.Capped || leg.Cap != 2 {
		t.Fatalf("leg = %+v, want a per-leg capped read of 2", leg)
	}
	if len(result.Candidates) != 2 {
		t.Fatalf("candidates = %d, want the two accepted records", len(result.Candidates))
	}
}

func TestRunStopsAtGlobalCapAcrossLegs(t *testing.T) {
	fake := newFake("fake")
	fake.CitationPages = map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {{Records: []discovery.Record{{Title: "A", DOI: "10.1/a"}, {Title: "B", DOI: "10.1/b"}}}},
		discovery.DirectionForward:  {{Records: []discovery.Record{{Title: "C", DOI: "10.1/c"}, {Title: "D", DOI: "10.1/d"}}}},
	}
	seeds := []discovery.Identifier{seedIdentifier("10.1/seed-a"), seedIdentifier("10.1/seed-b")}
	result, err := Run(context.Background(), newEngine(fake), Options{
		Seeds: seeds, Directions: []string{discovery.DirectionBackward, discovery.DirectionForward},
		GlobalCap: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Legs) != 4 {
		t.Fatalf("legs = %d, want four", len(result.Legs))
	}
	if leg := result.Legs[0]; leg.Status != LegComplete || leg.Fetched != 2 {
		t.Fatalf("first leg = %+v, want complete with two records", leg)
	}
	if leg := result.Legs[1]; leg.Status != LegCapped || leg.CapSource != CapGlobal || leg.Fetched != 1 {
		t.Fatalf("second leg = %+v, want the global cap after one record", leg)
	}
	for _, leg := range result.Legs[2:] {
		if leg.Status != LegCapped || leg.CapSource != CapGlobal || leg.Fetched != 0 {
			t.Fatalf("later leg = %+v, want a zero-record global cap", leg)
		}
	}
	if len(result.Candidates) != 3 {
		t.Fatalf("candidates = %d, want exactly the global cap", len(result.Candidates))
	}
	if result.Status != StatusPartial {
		t.Fatalf("aggregate status = %q, want partial", result.Status)
	}
}

func TestRunNeverCreditsABoundedProviderAsComplete(t *testing.T) {
	fake := newFake("fake")
	fake.CitationPages = map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {
			{Records: []discovery.Record{{Title: "One", DOI: "10.1/one"}}, HasMore: true, Next: discovery.Cursor{Offset: 1}, Bounded: true},
			{Records: []discovery.Record{{Title: "Two", DOI: "10.1/two"}}, Capped: true},
		},
	}
	result, err := Run(context.Background(), newEngine(fake), Options{
		Seeds: []discovery.Identifier{seedIdentifier("10.1/seed")}, Directions: []string{discovery.DirectionBackward},
	})
	if err != nil {
		t.Fatal(err)
	}
	leg := result.Legs[0]
	if leg.Status != LegCapped || leg.CapSource != CapProviderBound || !leg.Bounded || !leg.Capped || leg.Fetched != 2 {
		t.Fatalf("leg = %+v, want a bounded provider never credited as complete", leg)
	}
	if result.Status != StatusPartial {
		t.Fatalf("aggregate status = %q, want partial", result.Status)
	}
}

func TestRunKeepsAFailedLegFromStoppingOthers(t *testing.T) {
	bad := newFake("bad")
	bad.CitationErr = errors.New("upstream exploded")
	good := newFake("good")
	good.CitationPages = map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {{Records: []discovery.Record{{Title: "Good", DOI: "10.1/good"}}}},
	}
	result, err := Run(context.Background(), newEngine(bad, good), Options{
		Seeds:     []discovery.Identifier{seedIdentifier("10.1/seed")},
		Providers: []string{"bad", "good"}, Directions: []string{discovery.DirectionBackward},
	})
	if err != nil {
		t.Fatal(err)
	}
	badLeg, _ := legFor(result, "bad", discovery.DirectionBackward, seedIdentifier("10.1/seed"))
	if badLeg.Status != LegFailed || badLeg.Error == nil || !strings.Contains(badLeg.FailureReason, "upstream exploded") {
		t.Fatalf("bad leg = %+v, want an isolated failure", badLeg)
	}
	goodLeg, _ := legFor(result, "good", discovery.DirectionBackward, seedIdentifier("10.1/seed"))
	if goodLeg.Status != LegComplete {
		t.Fatalf("good leg = %+v, want complete", goodLeg)
	}
	if len(result.Candidates) != 1 || result.Status != StatusPartial {
		t.Fatalf("result = %+v, want one candidate and a partial status", result)
	}
}

func TestRunKeepsRecordsFromAPartiallyReadLeg(t *testing.T) {
	fake := newFake("fake")
	fake.CitationPages = map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {
			{Records: []discovery.Record{{Title: "One", DOI: "10.1/one"}}, HasMore: true, Next: discovery.Cursor{Offset: 1}},
			{},
		},
	}
	provider := &failingCitation{Fake: fake, failAt: 2, err: errors.New("second page exploded")}
	result, err := Run(context.Background(), newEngine(provider), Options{
		Seeds: []discovery.Identifier{seedIdentifier("10.1/seed")}, Directions: []string{discovery.DirectionBackward},
	})
	if err != nil {
		t.Fatal(err)
	}
	leg := result.Legs[0]
	if leg.Status != LegPartial || leg.Fetched != 1 || leg.Error == nil {
		t.Fatalf("leg = %+v, want a partial read that kept its first page", leg)
	}
	if len(result.Candidates) != 1 {
		t.Fatalf("candidates = %d, want the partial page staged", len(result.Candidates))
	}
}

func TestRunNeverStagesSeedsAsCandidates(t *testing.T) {
	anchor := discovery.Identifier{DOI: "10.1/seed", ProviderID: "seed-provider-id"}
	fake := newFake("fake")
	fake.CitationPages = map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {{Records: []discovery.Record{
			{Title: "Seed by DOI", DOI: "https://doi.org/10.1/SEED", ProviderID: "other-id"},
			{Title: "Seed by provider ID", ProviderID: "seed-provider-id"},
			{Title: "New", DOI: "10.1/new"},
		}}},
	}
	result, err := Run(context.Background(), newEngine(fake), Options{
		Seeds: []discovery.Identifier{anchor}, Directions: []string{discovery.DirectionBackward},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Candidates) != 1 || discovery.NormalizeDOI(result.Candidates[0].Record.DOI) != "10.1/new" {
		t.Fatalf("candidates = %+v, want only the new record", result.Candidates)
	}
	if !strings.Contains(strings.Join(result.Legs[0].Warnings, " "), "matched chase seeds") {
		t.Fatalf("warnings = %+v, want the seed exclusion recorded", result.Legs[0].Warnings)
	}
	if result.Excluded != 2 {
		t.Fatalf("excluded = %d, want the two seed records", result.Excluded)
	}
	// Edges stay a graph of everything the provider returned; only the
	// candidate list excludes seeds.
	if len(result.Edges) != 3 {
		t.Fatalf("edges = %+v, want every reported edge", result.Edges)
	}
	found := false
	for _, edge := range result.Edges {
		if edge.To.DOI == "10.1/new" {
			found = true
		}
	}
	if !found {
		t.Fatalf("edges = %+v, want the edge to the staged record", result.Edges)
	}
}

func TestRunMergesDuplicateCandidatesAcrossLegs(t *testing.T) {
	first := newFake("first")
	first.CitationPages = map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {{Records: []discovery.Record{{Title: "Shared", DOI: "10.1/shared"}}}},
	}
	second := newFake("second")
	second.CitationPages = map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {{Records: []discovery.Record{{Title: "Shared Again", DOI: "https://doi.org/10.1/SHARED"}}}},
	}
	result, err := Run(context.Background(), newEngine(first, second), Options{
		Seeds: []discovery.Identifier{seedIdentifier("10.1/seed")}, Directions: []string{discovery.DirectionBackward},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Candidates) != 1 {
		t.Fatalf("candidates = %+v, want one merged candidate", result.Candidates)
	}
	candidate := result.Candidates[0]
	if candidate.Merged != 1 || len(candidate.Legs) != 2 || candidate.Record.Title != "Shared" {
		t.Fatalf("candidate = %+v, want the first record with merged provenance", candidate)
	}
}

func TestRunOrdersEdgesDeterministically(t *testing.T) {
	fake := newFake("fake")
	fake.CitationPages = map[string][]discovery.CitationBatch{
		discovery.DirectionBackward: {
			{
				Records: []discovery.Record{{Title: "One", DOI: "10.1/one"}},
				Edges:   []discovery.CitationEdge{citationEdge("z", "target"), citationEdge("a", "target")},
				HasMore: true, Next: discovery.Cursor{Offset: 1},
			},
			{
				Records: []discovery.Record{{Title: "Two", DOI: "10.1/two"}},
				Edges:   []discovery.CitationEdge{citationEdge("m", "target")},
			},
		},
	}
	options := Options{Seeds: []discovery.Identifier{seedIdentifier("10.1/seed")}, Directions: []string{discovery.DirectionBackward}}
	first, err := Run(context.Background(), newEngine(fake), options)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Run(context.Background(), newEngine(fake), options)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Edges, second.Edges) || !reflect.DeepEqual(first.Candidates, second.Candidates) {
		t.Fatalf("repeated runs differ:\n%+v\n%+v", first, second)
	}
	if len(first.Edges) != 3 {
		t.Fatalf("edges = %+v, want three", first.Edges)
	}
	want := []string{"a", "m", "z"}
	for i, edge := range first.Edges {
		if edge.From.ProviderID != want[i] {
			t.Fatalf("edge %d = %+v, want source %q", i, edge, want[i])
		}
		if i > 0 && first.Edges[i-1].key() > edge.key() {
			t.Fatalf("edges are not ordered at %d: %q > %q", i, first.Edges[i-1].key(), edge.key())
		}
	}
}

func TestRunCancelsInFlight(t *testing.T) {
	blocking := &blockingCitation{Fake: newFake("blocking"), started: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	type outcome struct {
		result Result
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := Run(ctx, newEngine(blocking), Options{Seeds: []discovery.Identifier{seedIdentifier("10.1/seed")}})
		done <- outcome{result: result, err: err}
	}()
	<-blocking.started
	cancel()
	got := <-done
	if !errors.Is(got.err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", got.err)
	}
	if got.result.Status != StatusCancelled {
		t.Fatalf("status = %q, want cancelled", got.result.Status)
	}
	if len(got.result.Legs) != 1 || got.result.Legs[0].FailureReason != "cancelled" {
		t.Fatalf("legs = %+v, want the interrupted leg recorded", got.result.Legs)
	}
}

func TestRunReturnsCancellationBeforeStarting(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err := Run(ctx, newEngine(newFake("fake")), Options{Seeds: []discovery.Identifier{seedIdentifier("10.1/seed")}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if result.Status != StatusCancelled || len(result.Legs) != 0 {
		t.Fatalf("result = %+v, want a cancelled result with no legs", result)
	}
}

func TestRunKeepsAnUnresolvableSeedOutOfFailedLegs(t *testing.T) {
	fake := newFake("fake")
	fake.CitationErr = &discovery.ProviderError{Provider: "fake", Code: discovery.CodeNotFound, Message: "no such work"}
	result, err := Run(context.Background(), newEngine(fake), Options{
		Seeds: []discovery.Identifier{seedIdentifier("10.1/missing")}, Directions: []string{discovery.DirectionBackward},
	})
	if err != nil {
		t.Fatal(err)
	}
	leg := result.Legs[0]
	if leg.Status != LegSkipped || !strings.Contains(leg.SkipReason, "seed could not be resolved") || leg.Error != nil {
		t.Fatalf("leg = %+v, want an unresolved seed reported as a skip", leg)
	}
	if result.Status != StatusSkipped {
		t.Fatalf("aggregate status = %q, want skipped", result.Status)
	}
}
