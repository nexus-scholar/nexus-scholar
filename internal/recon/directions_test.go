package recon

import (
	"reflect"
	"strings"
	"testing"
)

var groundedDOIs = []string{"10.1000/g1", "10.1000/g2", "10.1000/g3"}

func microTerm(term string, freq int, dois ...string) MicroTerm {
	return MicroTerm{Term: term, Freq: freq, AnchorDOIs: dois}
}

func directionLabels(directions []Direction) []string {
	labels := make([]string, len(directions))
	for i, direction := range directions {
		labels[i] = direction.Label
	}
	return labels
}

func TestGroundedDirectionsRequireTwoAnchors(t *testing.T) {
	terms := []MicroTerm{
		microTerm("one-shot term", 1, "10.1000/x"),
		microTerm("grape disease detection", 3, groundedDOIs...),
	}
	directions := GroundedDirections(terms)
	if len(directions) != 1 || directions[0].Label != "grape disease detection" {
		t.Fatalf("directions = %+v", directions)
	}
	if len(directions[0].AnchorDOIs) != 3 {
		t.Fatalf("anchors = %v", directions[0].AnchorDOIs)
	}
	for _, direction := range directions {
		if len(direction.AnchorDOIs) < MinDirectionAnchors {
			t.Fatalf("unanchored direction: %+v", direction)
		}
	}
}

func TestGroundedNoDirectionWhenPoolEmpty(t *testing.T) {
	if got := GroundedDirections(nil); len(got) != 0 {
		t.Fatalf("directions = %+v, want none", got)
	}
}

func TestGroundedSparsePoolMergesTermsToKeepTwoAnchors(t *testing.T) {
	lonely := []MicroTerm{
		microTerm("crop row detection", 1, "10.1000/x"),
		microTerm("canopy closure", 1, "10.1000/y"),
	}
	directions := GroundedDirections(lonely)
	if len(directions) != 1 {
		t.Fatalf("directions = %+v", directions)
	}
	if !reflect.DeepEqual(directions[0].AnchorDOIs, []string{"10.1000/x", "10.1000/y"}) {
		t.Fatalf("anchors = %v", directions[0].AnchorDOIs)
	}
}

func TestJunkTermLabelFilterTable(t *testing.T) {
	for _, junk := range []string{
		"11 kcal mol",
		"2024",
		"reduces default probability",
		"62nd annual meeting",
		"computational linguistics volume",
		" proceedings of the workshop",
		"",
	} {
		if !JunkTermLabel(junk) {
			t.Errorf("JunkTermLabel(%q) = false, want true", junk)
		}
	}
	for _, clean := range []string{
		"grape disease detection",
		"pancreatic ductal adenocarcinoma",
		"vision-language-action vla models",
		"credit risk assessment",
		"3D segmentation",
		"covid-19",
	} {
		if JunkTermLabel(clean) {
			t.Errorf("JunkTermLabel(%q) = true, want false", clean)
		}
	}
}

func TestDirectionsFilterNumericAndVerbFragments(t *testing.T) {
	terms := []MicroTerm{
		microTerm("11 kcal mol", 2, "10.1000/a", "10.1000/b"),
		microTerm("reduces default probability", 2, "10.1000/c", "10.1000/d"),
		microTerm("interatomic potentials mlips", 4, groundedDOIs[0], groundedDOIs[1]),
	}
	if got := directionLabels(GroundedDirections(terms)); !reflect.DeepEqual(got, []string{"interatomic potentials mlips"}) {
		t.Fatalf("labels = %v", got)
	}
}

func TestDirectionsSurfaceDistinctFamiliesOverSynonymDuplicates(t *testing.T) {
	doisA := []string{"10.1000/fa1", "10.1000/fa2", "10.1000/fa3", "10.1000/fa4"}
	doisV := []string{"10.1000/fv1", "10.1000/fv2", "10.1000/fv3", "10.1000/fv4"}
	doisC := []string{"10.1000/fc1", "10.1000/fc2"}
	terms := []MicroTerm{
		microTerm("large language models", 2, doisA...),
		microTerm("vision-language-action vla models", 4, doisV...),
		microTerm("large language model", 4, doisA...),
		microTerm("citation accuracy", 4, doisC...),
	}
	want := []string{"large language model", "vision-language-action vla models", "citation accuracy"}
	if got := directionLabels(GroundedDirections(terms)); !reflect.DeepEqual(got, want) {
		t.Fatalf("labels = %v, want %v", got, want)
	}
}

