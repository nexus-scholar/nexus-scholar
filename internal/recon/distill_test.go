package recon

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"app/internal/discovery"
)

func distillPool(docs ...discovery.Record) Pool {
	return NewPool(Scope{Topic: "test", LineageID: "lin_test"}, docs)
}

func mustDistill(t *testing.T, pool Pool, options DistillOptions) Payload {
	t.Helper()
	payload, err := Distill(pool, options)
	if err != nil {
		t.Fatalf("Distill: %v", err)
	}
	return payload
}

func TestAnchoredTermFreqAndDOIs(t *testing.T) {
	payload := mustDistill(t, distillPool(
		testRecord(
			"10.1000/leafnet-a",
			"A Deep Learning Method for Crop Disease Detection",
			"We present an approach that performs crop disease detection on UAV images. The model is a visible-light CNN trained for real time inference in the field.",
		),
		testRecord(
			"10.1000/leafnet-b",
			"Disease Detection in Plant Leaves Using Deep Learning",
			"We propose a CNN baseline for disease detection in plant leaves and evaluate its robustness under varying illumination.",
		),
	), DistillOptions{})
	terms := map[string]MicroTerm{}
	for _, term := range payload.MicroTaxonomy {
		terms[term.Term] = term
	}
	wantDOIs := []string{"10.1000/leafnet-a", "10.1000/leafnet-b"}
	if got := terms["disease detection"]; got.Freq != 2 || !reflect.DeepEqual(got.AnchorDOIs, wantDOIs) {
		t.Fatalf("disease detection = %+v", got)
	}
	if got := terms["deep learning"]; got.Freq != 2 || !reflect.DeepEqual(got.AnchorDOIs, wantDOIs) {
		t.Fatalf("deep learning = %+v", got)
	}
	for _, term := range payload.MicroTaxonomy {
		if term.Freq != len(term.AnchorDOIs) || term.Freq < 1 {
			t.Fatalf("freq must equal distinct anchors: %+v", term)
		}
	}
}

func TestUnanchoredTermIsAbsent(t *testing.T) {
	payload := mustDistill(t, distillPool(
		testRecord("10.1000/leafnet-a", "Crop Disease Detection", "We study crop disease detection using a visible-light CNN."),
		testRecord("10.1000/leafnet-b", "Disease Detection in Plant Leaves", "We propose a CNN baseline for disease detection in plant leaves."),
		discovery.Record{Title: "Quantum Entanglement Teleportation", Abstract: "We teleport quantum states through entangled photon pairs across free-space channels."},
	), DistillOptions{})
	for _, term := range payload.MicroTaxonomy {
		for _, banned := range []string{"quantum", "entanglement", "teleport"} {
			if term.Term == banned || containsWord(term.Term, banned) {
				t.Fatalf("DOI-less record vocabulary leaked into taxonomy: %+v", term)
			}
		}
	}
	terms := map[string]MicroTerm{}
	for _, term := range payload.MicroTaxonomy {
		terms[term.Term] = term
	}
	if got := terms["disease detection"]; got.Freq != 2 || len(got.AnchorDOIs) != 2 {
		t.Fatalf("disease detection = %+v", got)
	}
}

func containsWord(term, word string) bool {
	for _, token := range strings.Fields(term) {
		if token == word {
			return true
		}
	}
	return false
}

func TestMetricsAndDatasetsObservedOnly(t *testing.T) {
	payload := mustDistill(t, distillPool(
		testRecord(
			"10.1000/bench-a",
			"Crop Disease Detection at Scale",
			"We evaluate the detection model with mAP@0.5 and report inference FPS over the PlantVillage collection.",
		),
	), DistillOptions{})
	if payload.Metrics["mAP"] < 1 || payload.Metrics["FPS"] < 1 {
		t.Fatalf("metrics = %v", payload.Metrics)
	}
	if payload.Datasets["PlantVillage"] < 1 {
		t.Fatalf("datasets = %v", payload.Datasets)
	}
}

