package citations

import (
	"sort"
	"strings"

	"app/internal/discovery"
)

// endpointKey is the stable identity of a normalized endpoint. Provider and
// DOI stay in the key so two providers' identifiers never collapse by accident.
func endpointKey(endpoint discovery.CitationEndpoint) string {
	return endpoint.Provider + "\x1f" + endpoint.ProviderID + "\x1f" + endpoint.DOI
}

// normalizeEndpoint trims the provider identifier and normalizes the DOI. A
// DOI-only endpoint keeps the DOI as its provider identifier so it can still be
// ordered and matched.
func normalizeEndpoint(endpoint discovery.CitationEndpoint) discovery.CitationEndpoint {
	endpoint.Provider = strings.TrimSpace(endpoint.Provider)
	endpoint.ProviderID = strings.TrimSpace(endpoint.ProviderID)
	endpoint.DOI = discovery.NormalizeDOI(endpoint.DOI)
	if endpoint.ProviderID == "" {
		endpoint.ProviderID = endpoint.DOI
	}
	return endpoint
}

func (e Edge) usable() bool {
	from, to := normalizeEndpoint(e.From), normalizeEndpoint(e.To)
	return (from.ProviderID != "" || from.DOI != "") && (to.ProviderID != "" || to.DOI != "")
}

// key orders edges by direction and normalized endpoints, so the graph is the
// same regardless of which leg returned an edge first.
func (e Edge) key() string {
	return e.Leg.Direction + "\x1f" + endpointKey(normalizeEndpoint(e.From)) + "\x1f" + endpointKey(normalizeEndpoint(e.To))
}

// recordIdentity is the provider-scoped identity used to drop repeated records
// within one leg. It falls back to the DOI when the provider gave no ID.
func recordIdentity(record discovery.Record) string {
	if id := strings.TrimSpace(record.ProviderID); id != "" {
		return strings.TrimSpace(record.Provider) + "\x1f" + id
	}
	if doi := discovery.NormalizeDOI(record.DOI); doi != "" {
		return "doi\x1f" + doi
	}
	return ""
}

// candidateKey reuses discovery's DOI-first, then folded title+year identity.
// Records with neither a DOI nor a title fall back to their provider identity.
func candidateKey(record discovery.Record) string {
	if key := record.Key(); key != "" {
		return key
	}
	if identity := recordIdentity(record); identity != "" {
		return "id\x1f" + identity
	}
	return ""
}

// seedIndex recognizes records that are one of the chase seeds. Provider IDs
// are matched per requested provider because they are only unique inside one
// adapter; DOIs are matched globally.
type seedIndex struct {
	dois map[string]bool
	ids  map[string]bool
}

func newSeedIndex(seeds []discovery.Identifier, providers []string) seedIndex {
	index := seedIndex{dois: map[string]bool{}, ids: map[string]bool{}}
	for _, seed := range seeds {
		if doi := discovery.NormalizeDOI(seed.DOI); doi != "" {
			index.dois[doi] = true
		}
		if id := strings.TrimSpace(seed.ProviderID); id != "" {
			for _, provider := range providers {
				index.ids[provider+"\x1f"+id] = true
			}
		}
	}
	return index
}

func (s seedIndex) matches(record discovery.Record) bool {
	if doi := discovery.NormalizeDOI(record.DOI); doi != "" && s.dois[doi] {
		return true
	}
	if id := strings.TrimSpace(record.ProviderID); id != "" && s.ids[strings.TrimSpace(record.Provider)+"\x1f"+id] {
		return true
	}
	return false
}

// merger dedupes candidates by identity and edges by normalized endpoints plus
// direction while preserving first-seen order for candidates.
type merger struct {
	seeds      seedIndex
	candidates []Candidate
	byKey      map[string]int
	edges      []Edge
	edgeKeys   map[string]bool
}

func newMerger(seeds []discovery.Identifier, providers []string) *merger {
	return &merger{
		seeds:    newSeedIndex(seeds, providers),
		byKey:    map[string]int{},
		edgeKeys: map[string]bool{},
	}
}

func (m *merger) matchesSeed(record discovery.Record) bool {
	return m.seeds.matches(record)
}

func (m *merger) addRecord(record discovery.Record, reference LegRef) {
	key := candidateKey(record)
	if key == "" {
		return
	}
	if at, ok := m.byKey[key]; ok {
		m.candidates[at].Legs = appendLegRef(m.candidates[at].Legs, reference)
		m.candidates[at].Merged++
		return
	}
	m.byKey[key] = len(m.candidates)
	m.candidates = append(m.candidates, Candidate{Record: cloneRecord(record), Legs: []LegRef{reference}})
}

func (m *merger) addEdge(edge Edge) {
	edge.From, edge.To = normalizeEndpoint(edge.From), normalizeEndpoint(edge.To)
	if !edge.usable() {
		return
	}
	key := edge.key()
	if m.edgeKeys[key] {
		return
	}
	m.edgeKeys[key] = true
	m.edges = append(m.edges, edge)
}

func (m *merger) finish() ([]Candidate, []Edge) {
	edges := append([]Edge(nil), m.edges...)
	sort.SliceStable(edges, func(i, j int) bool { return edges[i].key() < edges[j].key() })
	return append([]Candidate(nil), m.candidates...), edges
}

func appendLegRef(refs []LegRef, reference LegRef) []LegRef {
	for _, existing := range refs {
		if existing == reference {
			return refs
		}
	}
	return append(refs, reference)
}

func cloneRecord(record discovery.Record) discovery.Record {
	record.Authors = append([]string(nil), record.Authors...)
	return record
}
