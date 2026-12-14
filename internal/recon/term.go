package recon

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var nonWord = regexp.MustCompile(`[^0-9a-z]+`)

// caseFoldASCII is Unicode full case folding restricted to its ASCII effects.
// Every consumer here tokenizes to ASCII word runs, so foldings that only
// produce non-ASCII text are equivalent to simple lowercasing and are omitted;
// the entries below are the ones that contribute an ASCII letter.
var caseFoldASCII = map[rune]string{
	0x00df: "ss",
	0x0149: "\u02bcn",
	0x017f: "s",
	0x01f0: "j\u030c",
	0x1e96: "h\u0331",
	0x1e97: "t\u0308",
	0x1e98: "w\u030a",
	0x1e99: "y\u030a",
	0x1e9a: "a\u02be",
	0x1e9e: "ss",
	0xfb00: "ff",
	0xfb01: "fi",
	0xfb02: "fl",
	0xfb03: "ffi",
	0xfb04: "ffl",
	0xfb05: "st",
	0xfb06: "st",
}

func foldWords(text string) string {
	var out strings.Builder
	out.Grow(len(text))
	for _, r := range text {
		if folded, ok := caseFoldASCII[r]; ok {
			out.WriteString(folded)
			continue
		}
		out.WriteRune(unicode.ToLower(r))
	}
	return out.String()
}

// NormalizeTerm folds text to lowercase ASCII words separated by single
// spaces and pads it, so containment becomes a whole-word test. Hyphens,
// punctuation and non-ASCII letters are word separators, as in the oracle.
func NormalizeTerm(text string) string {
	words := nonWord.ReplaceAllString(foldWords(text), " ")
	return " " + strings.TrimSpace(words) + " "
}

// TermOccurs reports whether term occurs in text as whole words, ignoring
// case, hyphens and punctuation.
func TermOccurs(term, text string) bool {
	needle := NormalizeTerm(term)
	return strings.TrimSpace(needle) != "" && strings.Contains(NormalizeTerm(text), needle)
}

// Evidence is how many records a term was observed in, kept apart from how
// many the provider returned. Hits is never evidence for a term.
type Evidence struct {
	Hits       int      `json:"hits"`
	ObservedIn int      `json:"observed_in"`
	AnchorDOIs []string `json:"anchor_dois"`
}

// TermEvidence counts distinct DOI-bearing records whose title or abstract
// contains term as whole words. A record without a DOI never anchors a term,
// and Hits reports the records returned regardless of their content.
func TermEvidence(pool Pool, term string) Evidence {
	anchorDOIs := make([]string, 0)
	seen := map[string]bool{}
	for _, record := range pool.records {
		if record.DOI == "" {
			continue
		}
		if !TermOccurs(term, record.Title+" "+record.Abstract) || seen[record.DOI] {
			continue
		}
		seen[record.DOI] = true
		anchorDOIs = append(anchorDOIs, record.DOI)
	}
	sort.Strings(anchorDOIs)
	return Evidence{Hits: len(pool.records), ObservedIn: len(anchorDOIs), AnchorDOIs: anchorDOIs}
}