func TestMetricsAndDatasetsAbsentWhenUnobserved(t *testing.T) {
	payload := mustDistill(t, distillPool(
		testRecord("10.1000/clean-a", "Greenhouse Tomato Cultivation", "We compare seasonal growth patterns under controlled temperature and humidity."),
		testRecord("10.1000/clean-b", "Leaf Sampling Protocol", "We detail a sampling procedure for phenotypic assessment of tomato leaves."),
	), DistillOptions{})
	if len(payload.Metrics) != 0 || len(payload.Datasets) != 0 {
		t.Fatalf("expected empty counts, got metrics=%v datasets=%v", payload.Metrics, payload.Datasets)
	}
}

func TestPassMetricVariantsMatch(t *testing.T) {
	payload := mustDistill(t, distillPool(
		testRecord("10.1000/code-a", "Code Repair Sampling", "We report pass_at_1 and pass_at_k on HumanEval."),
		testRecord("10.1000/code-b", "Decoder Sampling", "Greedy decoding is compared against pass@1 estimates."),
		testRecord("10.1000/code-c", "Unrelated Survey", "The pass runs in the corridor without issue."),
	), DistillOptions{})
	if payload.Metrics["pass@"] != 2 {
		t.Fatalf("pass@ = %d, want 2", payload.Metrics["pass@"])
	}
}

func TestDeterministicOutputAndSortedOrdering(t *testing.T) {
	pool := distillPool(
		testRecord(
			"10.1000/det-a",
			"Deep Learning Disease Detection",
			"We detect crop disease with deep learning and report mAP@0.5 on PlantVillage.",
		),
		testRecord("10.1000/det-b", "UAV-Based Crop Monitoring", "Drones capture field images for disease detection."),
	)
	first := mustDistill(t, pool, DistillOptions{})
	second := mustDistill(t, pool, DistillOptions{})
	firstJSON, err := first.CanonicalJSON()
	if err != nil {
		t.Fatal(err)
	}
	secondJSON, err := second.CanonicalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(firstJSON) != string(secondJSON) {
		t.Fatal("two runs over the same pool produced different bytes")
	}
	taxonomy := first.MicroTaxonomy
	for i := 1; i < len(taxonomy); i++ {
		previous, current := taxonomy[i-1], taxonomy[i]
		if previous.Freq < current.Freq || (previous.Freq == current.Freq && previous.Term > current.Term) {
			t.Fatalf("micro-taxonomy not sorted by (-freq, term): %+v then %+v", previous, current)
		}
	}
	schools := first.Schools
	for i := 1; i < len(schools); i++ {
		previous, current := schools[i-1], schools[i]
		if previous.N < current.N || (previous.N == current.N && previous.Label > current.Label) {
			t.Fatalf("schools not sorted by (-n, label): %+v then %+v", previous, current)
		}
	}
}

func TestEmptyPoolYieldsEmptyPayload(t *testing.T) {
	payload := mustDistill(t, distillPool(), DistillOptions{})
	if payload.LineageID != "lin_test" {
		t.Fatalf("lineage = %q", payload.LineageID)
	}
	if payload.Version != DistillerVersion || payload.LexiconVersion != DefaultLexiconVersion {
		t.Fatalf("versions = %q/%q", payload.Version, payload.LexiconVersion)
	}
	if len(payload.MicroTaxonomy) != 0 || len(payload.Metrics) != 0 || len(payload.Datasets) != 0 ||
		len(payload.Schools) != 0 || len(payload.Topics) != 0 || payload.QEI != nil {
		t.Fatalf("empty pool payload = %+v", payload)
	}
}

