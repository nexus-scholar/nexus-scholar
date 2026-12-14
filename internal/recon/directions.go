package recon

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// MinDirectionAnchors is the hard floor for a proposed direction: a term must
// be observed in at least this many distinct DOI-bearing records.
const MinDirectionAnchors = 2

// Direction is a grounded proposal drawn from the pool's micro-taxonomy.
type Direction struct {
	Label      string   `json:"label"`
	Concept    string   `json:"concept"`
	AnchorDOIs []string `json:"anchor_dois"`
	Detail     string   `json:"detail"`
}

// venueNoiseTokens and leadingFunctionalTokens are the P1 junk filters curated
// from observed distiller fragments and venue scrapes.
var venueNoiseTokens = []string{
	"proceedings", "conference", "symposium", "workshop", "meeting",
	"volume", "journal", "congress", "edition",
}

var leadingFunctionalTokens = map[string]bool{
	"using": true, "based": true, "use": true, "uses": true, "used": true,
	"reduces": true, "reduce": true, "reduced": true,
	"improves": true, "improve": true, "improved": true,
	"increases": true, "increase": true, "increased": true,
	"achieves": true, "achieve": true, "achieving": true,
	"provides": true, "provide": true, "provided": true,
	"enables": true, "enable": true, "enabled": true,
	"shows": true, "show": true, "demonstrates": true, "demonstrate": true,
	"allows": true, "allow": true,
	"toward": true, "towards": true, "with": true, "for": true, "how": true, "what": true, "does": true,
	"under": true, "during": true, "between": true, "from": true, "on": true, "in": true,
	"the": true, "a": true, "an": true, "this": true, "that": true,
}

var (
	decimalNumber = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
	ordinalNumber = regexp.MustCompile(`^\d+(?:st|nd|rd|th)$`)
)

// JunkTermLabel reports non-direction lexical artifacts: numeric fragments,
// ordinal venue editions, verb-led sentence fragments and venue scrape noise.
// It is purely additive, so a clean term is never rejected.
func JunkTermLabel(label string) bool {
	text := strings.TrimSpace(label)
	if text == "" {
		return true
	}
	first := strings.Fields(text)[0]
	first = foldWords(first)
	if decimalNumber.MatchString(first) || ordinalNumber.MatchString(first) || leadingFunctionalTokens[first] {
		return true
	}
	folded := foldWords(text)
	for _, token := range venueNoiseTokens {
		if strings.Contains(folded, token) {
			return true
		}
	}
	return false
}

// familyTokens is the plural-normalized token set used only for family
// matching; labels themselves stay verbatim.
func familyTokens(term string) map[string]bool {
	tokens := map[string]bool{}
	for _, token := range strings.Fields(foldWords(term)) {
		switch {
		case utf8.RuneCountInString(token) > 3 && strings.HasSuffix(token, "es"):
			token = token[:len(token)-2]
		case utf8.RuneCountInString(token) > 3 && strings.HasSuffix(token, "s"):
			token = token[:len(token)-1]
		}
		tokens[token] = true
	}
	return tokens
}

// SameDirectionFamily reports whether two terms are lexical variants of one
// direction: they share at least two normalized tokens, or one token set is a
// subset of the other while sharing at least one token.
func SameDirectionFamily(a, b string) bool {
	tokensA, tokensB := familyTokens(a), familyTokens(b)
	shared := 0
	for token := range tokensA {
		if tokensB[token] {
			shared++
		}
	}
	if shared >= 2 {
		return true
	}
	if shared == 0 {
		return false
	}
	return subsetOf(tokensA, tokensB) || subsetOf(tokensB, tokensA)
}

func subsetOf(a, b map[string]bool) bool {
	for token := range a {
		if !b[token] {
			return false
		}
	}
	return true
}

