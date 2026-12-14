package recon

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"app/internal/discovery"
)

// DistillerVersion identifies the payload schema and the pure heuristics that
// produce it. Bump it when the emitted shape or a counting rule changes.
const DistillerVersion = "recon-distiller-v1"

// MicroTerm is one n-gram of the empirical micro-taxonomy. Freq counts
// distinct DOI-bearing records, so Freq always equals len(AnchorDOIs).
type MicroTerm struct {
	Term       string   `json:"term"`
	Freq       int      `json:"freq"`
	AnchorDOIs []string `json:"anchor_dois"`
}

// School is a lexicon label with the records that matched it.
type School struct {
	Label      string   `json:"label"`
	N          int      `json:"n"`
	AnchorDOIs []string `json:"anchor_dois"`
}

// TopicEntry is optional per-record topic metadata, as a provider classifier
// would return it. Score may be absent.
type TopicEntry struct {
	DisplayName string   `json:"display_name"`
	Score       *float64 `json:"score"`
}

// TopicRecord attaches topic entries to one DOI-bearing record.
type TopicRecord struct {
	DOI    string       `json:"doi"`
	Topics []TopicEntry `json:"topics"`
}

// Topic aggregates a label across the pool. Score is the mean of each record's
// best score for the label, or nil when no record scored it.
type Topic struct {
	Label      string   `json:"label"`
	N          int      `json:"n"`
	Score      *float64 `json:"score"`
	AnchorDOIs []string `json:"anchor_dois"`
}

// Payload is the versioned distillation of one pool. Digest covers its
// canonical JSON, so equal pools with equal options produce equal bytes.
type Payload struct {
	Version        string         `json:"version"`
	LexiconVersion string         `json:"lexicon_version"`
	LineageID      string         `json:"lineage_id"`
	MicroTaxonomy  []MicroTerm    `json:"micro_taxonomy"`
	Metrics        map[string]int `json:"metrics"`
	Datasets       map[string]int `json:"datasets"`
	Schools        []School       `json:"schools"`
	Topics         []Topic        `json:"topics"`
	QEI            *float64       `json:"qei,omitempty"`
}

// DistillOptions selects the lexicon, optional query text (which adds the
// Query Echo Index) and optional topic metadata. A nil Lexicon means the
// shipped default.
type DistillOptions struct {
	Lexicon   *Lexicon
	QueryText *string
	Topics    []TopicRecord
}

// Distill computes the deterministic micro-taxonomy, keyword counts, school
// groups and topic layer for a frozen pool. The lexicon is compiled once and
// every emitted list has a total order, so map iteration never reaches output.
func Distill(pool Pool, options DistillOptions) (Payload, error) {
	lexicon := DefaultLexicon()
	if options.Lexicon != nil {
		lexicon = cloneLexicon(*options.Lexicon)
	}
	compiled, err := compileLexicon(lexicon)
	if err != nil {
		return Payload{}, err
	}
	documents := evidenceDocs(pool.records)
	taxonomy := microTaxonomy(documents)
	payload := Payload{
		Version:        DistillerVersion,
		LexiconVersion: lexicon.Version,
		LineageID:      pool.scope.LineageID,
		MicroTaxonomy:  taxonomy,
		Metrics:        keywordCounts(documents, compiled.metrics),
		Datasets:       keywordCounts(documents, compiled.datasets),
		Schools:        schoolGroups(documents, compiled.schools),
		Topics:         topicLayer(options.Topics),
	}
	if options.QueryText != nil {
		qei := queryEchoIndex(*options.QueryText, taxonomy)
		payload.QEI = &qei
	}
	return payload, nil
}

// CanonicalJSON is the payload's canonical serialization.
func (p Payload) CanonicalJSON() ([]byte, error) { return CanonicalJSON(p) }

// Digest is "sha256:" followed by the hex digest of the canonical payload.
func (p Payload) Digest() (string, error) {
	canonical, err := p.CanonicalJSON()
	if err != nil {
		return "", err
	}
	return sha256Digest(canonical), nil
}

type compiledPattern struct {
	label   string
	pattern *regexp.Regexp
}

type compiledLexicon struct {
	metrics  []compiledPattern
	datasets []compiledPattern
	schools  []compiledPattern
}