func TestMissingOrDOILessDocsDoNotCrash(t *testing.T) {
	payload := mustDistill(t, NewPool(Scope{}, nil), DistillOptions{})
	if len(payload.MicroTaxonomy) != 0 || len(payload.Metrics) != 0 || len(payload.Schools) != 0 {
		t.Fatalf("empty payload = %+v", payload)
	}
	noAnchors := mustDistill(t, distillPool(
		discovery.Record{Title: "disease detection", Abstract: "disease detection"},
		discovery.Record{DOI: "10.1000/x", Title: "", Abstract: ""},
	), DistillOptions{})
	if len(noAnchors.MicroTaxonomy) != 0 {
		t.Fatalf("expected no anchored terms, got %+v", noAnchors.MicroTaxonomy)
	}
}

func TestSchoolsHeuristicDetectsTwoSchools(t *testing.T) {
	payload := mustDistill(t, distillPool(
		testRecord("10.1000/uav", "UAV Crop Monitoring with Drones", "We survey field stress with drones and a visible-light camera."),
		testRecord("10.1000/llm", "Large Language Models for Code Repair", "We fine-tune an LLM on HumanEval to repair broken tests."),
	), DistillOptions{})
	byLabel := map[string]School{}
	for _, school := range payload.Schools {
		byLabel[school.Label] = school
	}
	if len(byLabel) != 2 || byLabel["UAV/drone"].N != 1 || byLabel["language model/LLM"].N != 1 {
		t.Fatalf("schools = %+v", payload.Schools)
	}
	if !reflect.DeepEqual(byLabel["UAV/drone"].AnchorDOIs, []string{"10.1000/uav"}) {
		t.Fatalf("UAV anchors = %v", byLabel["UAV/drone"].AnchorDOIs)
	}
}

// ---------------------------------------------------------------------------
// topics layer
// ---------------------------------------------------------------------------

func topicRecord(doi string, topics ...TopicEntry) TopicRecord {
	return TopicRecord{DOI: doi, Topics: topics}
}

func score(value float64) *float64 { return &value }

func TestTopicsLayerEmptyWhenPoolHasNoTopics(t *testing.T) {
	payload := mustDistill(t, distillPool(testRecord("10.1000/a", "A Study", "disease detection.")), DistillOptions{})
	if len(payload.Topics) != 0 {
		t.Fatalf("topics = %+v, want empty", payload.Topics)
	}
}

func TestTopicsAggregationMathAndPerDocMax(t *testing.T) {
	topics := []TopicRecord{
		topicRecord("10.1000/b",
			TopicEntry{DisplayName: "Computer vision", Score: score(0.8)},
			TopicEntry{DisplayName: "Computer vision", Score: score(0.6)},
			TopicEntry{DisplayName: "Edge AI", Score: score(0.9)},
		),
		topicRecord("10.1000/a",
			TopicEntry{DisplayName: "Computer vision", Score: score(0.5)},
			TopicEntry{DisplayName: "Edge AI"},
		),
	}
	payload := mustDistill(t, distillPool(
		testRecord("10.1000/a", "A", "x"),
		testRecord("10.1000/b", "B", "y"),
	), DistillOptions{Topics: topics})
	byLabel := map[string]Topic{}
	for _, topic := range payload.Topics {
		byLabel[topic.Label] = topic
	}
	cv := byLabel["Computer vision"]
	if cv.N != 2 || !reflect.DeepEqual(cv.AnchorDOIs, []string{"10.1000/a", "10.1000/b"}) || cv.Score == nil || *cv.Score != 0.65 {
		t.Fatalf("Computer vision = %+v", cv)
	}
	edge := byLabel["Edge AI"]
	if edge.N != 2 || edge.Score == nil || *edge.Score != 0.9 {
		t.Fatalf("Edge AI = %+v", edge)
	}
}

