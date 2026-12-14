package recon

import (
	"reflect"
	"testing"

	"app/internal/discovery"
)

func TestTermOccursIgnoresCaseHyphensAndNeedsWholeWords(t *testing.T) {
	if !TermOccurs("weed detection", "On-device WEED-detection pipelines") {
		t.Fatal("expected a case- and hyphen-insensitive match")
	}
	if TermOccurs("weed detection", "seaweed detections") {
		t.Fatal("substring inside larger words must not match")
	}
	if TermOccurs("", "anything") {
		t.Fatal("an empty term never occurs")
	}
	if !TermOccurs("crop disease", "crop-disease detection") {
		t.Fatal("hyphen should be a word separator")
	}
	if !TermOccurs("grape detection", "grape (detection)") {
		t.Fatal("punctuation should be a word separator")
	}
}

func TestTermOccursUsesFullCaseFolding(t *testing.T) {
	cases := []struct{ term, text string }{
		{"strasse", "Straße"},
		{"weiss", "WEISS"},
		{"fi", "ﬁ"},
		{"ffi", "ﬃ"},
		{"st", "ﬅ"},
	}
	for _, test := range cases {
		if !TermOccurs(test.term, test.text) {
			t.Errorf("TermOccurs(%q, %q) = false, want true", test.term, test.text)
		}
	}
}

func TestNormalizeTermPadsAndSeparates(t *testing.T) {
	if got, want := NormalizeTerm("  Grape-Disease  Detection! "), " grape disease detection "; got != want {
		t.Fatalf("NormalizeTerm = %q, want %q", got, want)
	}
	if got, want := NormalizeTerm("café"), " caf "; got != want {
		t.Fatalf("NormalizeTerm(café) = %q, want %q", got, want)
	}
}

func TestTermEvidenceCountsDistinctDOIBearingRecords(t *testing.T) {
	pool := testPool(
		discovery.Record{DOI: "10.1/a", Title: "Weed detection"},
		discovery.Record{DOI: "10.1/b", Title: "Birds"},
		discovery.Record{Title: "weed detection, no DOI"},
		discovery.Record{DOI: "10.1/a", Abstract: "weed detection again"},
	)
	got := TermEvidence(pool, "weed detection")
	want := Evidence{Hits: 4, ObservedIn: 1, AnchorDOIs: []string{"10.1/a"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("TermEvidence = %+v, want %+v", got, want)
	}
}

func TestTermEvidenceHitsAreNotEvidence(t *testing.T) {
	pool := testPool(
		discovery.Record{DOI: "10.1/a", Title: "Bird migration over the Sahara"},
	)
	got := TermEvidence(pool, "quantum error correction")
	if got.Hits != 1 || got.ObservedIn != 0 || len(got.AnchorDOIs) != 0 {
		t.Fatalf("unrelated record anchored the term: %+v", got)
	}
}

func TestTermEvidenceAbstractAnchorsAndDOIsAreSorted(t *testing.T) {
	pool := testPool(
		discovery.Record{DOI: "10.9/z", Title: "x", Abstract: "grape disease detection"},
		discovery.Record{DOI: "10.1/a", Title: "Grape disease detection", Abstract: ""},
	)
	got := TermEvidence(pool, "grape disease detection")
	if got.ObservedIn != 2 {
		t.Fatalf("observed_in = %d, want 2", got.ObservedIn)
	}
	want := []string{"10.1/a", "10.9/z"}
	if !reflect.DeepEqual(got.AnchorDOIs, want) {
		t.Fatalf("anchor DOIs = %v, want %v", got.AnchorDOIs, want)
	}
}