func TestDirectionsIdentityWhenNoFamilyOverlap(t *testing.T) {
	terms := []MicroTerm{
		microTerm("middle term", 3, groundedDOIs...),
		microTerm("top tier term", 5, "10.1000/t1", "10.1000/t2"),
		microTerm("lower term", 1, "10.1000/f1", "10.1000/f2"),
		microTerm("higher ranked", 4, "10.1000/h1", "10.1000/h2"),
	}
	want := []string{"top tier term", "higher ranked", "middle term"}
	if got := directionLabels(GroundedDirections(terms)); !reflect.DeepEqual(got, want) {
		t.Fatalf("labels = %v, want %v", got, want)
	}
}

func TestDirectionsPluralNormalizationMergesModelVariants(t *testing.T) {
	terms := []MicroTerm{
		microTerm("large language model", 4, groundedDOIs[:2]...),
		microTerm("vision language models", 4, groundedDOIs[1:]...),
		microTerm("vision-language-action vla models", 4, "10.1000/v1", "10.1000/v2"),
		microTerm("grounded citation accuracy", 2, "10.1000/g1", "10.1000/g2"),
	}
	want := []string{"large language model", "vision-language-action vla models", "grounded citation accuracy"}
	if got := directionLabels(GroundedDirections(terms)); !reflect.DeepEqual(got, want) {
		t.Fatalf("labels = %v, want %v", got, want)
	}
}

func TestSameDirectionFamilyRules(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"large language model", "large language models", true},
		{"large language model", "vision language models", true},
		{"self-regulated learning srl", "learning analytics dashboards", false},
		{"vision-language-action vla models", "large language models", false},
		{"credit risk", "credit risk assessment", true},
		{"boxes", "box", true},
	}
	for _, test := range cases {
		if got := SameDirectionFamily(test.a, test.b); got != test.want {
			t.Errorf("SameDirectionFamily(%q, %q) = %v, want %v", test.a, test.b, got, test.want)
		}
	}
}

func TestSelectDiverseDirectionsRespectsLimitAndOrder(t *testing.T) {
	candidates := []MicroTerm{
		microTerm("alpha", 3),
		microTerm("beta", 2),
		microTerm("gamma", 1),
	}
	if got := directionLabelsFromTerms(SelectDiverseDirections(candidates, 2)); !reflect.DeepEqual(got, []string{"alpha", "beta"}) {
		t.Fatalf("selected = %v", got)
	}
	if got := SelectDiverseDirections(candidates, 0); got != nil {
		t.Fatalf("limit 0 selected %v", got)
	}
}

func directionLabelsFromTerms(terms []MicroTerm) []string {
	labels := make([]string, len(terms))
	for i, term := range terms {
		labels[i] = term.Term
	}
	return labels
}

func TestGroundedSparsePoolTruncatesMergedLabel(t *testing.T) {
	long := strings.Repeat("alpha ", 20) + "omega"
	directions := GroundedDirections([]MicroTerm{
		microTerm(long, 1, "10.1000/x"),
		microTerm("canopy closure", 1, "10.1000/y"),
	})
	if len(directions) != 1 {
		t.Fatalf("directions = %+v", directions)
	}
	if got := len([]rune(directions[0].Label)); got != 80 {
		t.Fatalf("label length = %d, want 80", got)
	}
	if len(directions[0].AnchorDOIs) != 2 {
		t.Fatalf("anchors = %v", directions[0].AnchorDOIs)
	}
}

func TestGroundedDefaultConceptsDropVenueAndNoiseTerms(t *testing.T) {
	terms := []MicroTerm{
		microTerm("grape disease detection", 6, groundedDOIs...),
		microTerm("62nd annual meeting", 4, "10.1000/v1", "10.1000/v2"),
		microTerm("on-device inference", 3, "10.1000/o1", "10.1000/o2"),
	}
	defaults := GroundedDefaultConcepts(terms, "grape disease detection")
	if len(defaults) != 2 || defaults[0] != "grape disease detection" || defaults[1] != "on-device inference" {
		t.Fatalf("defaults = %v", defaults)
	}
	for _, value := range defaults {
		if value == "62nd annual meeting" {
			t.Fatal("venue noise leaked into default concepts")
		}
	}
}

func TestGroundedDefaultConceptsRequiresTwoAnchors(t *testing.T) {
	terms := []MicroTerm{
		microTerm("single anchor", 2, "10.1000/only"),
		microTerm("two anchors", 2, "10.1000/a", "10.1000/b"),
	}
	defaults := GroundedDefaultConcepts(terms, "")
	if !reflect.DeepEqual(defaults, []string{"two anchors"}) {
		t.Fatalf("defaults = %v", defaults)
	}
}
