// Package corpus parses offline RIS/NBIB bibliographic exports and computes
// deterministic deduplication clusters. It performs no I/O: the workspace
// store owns persistence, original bytes, and acceptance.
package corpus

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	FormatRIS  = "ris"
	FormatNBIB = "nbib"

	DedupAlgorithmVersion = "corpus-dedup-v1"

	RuleDOI       = "doi"
	RuleFuzzy     = "fuzzy_title_author_year"
	RuleSingleton = "singleton"

	DiagBadTag  = "IMPORT_BAD_TAG"
	DiagBadYear = "IMPORT_BAD_YEAR"
	DiagNoTitle = "IMPORT_NO_TITLE"
)

var (
	ErrInvalidFormat  = errors.New("corpus format not recognised")
	ErrFormatMismatch = errors.New("corpus content contradicts its file extension")
	ErrInvalidUTF8    = errors.New("corpus file is not valid UTF-8")
)

type Record struct {
	Position           int      `json:"position"`
	Title              *string  `json:"title,omitempty"`
	Authors            []string `json:"authors"`
	FirstAuthorSurname *string  `json:"first_author_surname,omitempty"`
	Year               *int     `json:"year,omitempty"`
	DOIOriginal        *string  `json:"doi_original,omitempty"`
	DOINormalized      *string  `json:"doi_normalized,omitempty"`
	PubmedID           *string  `json:"pubmed_id,omitempty"`
	Abstract           *string  `json:"abstract,omitempty"`
}

type Diagnostic struct {
	Line    int    `json:"line"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Parsed struct {
	Format      string       `json:"format"`
	Records     []Record     `json:"records"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}

// DetectFormat decides RIS vs NBIB. The file extension (.ris/.nbib,
// case-insensitive) decides first; otherwise the first non-blank line is
// sniffed. Content that clearly contradicts the extension is refused.
func DetectFormat(fileName string, content []byte) (string, error) {
	if !utf8.Valid(content) {
		return "", ErrInvalidUTF8
	}
	declared := ""
	switch strings.ToLower(path.Ext(fileName)) {
	case ".ris":
		declared = FormatRIS
	case ".nbib":
		declared = FormatNBIB
	}
	sniffed := sniffFormat(stripBOM(content))
	if declared != "" && sniffed != "" && declared != sniffed {
		return "", fmt.Errorf("%w: extension says %s, content starts as %s", ErrFormatMismatch, declared, sniffed)
	}
	if declared != "" {
		return declared, nil
	}
	if sniffed != "" {
		return sniffed, nil
	}
	return "", ErrInvalidFormat
}

func Parse(fileName string, content []byte) (Parsed, error) {
	format, err := DetectFormat(fileName, content)
	if err != nil {
		return Parsed{}, err
	}
	lines := splitLines(stripBOM(content))
	if format == FormatRIS {
		return parseRIS(lines), nil
	}
	return parseNBIB(lines), nil
}

func stripBOM(content []byte) []byte {
	return bytes.TrimPrefix(content, []byte{0xEF, 0xBB, 0xBF})
}

func splitLines(content []byte) []string {
	text := strings.ReplaceAll(string(content), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.Split(text, "\n")
}

var (
	risTagPattern  = regexp.MustCompile(`^([A-Z][A-Z0-9])\s*-\s?(.*)$`)
	nbibTagPattern = regexp.MustCompile(`^([A-Z][A-Z0-9]*)\s*-\s?(.*)$`)
	yearPattern    = regexp.MustCompile(`\d{4}`)
)

func sniffFormat(content []byte) string {
	for _, line := range splitLines(content) {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "PMID-") {
			return FormatNBIB
		}
		if risTagPattern.MatchString(trimmed) {
			return FormatRIS
		}
		return ""
	}
	return ""
}

func boundedLine(line string) string {
	trimmed := strings.TrimSpace(line)
	runes := []rune(trimmed)
	if len(runes) > 120 {
		return string(runes[:120]) + "…"
	}
	return trimmed
}

func badTag(lineNo int, line string) Diagnostic {
	return Diagnostic{Line: lineNo, Code: DiagBadTag, Message: fmt.Sprintf("unrecognised import line: %s", boundedLine(line))}
}

func parseYear(value string) *int {
	match := yearPattern.FindString(value)
	if match == "" {
		return nil
	}
	year, err := strconv.Atoi(match)
	if err != nil {
		return nil
	}
	return &year
}

