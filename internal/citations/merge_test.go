package citations

import (
	"testing"

	"app/internal/discovery"
)

func TestNormalizeEndpointTrimsAndFoldsDOI(t *testing.T) {
	endpoint := normalizeEndpoint(discovery.CitationEndpoint{Provider: " openalex ", ProviderID: " W1 ", DOI: "https://doi.org/10.1/ONE"})
	want := discovery.CitationEndpoint{Provider: "openalex", ProviderID: "W1", DOI: "10.1/one"}
	if endpoint != want {
		t.Fatalf("endpoint = %+v, want %+v", endpoint, want)
	}
	doiOnly := normalizeEndpoint(discovery.CitationEndpoint{Provider: "crossref", DOI: "doi:10.1/TWO"})
	if doiOnly.ProviderID != "10.1/two" || doiOnly.DOI != "10.1/two" {
		t.Fatalf("DOI-only endpoint = %+v, want the DOI as provider identifier", doiOnly)
	}
}

func TestCandidateKeyUsesDOIThenTitleThenProviderIdentity(t *testing.T) {
	year := 2021
	cases := []struct {
		record discovery.Record
		want   string
	}{
		{discovery.Record{DOI: "https://doi.org/10.1/One", Title: "Ignored"}, "doi:10.1/one"},
		{discovery.Record{Title: "A Folded Title!", Year: &year}, "title:afoldedtitle|2021"},
		{discovery.Record{Provider: "p", ProviderID: "r1"}, "id\x1fp\x1fr1"},
		{discovery.Record{Provider: "p"}, ""},
	}
	for _, test := range cases {
		if got := candidateKey(test.record); got != test.want {
			t.Fatalf("candidateKey(%+v) = %q, want %q", test.record, got, test.want)
		}
	}
}

func TestSeedIndexMatchesDOIAndProviderIdentifier(t *testing.T) {
	index := newSeedIndex(
		[]discovery.Identifier{{DOI: "https://doi.org/10.1/SEED", ProviderID: "W1"}},
		[]string{"openalex", "crossref"},
	)
	for name, record := range map[string]discovery.Record{
		"DOI variant":         {DOI: "10.1/seed"},
		"provider identifier": {Provider: "openalex", ProviderID: "W1"},
		"other provider ID":   {Provider: "crossref", ProviderID: "W1"},
	} {
		if !index.matches(record) {
			t.Fatalf("%s: %+v was not recognized as a seed", name, record)
		}
	}
	for name, record := range map[string]discovery.Record{
		"unrequested provider": {Provider: "other", ProviderID: "W1"},
		"other identifier":     {Provider: "openalex", ProviderID: "W2"},
		"other DOI":            {DOI: "10.1/other"},
	} {
		if index.matches(record) {
			t.Fatalf("%s: %+v was mistaken for a seed", name, record)
		}
	}
}

func TestMergerMergesProvenanceAndDedupesEdges(t *testing.T) {
	merger := newMerger(nil, nil)
	first := LegRef{Provider: "first", Direction: discovery.DirectionBackward, Seed: discovery.Identifier{DOI: "10.1/seed"}}
	second := LegRef{Provider: "second", Direction: discovery.DirectionForward, Seed: discovery.Identifier{DOI: "10.1/seed"}}

	merger.addRecord(discovery.Record{DOI: "10.1/Shared", Title: "One"}, first)
	merger.addRecord(discovery.Record{DOI: "https://doi.org/10.1/shared", Title: "Two"}, second)
	merger.addRecord(discovery.Record{DOI: "10.1/shared", Title: "Three"}, first)
	if len(merger.candidates) != 1 {
		t.Fatalf("candidates = %+v, want one merged candidate", merger.candidates)
	}
	candidate := merger.candidates[0]
	if candidate.Record.Title != "One" || candidate.Merged != 2 || len(candidate.Legs) != 2 {
		t.Fatalf("candidate = %+v, want the first record, two merges and two distinct legs", candidate)
	}

	forward := LegRef{Provider: "forward", Direction: discovery.DirectionForward, Seed: discovery.Identifier{DOI: "10.1/seed"}}
	merger.addEdge(Edge{CitationEdge: citationEdge("z", "target"), Leg: first})
	merger.addEdge(Edge{CitationEdge: citationEdge("a", "target"), Leg: first})
	merger.addEdge(Edge{CitationEdge: citationEdge("z", "target"), Leg: second})
	merger.addEdge(Edge{CitationEdge: citationEdge("z", "target"), Leg: forward})
	candidates, edges := merger.finish()
	if len(candidates) != 1 || len(edges) != 3 {
		t.Fatalf("finished = %d candidates, %d edges; want one and three", len(candidates), len(edges))
	}
	if edges[0].From.ProviderID != "a" || edges[1].From.ProviderID != "z" || edges[2].From.ProviderID != "z" {
		t.Fatalf("edges = %+v, want sorted by direction and normalized endpoints", edges)
	}
	if edges[1].Leg != first {
		t.Fatalf("deduped edge kept leg %+v, want the first occurrence", edges[1].Leg)
	}
	if edges[2].Leg != second {
		t.Fatalf("forward edge kept leg %+v, want direction kept in the key", edges[2].Leg)
	}
}
