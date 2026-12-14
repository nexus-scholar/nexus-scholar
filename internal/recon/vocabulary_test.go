package recon

import (
	"reflect"
	"testing"

	"app/internal/discovery"
)

func TestReportConceptsCountsAndSuggestions(t *testing.T) {
	pool := lexiconPool(
		lexiconDoc("10.1/a", "Grape disease detection with drones", "We detect grape disease with multispectral imagery."),
		lexiconDoc("10.1/b", "Vineyard irrigation", "Grape disease detection improves yield; multispectral sensors help."),
		discovery.Record{Title: "grape disease detection, no DOI"},
		lexiconDoc("10.1/c", "Bird migration", "Seasonal routes of passerines."),
	)
	reports := ReportConcepts(pool, []Concept{{
		Concept:  "grape disease detection",
		Synonyms: []string{"vineyard blight"},
	}}, "draft")
	if len(reports) != 1 {
		t.Fatalf("reports = %+v", reports)
	}
	report := reports[0]
	if report.Concept != "grape disease detection" || report.Source != "draft" || report.AnchoredIn != 2 {
		t.Fatalf("report = %+v", report)
	}
	if len(report.Terms) != 2 {
		t.Fatalf("terms = %+v", report.Terms)
	}
	if got := report.Terms[0]; got.ObservedIn != 2 || !reflect.DeepEqual(got.AnchorDOIs, []string{"10.1/a", "10.1/b"}) {
		t.Fatalf("concept term = %+v", got)
	}
	if got := report.Terms[1]; got.Term != "vineyard blight" || got.ObservedIn != 0 || len(got.AnchorDOIs) != 0 {
		t.Fatalf("synonym term = %+v", got)
	}
	if len(report.Suggestions) != 1 || report.Suggestions[0].Term != "multispectral" || report.Suggestions[0].ObservedIn != 2 {
		t.Fatalf("suggestions = %+v", report.Suggestions)
	}
}

func TestReportConceptsExcludesRelatedTerms(t *testing.T) {
	pool := lexiconPool(
		lexiconDoc("10.1/a", "Grape disease detection", "grape disease detection grape"),
		lexiconDoc("10.1/b", "Grape disease detection", "grape disease detection grape"),
	)
	reports := ReportConcepts(pool, []Concept{{Concept: "grape"}}, "draft")
	for _, suggestion := range reports[0].Suggestions {
		if termsRelated(suggestion.Term, "grape") {
			t.Fatalf("related term suggested: %+v", suggestion)
		}
	}
}

func TestReportConceptsSuggestionLimitAndOrder(t *testing.T) {
	vocabulary := "alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo lima"
	pool := lexiconPool(
		lexiconDoc("10.1/a", "Grape disease detection", vocabulary),
		lexiconDoc("10.1/b", "Grape disease detection", vocabulary),
	)
	reports := ReportConcepts(pool, []Concept{{Concept: "grape disease detection"}}, "suggested")
	suggestions := reports[0].Suggestions
	if len(suggestions) != SuggestionLimit {
		t.Fatalf("suggestions = %d, want %d", len(suggestions), SuggestionLimit)
	}
	for i := 1; i < len(suggestions); i++ {
		previous, current := suggestions[i-1], suggestions[i]
		if previous.ObservedIn < current.ObservedIn ||
			(previous.ObservedIn == current.ObservedIn && previous.Term > current.Term) {
			t.Fatalf("suggestions not sorted by (-observed_in, term): %+v then %+v", previous, current)
		}
	}
	if suggestions[0].Term != "alpha" {
		t.Fatalf("suggestions[0] = %+v", suggestions[0])
	}
}

func TestSeedCandidatesRanksAnchorsAndKeepsMetadata(t *testing.T) {
	year := 2023
	pool := NewPool(Scope{LineageID: "lin_seeds"}, []discovery.Record{
		{Provider: "openalex", DOI: "10.1/a", Title: "Alpha", Abstract: "alpha concept", Year: &year},
		{Provider: "crossref", DOI: "10.1/b", Title: "Beta", Abstract: "alpha concept"},
		{Provider: "arxiv", DOI: "10.1/c", Title: "Gamma"},
	})
	directions := []Direction{{Label: "dir one", AnchorDOIs: []string{"10.1/a"}}}
	seeds := SeedCandidates(pool, directions, []string{"alpha concept", "gamma concept"})
	if len(seeds) != 2 {
		t.Fatalf("seeds = %+v", seeds)
	}
	if seeds[0].DOI != "10.1/a" || len(seeds[0].Anchors.Directions) != 1 || len(seeds[0].Anchors.Concepts) != 1 {
		t.Fatalf("first seed = %+v", seeds[0])
	}
	if seeds[0].Year == nil || *seeds[0].Year != 2023 || seeds[0].Provider != "openalex" {
		t.Fatalf("metadata lost: %+v", seeds[0])
	}
	if seeds[1].DOI != "10.1/b" || len(seeds[1].Anchors.Directions) != 0 || len(seeds[1].Anchors.Concepts) != 1 {
		t.Fatalf("second seed = %+v", seeds[1])
	}
}

func TestSeedCandidatesTieBreakByTitle(t *testing.T) {
	pool := lexiconPool(
		lexiconDoc("10.1/z", "Zulu", "shared concept"),
		lexiconDoc("10.1/a", "Alpha", "shared concept"),
	)
	seeds := SeedCandidates(pool, nil, []string{"shared concept"})
	if len(seeds) != 2 || seeds[0].Title != "Alpha" || seeds[1].Title != "Zulu" {
		t.Fatalf("seeds = %+v", seeds)
	}
}
