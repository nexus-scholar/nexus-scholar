package recon

import (
	"math"
	"strings"
	"testing"
)

func approx(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-4 {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func gateTopic(n int, label string) Topic {
	return Topic{Label: label, N: n, Score: score(0.9), AnchorDOIs: []string{}}
}

func TestEmptyAnchorMapIsVacuouslyAnchored(t *testing.T) {
	if got := ComputeAPR(map[string][]string{}); got != 1.0 {
		t.Fatalf("APR = %v, want 1.0", got)
	}
	if got, err := AssertAPR(map[string][]string{}, 1.0); err != nil || got != 1.0 {
		t.Fatalf("AssertAPR = %v, %v", got, err)
	}
}

func TestAllTermsAnchoredScoresOne(t *testing.T) {
	anchored := map[string][]string{
		"grape disease detection": {"10.1000/a", "10.1000/b"},
		"vineyard blight":         {"10.1000/c"},
	}
	if got := ComputeAPR(anchored); got != 1.0 {
		t.Fatalf("APR = %v, want 1.0", got)
	}
	if got, err := AssertAPR(anchored, 1.0); err != nil || got != 1.0 {
		t.Fatalf("AssertAPR = %v, %v", got, err)
	}
}

func TestUnanchoredKeysLowerTheRate(t *testing.T) {
	anchored := map[string][]string{
		"grape disease detection": {"10.1000/a"},
		"phantom concept":         {},
		"ghost synonym":           nil,
	}
	if got := ComputeAPR(anchored); math.Abs(got-1.0/3) > 1e-9 {
		t.Fatalf("APR = %v, want 1/3", got)
	}
	_, err := AssertAPR(anchored, 1.0)
	if err == nil || !strings.Contains(err.Error(), "APR 0.3333 < required threshold 1.0000") {
		t.Fatalf("error = %v", err)
	}
}

func TestZeroAnchorsScoresZero(t *testing.T) {
	anchored := map[string][]string{"a": {}, "b": nil, "c": {}}
	if got := ComputeAPR(anchored); got != 0.0 {
		t.Fatalf("APR = %v, want 0", got)
	}
	_, err := AssertAPR(map[string][]string{"a": {}}, 0.5)
	if err == nil || !strings.Contains(err.Error(), "APR 0.0000") {
		t.Fatalf("error = %v", err)
	}
}

func TestLowerThresholdAcceptsPartial(t *testing.T) {
	anchored := map[string][]string{"a": {"10.1000/a"}, "b": {}}
	got, err := AssertAPR(anchored, 0.5)
	if err != nil || got != 0.5 {
		t.Fatalf("AssertAPR = %v, %v", got, err)
	}
}

func TestAPRObservedMeasuresOccurrenceNotHits(t *testing.T) {
	evidence := map[string]Evidence{
		"weed detection": {Hits: 25, ObservedIn: 9, AnchorDOIs: []string{"10.1/a"}},
		"surface codes":  {Hits: 1, ObservedIn: 0, AnchorDOIs: []string{}},
	}
	if got := ComputeAPRObserved(evidence); got != 0.5 {
		t.Fatalf("observed APR = %v, want 0.5", got)
	}
	if got := ComputeAPRObserved(map[string]Evidence{}); got != 1.0 {
		t.Fatalf("empty observed APR = %v, want 1.0", got)
	}
}

func TestPoolSufficiencyThresholdAndLabels(t *testing.T) {
	if PoolThinFloor != 12 {
		t.Fatalf("PoolThinFloor = %d, want 12", PoolThinFloor)
	}
	for _, n := range []int{0, 1, 8, 11} {
		gate := ComputePoolSufficiency(n)
		if gate.Label != "thin" || gate.Sufficient || gate.NDocs != n {
			t.Fatalf("gate(%d) = %+v", n, gate)
		}
	}
	for _, n := range []int{12, 13, 25} {
		gate := ComputePoolSufficiency(n)
		if gate.Label != "sufficient" || !gate.Sufficient {
			t.Fatalf("gate(%d) = %+v", n, gate)
		}
	}
	if ComputePoolSufficiency(12).Threshold != PoolThinFloor {
		t.Fatal("threshold not reported")
	}
}

func TestTopicPurityEmptyIsIndeterminateNotZero(t *testing.T) {
	gate := ComputeTopicPurity(nil)
	if gate.Label != "indeterminate" || gate.Purity != nil || gate.Top1Share != nil ||
		gate.Top3Share != nil || gate.NTopics != 0 {
		t.Fatalf("gate = %+v", gate)
	}
	if gate.Threshold != TopicCoherenceTop3Share {
		t.Fatalf("threshold = %v", gate.Threshold)
	}
}

func TestTopicPurityAllZeroCountsIsIndeterminate(t *testing.T) {
	gate := ComputeTopicPurity([]Topic{gateTopic(0, "A"), gateTopic(0, "B")})
	if gate.Label != "indeterminate" || gate.Purity != nil {
		t.Fatalf("gate = %+v", gate)
	}
}

func TestTopicPurityCoherentWhenTop3Dominate(t *testing.T) {
	topics := []Topic{
		gateTopic(1, "F"), gateTopic(5, "A"), gateTopic(1, "E"),
		gateTopic(4, "B"), gateTopic(3, "C"), gateTopic(1, "D"),
	}
	gate := ComputeTopicPurity(topics)
	if gate.Label != "coherent" {
		t.Fatalf("label = %q", gate.Label)
	}
	approx(t, *gate.Purity, 0.8)
	approx(t, *gate.Top3Share, 0.8)
	approx(t, *gate.Top1Share, 5.0/15.0)
	if gate.NTopics != 6 {
		t.Fatalf("n_topics = %d", gate.NTopics)
	}
}

func TestTopicPurityCoherentAtBoundary(t *testing.T) {
	topics := make([]Topic, 0, 6)
	for i := 0; i < 6; i++ {
		topics = append(topics, gateTopic(1, "T"+string(rune('0'+i))))
	}
	gate := ComputeTopicPurity(topics)
	if gate.Label != "coherent" {
		t.Fatalf("label = %q, want coherent at 0.5", gate.Label)
	}
	approx(t, *gate.Purity, 0.5)
}

func TestTopicPurityFragmentedWhenSpreadThin(t *testing.T) {
	topics := make([]Topic, 0, 10)
	for i := 0; i < 10; i++ {
		topics = append(topics, gateTopic(1, "T"+string(rune('0'+i))))
	}
	gate := ComputeTopicPurity(topics)
	if gate.Label != "fragmented" {
		t.Fatalf("label = %q, want fragmented", gate.Label)
	}
	approx(t, *gate.Purity, 0.3)
	if gate.NTopics != 10 {
		t.Fatalf("n_topics = %d", gate.NTopics)
	}
}