func TestTopicsRequireDOIAnchor(t *testing.T) {
	payload := mustDistill(t, distillPool(
		discovery.Record{Title: "No DOI", Abstract: "abstract."},
		testRecord("10.1000/a", "A", "x"),
	), DistillOptions{Topics: []TopicRecord{
		topicRecord("", TopicEntry{DisplayName: "Ghost topic", Score: score(1.0)}),
		topicRecord("10.1000/a", TopicEntry{DisplayName: "Ghost topic", Score: score(1.0)}),
	}})
	if len(payload.Topics) != 1 || payload.Topics[0].N != 1 ||
		!reflect.DeepEqual(payload.Topics[0].AnchorDOIs, []string{"10.1000/a"}) {
		t.Fatalf("topics = %+v", payload.Topics)
	}
}

func TestTopicsScoreNoneWhenNeverScored(t *testing.T) {
	payload := mustDistill(t, distillPool(
		testRecord("10.1000/b", "B", "y"),
		testRecord("10.1000/a", "A", "x"),
	), DistillOptions{Topics: []TopicRecord{
		topicRecord("10.1000/a", TopicEntry{DisplayName: "Untitled topic"}),
		topicRecord("10.1000/b", TopicEntry{DisplayName: "Untitled topic"}),
	}})
	want := []Topic{{Label: "Untitled topic", N: 2, AnchorDOIs: []string{"10.1000/a", "10.1000/b"}}}
	if !reflect.DeepEqual(payload.Topics, want) {
		t.Fatalf("topics = %+v, want %+v", payload.Topics, want)
	}
}

func TestTopicsScoreFoldsIntoZeroDefault(t *testing.T) {
	payload := mustDistill(t, distillPool(testRecord("10.1000/a", "A", "x")), DistillOptions{Topics: []TopicRecord{
		topicRecord("10.1000/a",
			TopicEntry{DisplayName: "Negative", Score: score(-0.5)},
			TopicEntry{DisplayName: "Zero", Score: score(0)},
		),
	}})
	byLabel := map[string]Topic{}
	for _, topic := range payload.Topics {
		byLabel[topic.Label] = topic
	}
	for _, label := range []string{"Negative", "Zero"} {
		topic := byLabel[label]
		if topic.Score == nil || *topic.Score != 0 {
			t.Fatalf("%s score = %v, want 0", label, topic.Score)
		}
	}
}

func TestTopicsSkipEmptyDisplayName(t *testing.T) {
	payload := mustDistill(t, distillPool(testRecord("10.1000/a", "A", "x")), DistillOptions{Topics: []TopicRecord{
		topicRecord("10.1000/a",
			TopicEntry{DisplayName: "", Score: score(1.0)},
			TopicEntry{DisplayName: "Real topic", Score: score(0.7)},
		),
	}})
	if len(payload.Topics) != 1 || payload.Topics[0].Label != "Real topic" {
		t.Fatalf("topics = %+v", payload.Topics)
	}
}

func TestTopicsLayerDeterministicAndSorted(t *testing.T) {
	pool := distillPool(
		testRecord("10.1000/a", "A", "x"),
		testRecord("10.1000/b", "B", "y"),
		testRecord("10.1000/c", "C", "z"),
	)
	topics := []TopicRecord{
		topicRecord("10.1000/a",
			TopicEntry{DisplayName: "Alpha topic", Score: score(0.9)},
			TopicEntry{DisplayName: "Beta topic", Score: score(0.4)},
		),
		topicRecord("10.1000/b", TopicEntry{DisplayName: "Alpha topic", Score: score(0.7)}),
		topicRecord("10.1000/c", TopicEntry{DisplayName: "Gamma topic", Score: score(0.6)}),
	}
	first := mustDistill(t, pool, DistillOptions{Topics: topics})
	second := mustDistill(t, pool, DistillOptions{Topics: topics})
	if !reflect.DeepEqual(first.Topics, second.Topics) {
		t.Fatal("topic layer is not deterministic")
	}
	for i := 1; i < len(first.Topics); i++ {
		previous, current := first.Topics[i-1], first.Topics[i]
		if previous.N < current.N || (previous.N == current.N && previous.Label > current.Label) {
			t.Fatalf("topics not sorted by (-n, label): %+v then %+v", previous, current)
		}
	}
	want := Topic{Label: "Alpha topic", N: 2, Score: score(0.8), AnchorDOIs: []string{"10.1000/a", "10.1000/b"}}
	if !reflect.DeepEqual(first.Topics[0], want) {
		t.Fatalf("topics[0] = %+v, want %+v", first.Topics[0], want)
	}
}