func compileLexicon(lexicon Lexicon) (compiledLexicon, error) {
	var compiled compiledLexicon
	var err error
	if compiled.metrics, err = compilePatterns("metrics", lexicon.Metrics); err != nil {
		return compiledLexicon{}, err
	}
	if compiled.datasets, err = compilePatterns("datasets", lexicon.Datasets); err != nil {
		return compiledLexicon{}, err
	}
	if compiled.schools, err = compilePatterns("schools", lexicon.Schools); err != nil {
		return compiledLexicon{}, err
	}
	return compiled, nil
}

func compilePatterns(section string, patterns []Pattern) ([]compiledPattern, error) {
	compiled := make([]compiledPattern, 0, len(patterns))
	for i, pattern := range patterns {
		expression, err := regexp.Compile(pattern.Regex)
		if err != nil {
			return nil, fmt.Errorf("lexicon.%s[%d] %q: %w", section, i, pattern.Regex, err)
		}
		compiled = append(compiled, compiledPattern{label: pattern.Label, pattern: expression})
	}
	return compiled, nil
}

type evidenceDoc struct {
	DOI  string
	Text string
}

// evidenceDocs keeps only DOI-bearing records with some text, lowercased.
func evidenceDocs(records []discovery.Record) []evidenceDoc {
	documents := make([]evidenceDoc, 0, len(records))
	for _, record := range records {
		if record.DOI == "" {
			continue
		}
		parts := make([]string, 0, 2)
		if record.Title != "" {
			parts = append(parts, record.Title)
		}
		if record.Abstract != "" {
			parts = append(parts, record.Abstract)
		}
		text := strings.Join(parts, " ")
		if text == "" {
			continue
		}
		documents = append(documents, evidenceDoc{DOI: record.DOI, Text: strings.ToLower(text)})
	}
	return documents
}

var wordPattern = regexp.MustCompile(`[a-z0-9]+(?:[-'&][a-z0-9]+)*`)