func strPtr(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func firstAuthorSurname(authors []string) *string {
	if len(authors) == 0 {
		return nil
	}
	first := strings.TrimSpace(authors[0])
	if first == "" {
		return nil
	}
	if idx := strings.Index(first, ","); idx >= 0 {
		if surname := strings.TrimSpace(first[:idx]); surname != "" {
			return &surname
		}
	}
	fields := strings.Fields(first)
	surname := strings.TrimSuffix(fields[0], ".")
	if surname == "" {
		return nil
	}
	return &surname
}

func normalizeDOI(value *string) *string {
	if value == nil {
		return nil
	}
	normalized := strings.ToLower(strings.TrimSpace(*value))
	if normalized == "" {
		return nil
	}
	return &normalized
}

// NormalizeTitle lowercases, strips trailing punctuation, and collapses
// whitespace. It is used only for dedup comparison, never stored in place
// of the original title.
func NormalizeTitle(value string) string {
	lowered := strings.ToLower(strings.TrimSpace(value))
	lowered = strings.TrimRight(lowered, " \t.,;:!?")
	return strings.Join(strings.Fields(lowered), " ")
}

// NormalizeSurname lowercases an author surname and strips punctuation.
func NormalizeSurname(value string) string {
	lowered := strings.ToLower(strings.TrimSpace(value))
	lowered = strings.Trim(lowered, ".,;: ")
	return strings.Join(strings.Fields(lowered), " ")
}

type rawRecord struct {
	startLine int
	fields    map[string]string
	fieldLine map[string]int
	authors   []string
}

func newRaw(startLine int) *rawRecord {
	return &rawRecord{startLine: startLine, fields: map[string]string{}, fieldLine: map[string]int{}}
}

func (r *rawRecord) appendField(tag, value string, lineNo int) {
	if existing, ok := r.fields[tag]; ok && existing != "" {
		r.fields[tag] = existing + " " + strings.TrimSpace(value)
	} else {
		r.fields[tag] = strings.TrimSpace(value)
	}
	r.fieldLine[tag] = lineNo
}

func (r *rawRecord) finalize(position int, format string, diagnostics *[]Diagnostic) Record {
	record := Record{
		Position:           position,
		Authors:            append([]string{}, r.authors...),
		FirstAuthorSurname: firstAuthorSurname(r.authors),
	}
	if title, ok := r.fields["TI"]; ok && strings.TrimSpace(title) != "" {
		record.Title = strPtr(title)
	} else {
		*diagnostics = append(*diagnostics, Diagnostic{Line: r.startLine, Code: DiagNoTitle, Message: "record has no title; imported with a null title"})
	}
	yearTag := "PY"
	if format == FormatNBIB {
		yearTag = "DP"
	}
	if rawYear, ok := r.fields[yearTag]; ok {
		if year := parseYear(rawYear); year != nil {
			record.Year = year
		} else {
			line := r.fieldLine[yearTag]
			if line == 0 {
				line = r.startLine
			}
			*diagnostics = append(*diagnostics, Diagnostic{Line: line, Code: DiagBadYear, Message: fmt.Sprintf("unusable year value %q; record kept with a null year", boundedLine(rawYear))})
		}
	}
	if abstract, ok := r.fields["AB"]; ok {
		record.Abstract = strPtr(abstract)
	}
	if pubmed, ok := r.fields["PMID"]; ok {
		record.PubmedID = strPtr(pubmed)
	}
	if doi, ok := r.fields["DO"]; ok {
		record.DOIOriginal = strPtr(doi)
	}
	if doi, ok := r.fields["AID"]; ok {
		record.DOIOriginal = strPtr(extractNBIBDOI(doi))
	}
	record.DOINormalized = normalizeDOI(record.DOIOriginal)
	if record.Authors == nil {
		record.Authors = []string{}
	}
	return record
}

func extractNBIBDOI(value string) string {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return ""
	}
	for i, field := range fields {
		if strings.EqualFold(field, "[doi]") && i > 0 {
			return strings.TrimSuffix(fields[i-1], "doi:")
		}
	}
	return fields[0]
}

func parseRIS(lines []string) Parsed {
	result := Parsed{Format: FormatRIS, Records: []Record{}, Diagnostics: []Diagnostic{}}
	var current *rawRecord
	lastTag := ""
	finalize := func() {
		if current == nil {
			return
		}
		result.Records = append(result.Records, current.finalize(len(result.Records)+1, FormatRIS, &result.Diagnostics))
		current = nil
		lastTag = ""
	}
	for i, line := range lines {
		lineNo := i + 1
		if strings.TrimSpace(line) == "" {
			continue
		}
		match := risTagPattern.FindStringSubmatch(line)
		if match == nil {
			// Non-tag line: continue the previous field inside a record,
			// otherwise it is a rejected import line.
			if current != nil && lastTag != "" {
				current.appendField(lastTag, line, lineNo)
				continue
			}
			result.Diagnostics = append(result.Diagnostics, badTag(lineNo, line))
			continue
		}
		tag, value := match[1], match[2]
		switch tag {
		case "TY":
			finalize()
			current = newRaw(lineNo)
			current.fields["TY"] = strings.TrimSpace(value)
			current.fieldLine["TY"] = lineNo
			lastTag = "TY"
		case "ER":
			finalize()
		default:
			if current == nil {
				result.Diagnostics = append(result.Diagnostics, badTag(lineNo, line))
				continue
			}
			if tag == "AU" {
				current.authors = append(current.authors, strings.TrimSpace(value))
				current.fields["AU"] = strings.TrimSpace(value)
				current.fieldLine["AU"] = lineNo
			} else {
				current.appendField(tag, value, lineNo)
			}
			lastTag = tag
		}
	}
	finalize()
	return result
}