// ---------------------------------------------------------------------------
// Query Echo Index
// ---------------------------------------------------------------------------

func TestQEIAbsentWithoutQueryText(t *testing.T) {
	pool := distillPool(testRecord("10.1000/qe-0", "Edge Inference", "edge inference edge."))
	if mustDistill(t, pool, DistillOptions{}).QEI != nil {
		t.Fatal("qei must be absent when no query text is given")
	}
}

func TestQEIPromptEchoFailsTheGate(t *testing.T) {
	pool := distillPool(testRecord("10.1000/qe-1", "Edge Inference Study", "edge inference edge."))
	payload := mustDistill(t, pool, DistillOptions{QueryText: stringPointer("edge inference")})
	if payload.QEI == nil || *payload.QEI != 1.0 || *payload.QEI <= 0.3 {
		t.Fatalf("qei = %v, want 1.0", payload.QEI)
	}
}

func TestQEIFieldVocabularyPassesTheGate(t *testing.T) {
	pool := distillPool(testRecord("10.1000/qe-2", "Orchard Canopy Survey", "We count trees with fixed-wing drones and visible-light cameras."))
	payload := mustDistill(t, pool, DistillOptions{QueryText: stringPointer("edge inference")})
	if payload.QEI == nil || *payload.QEI != 0.0 {
		t.Fatalf("qei = %v, want 0.0", payload.QEI)
	}
}

func TestQEIPartialOverlapIsAFraction(t *testing.T) {
	pool := distillPool(
		testRecord("10.1000/qe-3", "Edge Inference", "edge inference."),
		testRecord("10.1000/qe-4", "Yield Monitoring", "we measure canopy temperature."),
	)
	payload := mustDistill(t, pool, DistillOptions{QueryText: stringPointer("edge inference")})
	if payload.QEI == nil || *payload.QEI <= 0 || *payload.QEI >= 1 {
		t.Fatalf("qei = %v, want a fraction", payload.QEI)
	}
}

func TestQEIStopwordOnlyOrEmptyQueryIsZero(t *testing.T) {
	pool := distillPool(testRecord("10.1000/qe-5", "Edge", "edge inference edge."))
	for _, query := range []string{"", "  ", "a study of the"} {
		payload := mustDistill(t, pool, DistillOptions{QueryText: stringPointer(query)})
		if payload.QEI == nil || *payload.QEI != 0 {
			t.Fatalf("qei(%q) = %v, want 0", query, payload.QEI)
		}
	}
}

func TestQEINeverCountsTermsPastTheTopTen(t *testing.T) {
	records := make([]discovery.Record, 0, 12)
	for i := 0; i < 12; i++ {
		suffix := fmt.Sprintf("%02d", i)
		records = append(records, testRecord(
			"10.1000/qe-"+suffix,
			"Doc "+suffix,
			"word"+suffix+" only.",
		))
	}
	payload := mustDistill(t, distillPool(records...), DistillOptions{QueryText: stringPointer("word8")})
	if payload.QEI == nil || *payload.QEI != 0 {
		t.Fatalf("qei = %v, want 0 (word8 is past the top-10 window)", payload.QEI)
	}
}

func stringPointer(value string) *string { return &value }

// ---------------------------------------------------------------------------
// golden pool from the pinned Python oracle
// ---------------------------------------------------------------------------