// SelectDiverseDirections keeps the input rank order but drops any candidate
// that duplicates the family of an already selected one. A nil result means no
// candidate was accepted (limit <= 0).
func SelectDiverseDirections(candidates []MicroTerm, limit int) []MicroTerm {
	if limit <= 0 {
		return nil
	}
	selected := make([]MicroTerm, 0, limit)
	for _, candidate := range candidates {
		duplicate := false
		for _, chosen := range selected {
			if SameDirectionFamily(candidate.Term, chosen.Term) {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		selected = append(selected, candidate)
		if len(selected) == limit {
			break
		}
	}
	return selected
}

// GroundedDirections proposes up to three DOI-anchored directions from the
// micro-taxonomy, applying the junk filter and family diversification. When no
// term clears the two-anchor floor it falls back to merging the leading clean
// terms until a direction carries two distinct anchors.
func GroundedDirections(terms []MicroTerm) []Direction {
	candidates := make([]MicroTerm, 0, len(terms))
	for _, term := range terms {
		if len(term.AnchorDOIs) >= MinDirectionAnchors && !JunkTermLabel(term.Term) {
			candidates = append(candidates, term)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		wordsI, wordsJ := len(strings.Fields(candidates[i].Term)), len(strings.Fields(candidates[j].Term))
		if wordsI != wordsJ {
			return wordsI > wordsJ
		}
		if candidates[i].Freq != candidates[j].Freq {
			return candidates[i].Freq > candidates[j].Freq
		}
		return candidates[i].Term < candidates[j].Term
	})
	candidates = SelectDiverseDirections(candidates, 3)
	directions := make([]Direction, 0, len(candidates))
	for _, candidate := range candidates {
		directions = append(directions, Direction{
			Label:      candidate.Term,
			Concept:    candidate.Term,
			AnchorDOIs: append([]string(nil), candidate.AnchorDOIs...),
			Detail:     fmt.Sprintf("pool term observed in %d papers", len(candidate.AnchorDOIs)),
		})
	}
	if len(directions) > 0 {
		return directions
	}
	return mergedVocabularyDirection(terms)
}

func mergedVocabularyDirection(terms []MicroTerm) []Direction {
	dois := make([]string, 0)
	seen := map[string]bool{}
	labels := make([]string, 0)
	for _, entry := range terms {
		if JunkTermLabel(entry.Term) {
			continue
		}
		labels = append(labels, entry.Term)
		for _, doi := range entry.AnchorDOIs {
			if !seen[doi] {
				seen[doi] = true
				dois = append(dois, doi)
			}
		}
		if len(dois) >= MinDirectionAnchors {
			break
		}
	}
	if len(dois) < MinDirectionAnchors {
		return []Direction{}
	}
	sort.Strings(dois)
	label := truncateRunes(strings.Join(labels, " "), 80)
	if label == "" {
		label = "pool vocabulary"
	}
	concept := "pool vocabulary"
	if len(labels) > 0 {
		concept = labels[0]
	}
	return []Direction{{
		Label:      label,
		Concept:    concept,
		AnchorDOIs: dois,
		Detail:     fmt.Sprintf("pool vocabulary observed in %d papers", len(dois)),
	}}
}

func truncateRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return string([]rune(text)[:limit])
}

// GroundedDefaultConcepts lists pool-anchored default search concepts: the
// validated concept leads, then every clean taxonomy term with at least two
// anchors, multi-word terms first.
func GroundedDefaultConcepts(terms []MicroTerm, validatedConcept string) []string {
	defaults := make([]string, 0)
	seen := map[string]bool{}
	if validatedConcept != "" {
		defaults = append(defaults, validatedConcept)
		seen[validatedConcept] = true
	}
	others := make([]MicroTerm, 0, len(terms))
	for _, term := range terms {
		if seen[term.Term] || len(term.AnchorDOIs) < MinDirectionAnchors || JunkTermLabel(term.Term) {
			continue
		}
		others = append(others, term)
	}
	sort.SliceStable(others, func(i, j int) bool {
		wordsI, wordsJ := len(strings.Fields(others[i].Term)), len(strings.Fields(others[j].Term))
		if wordsI != wordsJ {
			return wordsI > wordsJ
		}
		if others[i].Freq != others[j].Freq {
			return others[i].Freq > others[j].Freq
		}
		return others[i].Term < others[j].Term
	})
	for _, term := range others {
		defaults = append(defaults, term.Term)
	}
	return defaults
}