// termCandidates returns unique 1-3 token n-grams of an already lowercased
// text, dropping grams with a stopword, a single-character token or no letter.
func termCandidates(text string) []string {
	tokens := wordPattern.FindAllString(text, -1)
	seen := map[string]bool{}
	terms := make([]string, 0)
	for size := 1; size <= 3 && size <= len(tokens); size++ {
		for start := 0; start+size <= len(tokens); start++ {
			gram := tokens[start : start+size]
			if !hasLetter(strings.Join(gram, "")) {
				continue
			}
			skip := false
			for _, token := range gram {
				if len(token) == 1 || isStopword(token) {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
			term := strings.Join(gram, " ")
			if !seen[term] {
				seen[term] = true
				terms = append(terms, term)
			}
		}
	}
	return terms
}

func hasLetter(text string) bool {
	for _, r := range text {
		if r >= 'a' && r <= 'z' {
			return true
		}
	}
	return false
}

func isStopword(token string) bool {
	_, ok := stopwords[token]
	return ok
}

func microTaxonomy(documents []evidenceDoc) []MicroTerm {
	freq := map[string]int{}
	anchors := map[string]map[string]bool{}
	for _, document := range documents {
		for _, term := range termCandidates(document.Text) {
			freq[term]++
			if anchors[term] == nil {
				anchors[term] = map[string]bool{}
			}
			anchors[term][document.DOI] = true
		}
	}
	terms := make([]MicroTerm, 0, len(freq))
	for term, count := range freq {
		terms = append(terms, MicroTerm{Term: term, Freq: count, AnchorDOIs: sortedKeys(anchors[term])})
	}
	sort.Slice(terms, func(i, j int) bool {
		if terms[i].Freq != terms[j].Freq {
			return terms[i].Freq > terms[j].Freq
		}
		return terms[i].Term < terms[j].Term
	})
	return terms
}

func keywordCounts(documents []evidenceDoc, table []compiledPattern) map[string]int {
	counts := make(map[string]int)
	for _, document := range documents {
		for _, entry := range table {
			if entry.pattern.MatchString(document.Text) {
				counts[entry.label]++
			}
		}
	}
	return counts
}

func schoolGroups(documents []evidenceDoc, table []compiledPattern) []School {
	groups := make([]School, 0)
	for _, entry := range table {
		anchors := map[string]bool{}
		matches := 0
		for _, document := range documents {
			if entry.pattern.MatchString(document.Text) {
				matches++
				anchors[document.DOI] = true
			}
		}
		if matches == 0 {
			continue
		}
		groups = append(groups, School{Label: entry.label, N: matches, AnchorDOIs: sortedKeys(anchors)})
	}
	sort.SliceStable(groups, func(i, j int) bool {
		if groups[i].N != groups[j].N {
			return groups[i].N > groups[j].N
		}
		return groups[i].Label < groups[j].Label
	})
	return groups
}

func topicLayer(records []TopicRecord) []Topic {
	labelDOIs := map[string]map[string]bool{}
	labelMaxes := map[string][]float64{}
	for _, record := range records {
		if record.DOI == "" || len(record.Topics) == 0 {
			continue
		}
		docMax := map[string]float64{}
		labels := make([]string, 0, len(record.Topics))
		seen := map[string]bool{}
		for _, entry := range record.Topics {
			if entry.DisplayName == "" {
				continue
			}
			if !seen[entry.DisplayName] {
				seen[entry.DisplayName] = true
				labels = append(labels, entry.DisplayName)
			}
			if entry.Score == nil {
				continue
			}
			// The oracle folds scores into a 0.0 default with max(), so a
			// negative score records 0.0 and a zero score still counts as scored.
			current := docMax[entry.DisplayName]
			if *entry.Score > current {
				current = *entry.Score
			}
			docMax[entry.DisplayName] = current
		}
		for _, label := range labels {
			if labelDOIs[label] == nil {
				labelDOIs[label] = map[string]bool{}
			}
			labelDOIs[label][record.DOI] = true
			if score, ok := docMax[label]; ok {
				labelMaxes[label] = append(labelMaxes[label], score)
			}
		}
	}
	topics := make([]Topic, 0, len(labelDOIs))
	for label, dois := range labelDOIs {
		topic := Topic{Label: label, N: len(dois), AnchorDOIs: sortedKeys(dois)}
		if scores := labelMaxes[label]; len(scores) > 0 {
			total := 0.0
			for _, score := range scores {
				total += score
			}
			mean := round4(total / float64(len(scores)))
			topic.Score = &mean
		}
		topics = append(topics, topic)
	}
	sort.Slice(topics, func(i, j int) bool {
		if topics[i].N != topics[j].N {
			return topics[i].N > topics[j].N
		}
		return topics[i].Label < topics[j].Label
	})
	return topics
}

// queryEchoTopK is the number of leading taxonomy terms the QEI inspects.
const queryEchoTopK = 10

// queryEchoIndex is the fraction of the top-k taxonomy terms whose tokens
// overlap the query's tokens. It measures lexical dispersion only; topical
// coherence is scored separately by ComputeTopicPurity.
func queryEchoIndex(queryText string, terms []MicroTerm) float64 {
	top := terms
	if len(top) > queryEchoTopK {
		top = top[:queryEchoTopK]
	}
	queryTokens := tokenize(queryText)
	if len(top) == 0 || len(queryTokens) == 0 {
		return 0
	}
	echo := 0
	for _, entry := range top {
		if intersects(queryTokens, tokenize(entry.Term)) {
			echo++
		}
	}
	return round4(float64(echo) / float64(len(top)))
}

func tokenize(text string) map[string]bool {
	tokens := map[string]bool{}
	for _, token := range wordPattern.FindAllString(foldWords(text), -1) {
		if len(token) < 2 || isStopword(token) {
			continue
		}
		tokens[token] = true
	}
	return tokens
}

func intersects(a, b map[string]bool) bool {
	for token := range a {
		if b[token] {
			return true
		}
	}
	return false
}

// round4 matches Python's round(value, 4), including ties-to-even: Go's
// fixed-precision float formatting rounds correctly with the same rule, so
// format-and-parse avoids a half-away-from-zero drift.
func round4(value float64) float64 {
	rounded, err := strconv.ParseFloat(strconv.FormatFloat(value, 'f', 4, 64), 64)
	if err != nil {
		return value
	}
	return rounded
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
