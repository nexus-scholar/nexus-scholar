package recon

import (
	"fmt"
	"sort"
)

// PoolThinFloor is the pool-size floor below which directions should not be
// proposed: thin pools degrade into fragmentary taxonomy terms. The oracle
// calibrated it on multi-domain trial pools (fintech n=8, materials n=6).
const PoolThinFloor = 12

// TopicCoherenceTop3Share is the topical-coherence boundary: the share of
// anchored topic DOIs covered by the three largest topics.
const TopicCoherenceTop3Share = 0.50

// PoolGate is the thin-pool assessment. It always reports the observed count
// and the threshold so a consumer can apply its own cutoff.
type PoolGate struct {
	NDocs      int    `json:"n_docs"`
	Sufficient bool   `json:"sufficient"`
	Label      string `json:"label"`
	Threshold  int    `json:"threshold"`
}

// ComputePoolSufficiency labels a pool "sufficient" at or above the floor and
// "thin" below it.
func ComputePoolSufficiency(nDocs int) PoolGate {
	sufficient := nDocs >= PoolThinFloor
	label := "thin"
	if sufficient {
		label = "sufficient"
	}
	return PoolGate{NDocs: nDocs, Sufficient: sufficient, Label: label, Threshold: PoolThinFloor}
}

// TopicGate is the topical-coherence assessment of a distilled topic layer.
// A nil share means the signal is absent, not zero.
type TopicGate struct {
	Label     string   `json:"label"`
	Purity    *float64 `json:"purity"`
	NTopics   int      `json:"n_topics"`
	Top1Share *float64 `json:"top1_share"`
	Top3Share *float64 `json:"top3_share"`
	Threshold float64  `json:"threshold"`
}

// ComputeTopicPurity scores the concentration of anchored topic DOIs. Labels:
//
//   - "coherent": topics present and the top three cover at least the
//     threshold;
//   - "fragmented": topics present but spread thin (incoherent);
//   - "indeterminate": no topic metadata or no anchored DOIs at all. This is
//     an absent signal, deliberately distinct from a low coherence score.
//
// It is independent of the Query Echo Index: QEI measures lexical dispersion,
// which can invert on a well-scoped semantic seed, while this measures the
// topical concentration of the pool itself.
func ComputeTopicPurity(topics []Topic) TopicGate {
	if len(topics) == 0 {
		return indeterminateTopicGate(0)
	}
	ordered := append([]Topic(nil), topics...)
	sortTopicsByCount(ordered)
	total := 0
	for _, topic := range ordered {
		total += topic.N
	}
	if total <= 0 {
		return indeterminateTopicGate(len(ordered))
	}
	top1 := float64(ordered[0].N) / float64(total)
	top3Count := 0
	for i := 0; i < len(ordered) && i < 3; i++ {
		top3Count += ordered[i].N
	}
	top3 := float64(top3Count) / float64(total)
	label := "fragmented"
	if top3 >= TopicCoherenceTop3Share {
		label = "coherent"
	}
	purity := round4(top3)
	top1Share := round4(top1)
	top3Share := round4(top3)
	return TopicGate{
		Label:     label,
		Purity:    &purity,
		NTopics:   len(ordered),
		Top1Share: &top1Share,
		Top3Share: &top3Share,
		Threshold: TopicCoherenceTop3Share,
	}
}

func indeterminateTopicGate(nTopics int) TopicGate {
	return TopicGate{Label: "indeterminate", NTopics: nTopics, Threshold: TopicCoherenceTop3Share}
}

func sortTopicsByCount(topics []Topic) {
	sort.SliceStable(topics, func(i, j int) bool { return topics[i].N > topics[j].N })
}

// ComputeAPR is the Anchor Provenance Rate: the fraction of terms carrying at
// least one anchor DOI. An empty map is vacuously anchored.
func ComputeAPR(anchored map[string][]string) float64 {
	if len(anchored) == 0 {
		return 1.0
	}
	withAnchor := 0
	for _, dois := range anchored {
		if len(dois) > 0 {
			withAnchor++
		}
	}
	return float64(withAnchor) / float64(len(anchored))
}

// AssertAPR returns the APR when it meets threshold and an error otherwise.
func AssertAPR(anchored map[string][]string, threshold float64) (float64, error) {
	apr := ComputeAPR(anchored)
	if apr < threshold-1e-9 {
		return apr, fmt.Errorf("APR %.4f < required threshold %.4f", apr, threshold)
	}
	return apr, nil
}

// ComputeAPRObserved is APR by occurrence: the share of terms observed in at
// least one record. A term the providers returned hits for but whose text
// never contains it is unanchored, however many hits it had.
func ComputeAPRObserved(evidence map[string]Evidence) float64 {
	if len(evidence) == 0 {
		return 1.0
	}
	observed := 0
	for _, entry := range evidence {
		if entry.ObservedIn > 0 {
			observed++
		}
	}
	return float64(observed) / float64(len(evidence))
}