func parseNBIB(lines []string) Parsed {
	result := Parsed{Format: FormatNBIB, Records: []Record{}, Diagnostics: []Diagnostic{}}
	var current *rawRecord
	var fau, au []string
	lastTag := ""
	finalize := func() {
		if current == nil {
			return
		}
		authors := fau
		if len(authors) == 0 {
			authors = au
		}
		current.authors = append([]string{}, authors...)
		result.Records = append(result.Records, current.finalize(len(result.Records)+1, FormatNBIB, &result.Diagnostics))
		current = nil
		fau, au = nil, nil
		lastTag = ""
	}
	for i, line := range lines {
		lineNo := i + 1
		if strings.TrimSpace(line) == "" {
			finalize()
			continue
		}
		match := nbibTagPattern.FindStringSubmatch(line)
		if match == nil {
			if current != nil && lastTag != "" {
				// Wrapped MEDLINE values are indented continuations.
				current.appendField(lastTag, line, lineNo)
				continue
			}
			result.Diagnostics = append(result.Diagnostics, badTag(lineNo, line))
			continue
		}
		tag, value := match[1], strings.TrimSpace(match[2])
		if tag == "PMID" {
			finalize()
			current = newRaw(lineNo)
			current.fields["PMID"] = value
			current.fieldLine["PMID"] = lineNo
			lastTag = "PMID"
			continue
		}
		if current == nil {
			result.Diagnostics = append(result.Diagnostics, badTag(lineNo, line))
			continue
		}
		switch tag {
		case "FAU":
			fau = append(fau, value)
			current.fields["FAU"] = value
			current.fieldLine["FAU"] = lineNo
		case "AU":
			au = append(au, value)
			current.fields["AU"] = value
			current.fieldLine["AU"] = lineNo
		case "TI", "DP", "AB", "AID":
			current.appendField(tag, value, lineNo)
		default:
			current.appendField(tag, value, lineNo)
		}
		lastTag = tag
	}
	finalize()
	return result
}

// DedupRecord is one staged source record in deterministic order
// (source staging sequence, then position within the source).
type DedupRecord struct {
	Record
	SourceSHA256 string
}

// Cluster is one deduplicated study in a preview or an accepted snapshot.
type Cluster struct {
	Indexes             []int   `json:"-"`
	RepresentativeIndex int     `json:"representative_index"`
	Rule                string  `json:"rule"`
	DisplayAbstract     *string `json:"display_abstract,omitempty"`
}

type unionFind struct{ parent []int }

func newUnionFind(n int) *unionFind {
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	return &unionFind{parent: parent}
}

func (u *unionFind) find(x int) int {
	for u.parent[x] != x {
		u.parent[x] = u.parent[u.parent[x]]
		x = u.parent[x]
	}
	return x
}

func (u *unionFind) union(a, b int) {
	ra, rb := u.find(a), u.find(b)
	if ra != rb {
		u.parent[rb] = ra
	}
}

func normalizedSurnameOf(record Record) string {
	if record.FirstAuthorSurname == nil {
		return ""
	}
	return NormalizeSurname(*record.FirstAuthorSurname)
}

func normalizedTitleOf(record Record) string {
	if record.Title == nil {
		return ""
	}
	return NormalizeTitle(*record.Title)
}