type goldenFixture struct {
	QueryText      string        `json:"query_text"`
	LineageID      string        `json:"lineage_id"`
	Docs           []goldenDoc   `json:"docs"`
	Expected       goldenPayload `json:"expected"`
	ExpectedDigest string        `json:"expected_digest"`
}

type goldenDoc struct {
	DOI      *string      `json:"doi"`
	Provider string       `json:"provider"`
	Title    string       `json:"title"`
	Abstract string       `json:"abstract"`
	Year     *int         `json:"year"`
	Topics   []TopicEntry `json:"topics"`
}

type goldenPayload struct {
	MicroTaxonomy []MicroTerm    `json:"micro_taxonomy"`
	Metrics       map[string]int `json:"metrics"`
	Datasets      map[string]int `json:"datasets"`
	Schools       []School       `json:"schools"`
	Topics        []Topic        `json:"topics"`
	QEI           *float64       `json:"qei"`
}

func TestDistillMatchesPinnedOracleGoldenPool(t *testing.T) {
	raw, err := os.ReadFile("testdata/distill_golden.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fixture goldenFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	records := make([]discovery.Record, 0, len(fixture.Docs))
	topics := make([]TopicRecord, 0, len(fixture.Docs))
	for _, doc := range fixture.Docs {
		doi := ""
		if doc.DOI != nil {
			doi = *doc.DOI
		}
		records = append(records, discovery.Record{
			Provider: doc.Provider, DOI: doi, Title: doc.Title, Abstract: doc.Abstract,
			Year: doc.Year, Authors: []string{},
		})
		if len(doc.Topics) > 0 {
			topics = append(topics, TopicRecord{DOI: doi, Topics: doc.Topics})
		}
	}
	pool := NewPool(Scope{Topic: "golden", LineageID: fixture.LineageID}, records)
	payload := mustDistill(t, pool, DistillOptions{QueryText: &fixture.QueryText, Topics: topics})

	actual := goldenPayload{
		MicroTaxonomy: payload.MicroTaxonomy,
		Metrics:       payload.Metrics,
		Datasets:      payload.Datasets,
		Schools:       payload.Schools,
		Topics:        payload.Topics,
		QEI:           payload.QEI,
	}
	actualJSON, err := CanonicalJSON(actual)
	if err != nil {
		t.Fatal(err)
	}
	expectedJSON, err := CanonicalJSON(fixture.Expected)
	if err != nil {
		t.Fatal(err)
	}
	if string(actualJSON) != string(expectedJSON) {
		t.Fatalf("distillation differs from the oracle\n got: %s\nwant: %s", actualJSON, expectedJSON)
	}
	digest, err := payload.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if digest != fixture.ExpectedDigest {
		t.Fatalf("payload digest = %s, want %s", digest, fixture.ExpectedDigest)
	}
}

func TestPayloadDigestIsStable(t *testing.T) {
	pool := distillPool(
		testRecord("10.1000/a", "Grape Disease Detection", "We detect disease with deep learning."),
		testRecord("10.1000/b", "UAV Monitoring", "Drones capture vineyard images."),
	)
	query := "grape disease detection"
	first := mustDistill(t, pool, DistillOptions{QueryText: &query})
	second := mustDistill(t, pool, DistillOptions{QueryText: &query})
	if !reflect.DeepEqual(first, second) {
		t.Fatal("distillation is not deterministic")
	}
	firstDigest, err := first.Digest()
	if err != nil {
		t.Fatal(err)
	}
	secondDigest, err := second.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if firstDigest != secondDigest {
		t.Fatalf("digest changed between runs: %s != %s", firstDigest, secondDigest)
	}
	if len(firstDigest) != len("sha256:")+64 {
		t.Fatalf("unexpected digest format: %s", firstDigest)
	}
	other := mustDistill(t, pool, DistillOptions{})
	otherDigest, err := other.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if otherDigest == firstDigest {
		t.Fatal("the qei option must change the payload digest")
	}
}
