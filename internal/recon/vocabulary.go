package recon

import (
	"sort"
	"strings"
)

// SuggestionMinRecords is how many anchoring records a co-occurring term needs
// before it is offered as a synonym suggestion.
const SuggestionMinRecords = 2

// SuggestionLimit caps suggestions per concept.
const SuggestionLimit = 10

// Concept is one draft concept with its optional synonyms.
type Concept struct {
	Concept  string   `json:"concept"`
	Synonyms []string `json:"synonyms"`
}

// ConceptTerm is one concept term and the records whose text contains it.
type ConceptTerm struct {
	Term       string   `json:"term"`
	ObservedIn int      `json:"observed_in"`
	AnchorDOIs []string `json:"anchor_dois"`
}

// TermSuggestion is a co-occurring pool term offered as a possible synonym.
type TermSuggestion struct {
	Term       string `json:"term"`
	ObservedIn int    `json:"observed_in"`
}

// ConceptReport is the pool's view of one concept.
type ConceptReport struct {
	Concept     string           `json:"concept"`
	Source      string           `json:"source"`
	Terms       []ConceptTerm    `json:"terms"`
	AnchoredIn  int              `json:"anchored_in"`
	Suggestions []TermSuggestion `json:"suggestions"`
}

// ReportConcepts counts, per concept, how many records anchor each term and
// which pool terms co-occur with the concept often enough to suggest as
// synonyms. source is "draft" or "suggested". Every count is an occurrence in
// a title or abstract, never a provider's returned count.
func ReportConcepts(pool Pool, concepts []Concept, source string) []ConceptReport {
	texts := anchoredTexts(pool)
	everyTerm := make([]string, 0)
	for _, concept := range concepts {
		everyTerm = append(everyTerm, conceptTerms(concept)...)
	}
	reports := make([]ConceptReport, 0, len(concepts))
	for _, concept := range concepts {
		terms := conceptTerms(concept)
		rows := make([]ConceptTerm, 0, len(terms))
		for _, term := range terms {
			dois := make([]string, 0)
			seen := map[string]bool{}
			for _, doc := range texts {
				if !TermOccurs(term, doc.Text) || seen[doc.DOI] {
					continue
				}
				seen[doc.DOI] = true
				dois = append(dois, doc.DOI)
			}
			sort.Strings(dois)
			rows = append(rows, ConceptTerm{Term: term, ObservedIn: len(dois), AnchorDOIs: dois})
		}
		anchoring := make([]anchoredText, 0)
		for _, doc := range texts {
			if anyTermOccurs(terms, doc.Text) {
				anchoring = append(anchoring, doc)
			}
		}
		counts := map[string]int{}
		for _, doc := range anchoring {
			for _, candidate := range termCandidates(strings.ToLower(doc.Text)) {
				counts[candidate]++
			}
		}
		suggestions := make([]TermSuggestion, 0)
		for term, count := range counts {
			if count < SuggestionMinRecords || relatedToAny(term, everyTerm) {
				continue
			}
			suggestions = append(suggestions, TermSuggestion{Term: term, ObservedIn: count})
		}
		sort.Slice(suggestions, func(i, j int) bool {
			if suggestions[i].ObservedIn != suggestions[j].ObservedIn {
				return suggestions[i].ObservedIn > suggestions[j].ObservedIn
			}
			return suggestions[i].Term < suggestions[j].Term
		})
		if len(suggestions) > SuggestionLimit {
			suggestions = suggestions[:SuggestionLimit]
		}
		reports = append(reports, ConceptReport{
			Concept:     concept.Concept,
			Source:      source,
			Terms:       rows,
			AnchoredIn:  len(anchoring),
			Suggestions: suggestions,
		})
	}
	return reports
}

// SeedAnchors names what made a record a seed candidate.
type SeedAnchors struct {
	Directions []string `json:"directions"`
	Concepts   []string `json:"concepts"`
}

// Seed is a DOI-bearing record that anchors a direction or concept.
type Seed struct {
	DOI      string      `json:"doi"`
	Title    string      `json:"title"`
	Year     *int        `json:"year"`
	Provider string      `json:"provider"`
	Anchors  SeedAnchors `json:"anchors"`
}

// SeedCandidates lists DOI-bearing records anchoring at least one direction
// or concept, most anchors first and then by title.
func SeedCandidates(pool Pool, directions []Direction, concepts []string) []Seed {
	seeds := make([]Seed, 0)
	for _, record := range pool.records {
		if record.DOI == "" {
			continue
		}
		text := record.Title + " " + record.Abstract
		anchoredDirections := make([]string, 0)
		for _, direction := range directions {
			if containsString(direction.AnchorDOIs, record.DOI) {
				anchoredDirections = append(anchoredDirections, direction.Label)
			}
		}
		anchoredConcepts := make([]string, 0)
		for _, concept := range concepts {
			if concept != "" && TermOccurs(concept, text) {
				anchoredConcepts = append(anchoredConcepts, concept)
			}
		}
		if len(anchoredDirections) == 0 && len(anchoredConcepts) == 0 {
			continue
		}
		seeds = append(seeds, Seed{
			DOI:      record.DOI,
			Title:    record.Title,
			Year:     cloneYear(record.Year),
			Provider: record.Provider,
			Anchors:  SeedAnchors{Directions: anchoredDirections, Concepts: anchoredConcepts},
		})
	}
	sort.SliceStable(seeds, func(i, j int) bool {
		anchorsI := len(seeds[i].Anchors.Directions) + len(seeds[i].Anchors.Concepts)
		anchorsJ := len(seeds[j].Anchors.Directions) + len(seeds[j].Anchors.Concepts)
		if anchorsI != anchorsJ {
			return anchorsI > anchorsJ
		}
		return seeds[i].Title < seeds[j].Title
	})
	return seeds
}

type anchoredText struct {
	DOI  string
	Text string
}

func anchoredTexts(pool Pool) []anchoredText {
	texts := make([]anchoredText, 0, len(pool.records))
	for _, record := range pool.records {
		if record.DOI == "" {
			continue
		}
		texts = append(texts, anchoredText{DOI: record.DOI, Text: record.Title + " " + record.Abstract})
	}
	return texts
}

// conceptTerms keeps the oracle's rule: a term is used only when it has a
// non-space character, and the original spelling is preserved.
func conceptTerms(concept Concept) []string {
	terms := make([]string, 0, 1+len(concept.Synonyms))
	for _, term := range append([]string{concept.Concept}, concept.Synonyms...) {
		if strings.TrimSpace(term) != "" {
			terms = append(terms, term)
		}
	}
	return terms
}

func anyTermOccurs(terms []string, text string) bool {
	for _, term := range terms {
		if TermOccurs(term, text) {
			return true
		}
	}
	return false
}

func relatedToAny(term string, known []string) bool {
	for _, other := range known {
		if termsRelated(term, other) {
			return true
		}
	}
	return false
}

// termsRelated reports whether one term contains the other as whole words.
func termsRelated(a, b string) bool {
	normalizedA, normalizedB := NormalizeTerm(a), NormalizeTerm(b)
	return strings.Contains(normalizedA, normalizedB) || strings.Contains(normalizedB, normalizedA)
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func cloneYear(year *int) *int {
	if year == nil {
		return nil
	}
	copied := *year
	return &copied
}