// Dedup clusters records deterministically. Tier 1 unions records sharing a
// normalized DOI (rule "doi"). Tier 2 unions records with equal normalized
// titles, equal normalized first-author surnames, and years present within
// one (rule "fuzzy_title_author_year"). Clusters are ordered by their first
// member; the representative is the first member and the display abstract
// is the first non-empty abstract among members in input order.
func Dedup(records []DedupRecord) []Cluster {
	n := len(records)
	uf := newUnionFind(n)
	doiPairs := [][2]int{}
	byDOI := map[string]int{}
	for i, record := range records {
		if record.DOINormalized == nil || *record.DOINormalized == "" {
			continue
		}
		doi := *record.DOINormalized
		if first, ok := byDOI[doi]; ok {
			uf.union(first, i)
			doiPairs = append(doiPairs, [2]int{first, i})
		} else {
			byDOI[doi] = i
		}
	}
	fuzzyPairs := [][2]int{}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			a, b := records[i].Record, records[j].Record
			titleA, titleB := normalizedTitleOf(a), normalizedTitleOf(b)
			if titleA == "" || titleA != titleB {
				continue
			}
			surnameA, surnameB := normalizedSurnameOf(a), normalizedSurnameOf(b)
			if surnameA == "" || surnameA != surnameB {
				continue
			}
			if a.Year == nil || b.Year == nil {
				continue
			}
			diff := *a.Year - *b.Year
			if diff < 0 {
				diff = -diff
			}
			if diff > 1 {
				continue
			}
			uf.union(i, j)
			fuzzyPairs = append(fuzzyPairs, [2]int{i, j})
		}
	}
	members := map[int][]int{}
	order := []int{}
	for i := 0; i < n; i++ {
		root := uf.find(i)
		if _, seen := members[root]; !seen {
			order = append(order, root)
		}
		members[root] = append(members[root], i)
	}
	clusters := make([]Cluster, 0, len(order))
	for _, root := range order {
		idxs := members[root]
		cluster := Cluster{Indexes: idxs, RepresentativeIndex: idxs[0], Rule: RuleSingleton}
		for _, idx := range idxs {
			if records[idx].Abstract != nil && strings.TrimSpace(*records[idx].Abstract) != "" {
				abstract := *records[idx].Abstract
				cluster.DisplayAbstract = &abstract
				break
			}
		}
		if len(idxs) > 1 {
			inCluster := make(map[int]bool, len(idxs))
			for _, idx := range idxs {
				inCluster[idx] = true
			}
			cluster.Rule = RuleFuzzy
			for _, pair := range doiPairs {
				if inCluster[pair[0]] && inCluster[pair[1]] {
					cluster.Rule = RuleDOI
					break
				}
			}
			if cluster.Rule != RuleDOI {
				hasFuzzy := false
				for _, pair := range fuzzyPairs {
					if inCluster[pair[0]] && inCluster[pair[1]] {
						hasFuzzy = true
						break
					}
				}
				if !hasFuzzy {
					cluster.Rule = RuleSingleton
				}
			}
		}
		clusters = append(clusters, cluster)
	}
	// Order clusters by first member index.
	for i := 1; i < len(clusters); i++ {
		for j := i; j > 0 && clusters[j].Indexes[0] < clusters[j-1].Indexes[0]; j-- {
			clusters[j], clusters[j-1] = clusters[j-1], clusters[j]
		}
	}
	return clusters
}

// RecordHash derives one record's stable content hash: SHA-256 over the
// source file's SHA-256, the record position within its source, its
// normalized title, its year (empty when null), its normalized DOI (empty
// when null), and its normalized first-author surname (empty when null),
// joined with "|".
func RecordHash(record DedupRecord) string {
	year := ""
	if record.Year != nil {
		year = strconv.Itoa(*record.Year)
	}
	doi := ""
	if record.DOINormalized != nil {
		doi = *record.DOINormalized
	}
	parts := []string{
		record.SourceSHA256,
		strconv.Itoa(record.Position),
		normalizedTitleOf(record.Record),
		year,
		doi,
		normalizedSurnameOf(record.Record),
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}

// SnapshotFingerprint is SHA-256 over canonical JSON of
// {protocol_fingerprint, dedup_algorithm_version, record_hashes (sorted),
// studies (each study's sorted record hashes; studies sorted by their
// first hash)}. protocolFingerprint is the exact approved-protocol
// fingerprint bound at acceptance.
func SnapshotFingerprint(protocolFingerprint string, records []DedupRecord, clusters []Cluster) string {
	hashes := make([]string, len(records))
	for i, record := range records {
		hashes[i] = RecordHash(record)
	}
	sortedHashes := append([]string{}, hashes...)
	sortStrings(sortedHashes)
	studies := make([][]string, 0, len(clusters))
	for _, cluster := range clusters {
		member := make([]string, 0, len(cluster.Indexes))
		for _, idx := range cluster.Indexes {
			member = append(member, hashes[idx])
		}
		sortStrings(member)
		studies = append(studies, member)
	}
	for i := 1; i < len(studies); i++ {
		for j := i; j > 0 && len(studies[j]) > 0 && (len(studies[j-1]) == 0 || studies[j][0] < studies[j-1][0]); j-- {
			studies[j], studies[j-1] = studies[j-1], studies[j]
		}
	}
	payload := struct {
		ProtocolFingerprint   string     `json:"protocol_fingerprint"`
		DedupAlgorithmVersion string     `json:"dedup_algorithm_version"`
		RecordHashes          []string   `json:"record_hashes"`
		Studies               [][]string `json:"studies"`
	}{protocolFingerprint, DedupAlgorithmVersion, sortedHashes, studies}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
