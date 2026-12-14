// Package pubmed adapts NCBI's E-utilities for PubMed to the discovery
// provider contract. A page takes two calls, ESearch for matching PMIDs and
// their total followed by EFetch for the article details, and free text is
// scoped to title and abstract because that is where screening reads.
package pubmed

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"app/internal/discovery"
	"app/internal/providers/httpx"
)

const Key = "pubmed"

// toolName identifies this client to NCBI, which asks E-utilities callers to
// send a tool name and, when available, a contact email.
const toolName = "NexusScholar"

const (
	// maxPageSize keeps one EFetch URL below NCBI's guidance to switch to POST
	// after about 200 identifiers.
	maxPageSize = 200
	// maxRecords is the deepest result ESearch serves for PubMed; going further
	// needs the history server, which this adapter does not use.
	maxRecords = 10_000
)

const paramTerm = "term"

type Config struct {
	Enabled      bool
	BaseURL      string
	ContactEmail func() string
	HTTPClient   *http.Client
}

type Provider struct{ config Config }

func New(config Config) *Provider {
	if config.BaseURL == "" {
		config.BaseURL = "https://eutils.ncbi.nlm.nih.gov/entrez/eutils"
	}
	config.BaseURL = strings.TrimRight(config.BaseURL, "/")
	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{Timeout: 20 * time.Second}
	}
	return &Provider{config: config}
}

func (p *Provider) Describe() discovery.Descriptor {
	descriptor := discovery.Descriptor{
		Key: Key, Label: "PubMed", Version: "pubmed-v1",
		Available:  p.config.Enabled,
		Purposes:   []string{discovery.PurposeHarvest, discovery.PurposeExploratory, discovery.PurposeRecall},
		Credential: "not_required",
		Capabilities: discovery.Capabilities{
			Search: true, BooleanOperators: true, FieldedSearch: true, YearRange: true,
			LanguageFilter: false, OpenAccessFilter: false, CursorPaging: true, ResolveByDOI: true,
			MaxPageSize: maxPageSize, MaxRecords: discovery.GlobalCeiling,
		},
	}
	if !descriptor.Available {
		descriptor.DisabledReason = "live provider access is disabled; set NEXUS_DISCOVERY=live"
	}
	return descriptor
}

func (p *Provider) Translate(query discovery.Query) (discovery.TranslatedQuery, error) {
	if err := query.Validate(); err != nil {
		return discovery.TranslatedQuery{}, err
	}
	query = query.Normalize()
	query, sanitized := query.Sanitized()
	text, report, err := buildTerm(query)
	if err != nil {
		return discovery.TranslatedQuery{}, err
	}
	translated := discovery.TranslatedQuery{
		Provider: Key,
		Applied:  []string{"boolean_operators", "fielded_search", "title_and_abstract_search"},
		Notes: []string{
			"every PubMed term is scoped with [tiab] (title, abstract and author keywords) and keeps its concept's AND/OR grouping in parentheses",
		},
	}
	if sanitized > 0 {
		translated.Notes = append(translated.Notes, "removed provider syntax punctuation from the executed query; the approved plan is unchanged")
	}
	if report.tags > 0 {
		translated.Notes = append(translated.Notes, "removed field-tag syntax from the terms because every term is scoped to [tiab]; the approved plan is unchanged")
	}
	if report.phrases {
		translated.Notes = append(translated.Notes, "multi-word terms are sent as quoted phrases; PubMed may split a phrase it does not recognize and re-search its words, so check the provider translation")
	}
	if len(report.stopwords) > 0 {
		translated.Notes = append(translated.Notes, "PubMed may ignore stop words in: "+reportStopwords(report.stopwords))
	}
	if report.negated > 0 {
		translated.Notes = append(translated.Notes, "terms prefixed with '-' were excluded with NOT after the positive expression")
	}
	if query.FromYear != nil || query.ToYear != nil {
		text = "(" + text + ") AND " + dateClause(query.FromYear, query.ToYear)
		if query.FromYear != nil {
			translated.Applied = append(translated.Applied, "from_year")
		}
		if query.ToYear != nil {
			translated.Applied = append(translated.Applied, "to_year")
		}
		translated.Notes = append(translated.Notes, "the year range is sent as PubMed publication-date syntax such as 2018:2024[dp], which includes both print and electronic publication dates")
		if query.FromYear == nil || query.ToYear == nil {
			translated.Notes = append(translated.Notes, "a one-sided year range is padded with 1000 or 3000 because PubMed date ranges need both bounds")
		}
	}
	if len(query.Languages) > 0 {
		translated.Unapplied = append(translated.Unapplied, "languages")
		translated.Notes = append(translated.Notes, "PubMed indexes languages with its own three-letter values, so the requested ISO codes are not mapped; they remain plan metadata")
	}
	if query.OpenAccess {
		translated.Unapplied = append(translated.Unapplied, "open_access")
		translated.Notes = append(translated.Notes, "PubMed search has no open-access filter; no access claim is made for its records")
	}
	translated.Notes = append(translated.Notes, "PubMed pages with retstart offsets, so results can repeat or shift when the index changes between pages")
	translated.Query = text
	translated.Params = []discovery.Param{{Name: paramTerm, Value: text}}
	return translated, nil
}

func (p *Provider) Fetch(ctx context.Context, translated discovery.TranslatedQuery, cursor discovery.Cursor, pageSize int) (discovery.Batch, error) {
	if pageSize < 1 {
		pageSize = discovery.DefaultPageSize
	}
	pageSize = min(pageSize, maxPageSize)
	term := ""
	for _, param := range translated.Params {
		if param.Name == paramTerm {
			term = param.Value
		}
	}
	if strings.TrimSpace(term) == "" {
		return discovery.Batch{}, invalidResponse("the translated query carried no PubMed term")
	}
	start := cursor.Offset
	if start < 0 {
		start = 0
	}
	if start >= maxRecords {
		return discovery.Batch{
			Records:  []discovery.Record{},
			Next:     discovery.Cursor{Offset: start},
			Warnings: []string{"PubMed ESearch serves at most 10000 results per query; paging stopped at the provider cap"},
		}, nil
	}
	ids, total, warnings, err := p.search(ctx, term, start, min(pageSize, maxRecords-start))
	if err != nil {
		return discovery.Batch{}, err
	}
	batch := discovery.Batch{Records: []discovery.Record{}, Warnings: warnings, Total: &total}
	if len(ids) == 0 {
		batch.Next = discovery.Cursor{Offset: start}
		return batch, nil
	}
	records, detailWarnings, err := p.details(ctx, ids)
	if err != nil {
		return discovery.Batch{}, err
	}
	if len(records) == 0 {
		return discovery.Batch{}, invalidResponse("PubMed returned no article details for the requested identifiers")
	}
	batch.Warnings = append(batch.Warnings, detailWarnings...)
	batch.Records = records
	batch.Next = discovery.Cursor{Offset: start + len(ids)}
	batch.HasMore = start+len(ids) < total
	return batch, nil
}

// Resolve answers DOI lookups through ESearch's [doi] field and PMID lookups
// straight through EFetch.
func (p *Provider) Resolve(ctx context.Context, id discovery.Identifier) (discovery.Record, error) {
	if doi := discovery.NormalizeDOI(id.DOI); doi != "" {
		ids, _, _, err := p.search(ctx, doiTerm(doi), 0, 5)
		if err != nil {
			return discovery.Record{}, err
		}
		if len(ids) == 0 {
			return discovery.Record{}, notFound("PubMed returned no record for the DOI")
		}
		return p.detail(ctx, ids[0])
	}
	if pmid := normalizeID(id.ProviderID); pmid != "" {
		if !isDigits(pmid) {
			return discovery.Record{}, &discovery.ProviderError{Provider: Key, Code: discovery.CodeBadRequest, Message: "PubMed identifiers must be numeric PMIDs"}
		}
		return p.detail(ctx, pmid)
	}
	return discovery.Record{}, &discovery.ProviderError{Provider: Key, Code: discovery.CodeBadRequest, Message: "PubMed lookups require a DOI or PMID"}
}

func (p *Provider) detail(ctx context.Context, pmid string) (discovery.Record, error) {
	records, _, err := p.details(ctx, []string{pmid})
	if err != nil {
		return discovery.Record{}, err
	}
	if len(records) == 0 {
		return discovery.Record{}, notFound("PubMed returned no record for the identifier")
	}
	return records[0], nil
}

func (p *Provider) search(ctx context.Context, term string, start, size int) ([]string, int, []string, error) {
	values := p.common()
	values.Set("db", "pubmed")
	values.Set("term", term)
	values.Set("retstart", strconv.Itoa(start))
	values.Set("retmax", strconv.Itoa(size))
	values.Set("retmode", "json")
	body, err := httpx.Get(ctx, p.config.HTTPClient, Key, p.config.BaseURL+"/esearch.fcgi?"+values.Encode(), nil)
	if err != nil {
		return nil, 0, nil, err
	}
	var envelope searchEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, 0, nil, invalidResponse("the PubMed search response was not JSON")
	}
	if message := rawText(envelope.Error); message != "" {
		return nil, 0, nil, failure(message)
	}
	if message := strings.TrimSpace(envelope.Result.Error); message != "" {
		return nil, 0, nil, failure(message)
	}
	countText := strings.TrimSpace(string(envelope.Result.Count))
	count, convErr := strconv.Atoi(countText)
	if convErr != nil {
		if countText != "" {
			if mapped := failure(countText); mapped.Code != discovery.CodeBadRequest {
				return nil, 0, nil, mapped
			}
		}
		return nil, 0, nil, invalidResponse("the PubMed search response did not include a numeric result count")
	}
	if count < 0 {
		return nil, 0, nil, invalidResponse("the PubMed search response reported a negative result count")
	}
	return envelope.Result.IDs, count, envelope.Result.warnings(), nil
}

func (p *Provider) details(ctx context.Context, ids []string) ([]discovery.Record, []string, error) {
	if len(ids) == 0 {
		return []discovery.Record{}, nil, nil
	}
	values := p.common()
	values.Set("db", "pubmed")
	values.Set("id", strings.Join(ids, ","))
	values.Set("retmode", "xml")
	body, err := httpx.Get(ctx, p.config.HTTPClient, Key, p.config.BaseURL+"/efetch.fcgi?"+values.Encode(), http.Header{"Accept": []string{"application/xml"}})
	if err != nil {
		return nil, nil, err
	}
	var errorDocument errorEnvelope
	if xml.Unmarshal(body, &errorDocument) == nil && strings.TrimSpace(errorDocument.Error) != "" {
		return nil, nil, failure(errorDocument.Error)
	}
	var set articleSet
	if err := xml.Unmarshal(body, &set); err != nil {
		return nil, nil, invalidResponse("the PubMed details response was not a PubmedArticleSet")
	}
	warnings := []string{}
	records := make([]discovery.Record, 0, len(set.Articles)+len(set.Books))
	for _, article := range set.Articles {
		records = append(records, article.record())
	}
	for _, book := range set.Books {
		records = append(records, book.record())
	}
	deleted := []string{}
	for _, citation := range set.Deletes {
		deleted = append(deleted, citation.PMIDs...)
	}
	if len(deleted) > 0 {
		warnings = append(warnings, fmt.Sprintf("PubMed reported %d deleted citation(s): %s", len(deleted), shorten(strings.Join(deleted, ", "), 120)))
	}
	if len(records) < len(ids) {
		warnings = append(warnings, fmt.Sprintf("PubMed returned details for %d of %d requested identifiers", len(records), len(ids)))
	}
	return records, warnings, nil
}

func (p *Provider) common() url.Values {
	values := url.Values{}
	values.Set("tool", toolName)
	if email := p.email(); email != "" {
		values.Set("email", email)
	}
	return values
}

func (p *Provider) email() string {
	if p.config.ContactEmail == nil {
		return ""
	}
	return strings.TrimSpace(p.config.ContactEmail())
}

type termReport struct {
	negated   int
	tags      int
	phrases   bool
	stopwords []string
}

func buildTerm(query discovery.Query) (string, termReport, error) {
	report := termReport{}
	groups := []string{}
	excluded := []string{}
	for _, concept := range query.Concepts {
		operator := "OR"
		if concept.Operator == "AND" {
			operator = "AND"
		}
		clauses := []string{}
		for _, raw := range concept.Terms {
			term := strings.TrimSpace(raw)
			negated := strings.HasPrefix(term, "-")
			if negated {
				term = strings.TrimSpace(strings.TrimPrefix(term, "-"))
			}
			if tagSyntax.MatchString(term) || strings.ContainsAny(term, "[]") {
				report.tags++
			}
			cleaned := cleanTerm(term)
			if cleaned == "" {
				continue
			}
			if strings.ContainsAny(cleaned, " \t") {
				report.phrases = true
			}
			if isBareStopword(cleaned) {
				report.stopwords = append(report.stopwords, cleaned)
			}
			clause := scope(cleaned)
			if negated {
				report.negated++
				excluded = append(excluded, clause)
				continue
			}
			clauses = append(clauses, clause)
		}
		if len(clauses) == 0 {
			continue
		}
		group := strings.Join(clauses, " "+operator+" ")
		if len(clauses) > 1 {
			group = "(" + group + ")"
		}
		groups = append(groups, group)
	}
	if len(groups) == 0 {
		return "", report, &discovery.Invalid{Field: "query.concepts", Message: "provide at least one positive search term"}
	}
	text := strings.Join(groups, " AND ")
	if len(excluded) > 0 {
		guard := strings.Join(excluded, " OR ")
		if len(excluded) > 1 {
			guard = "(" + guard + ")"
		}
		text += " NOT " + guard
	}
	return text, report, nil
}

var tagSyntax = regexp.MustCompile(`\[[^\]]*\]`)

// cleanTerm drops field-tag syntax so a term can never carry its own [tag]
// into the scoped query.
func cleanTerm(term string) string {
	cleaned := tagSyntax.ReplaceAllString(term, " ")
	cleaned = strings.NewReplacer("[", " ", "]", " ").Replace(cleaned)
	return strings.Join(strings.Fields(cleaned), " ")
}

func scope(term string) string {
	if needsQuote(term) {
		return `"` + term + `"[tiab]`
	}
	return term + "[tiab]"
}

func needsQuote(term string) bool {
	if strings.ContainsAny(term, " \t") {
		return true
	}
	switch strings.ToUpper(term) {
	case "AND", "OR", "NOT":
		return true
	}
	return false
}

func isBareStopword(term string) bool {
	if needsQuote(term) {
		return false
	}
	return stopwords[strings.ToLower(term)]
}

func reportStopwords(words []string) string {
	seen := map[string]bool{}
	unique := []string{}
	for _, word := range words {
		key := strings.ToLower(word)
		if !seen[key] {
			seen[key] = true
			unique = append(unique, word)
		}
	}
	const visible = 5
	report := strings.Join(unique[:min(len(unique), visible)], ", ")
	if len(unique) > visible {
		report += fmt.Sprintf(" and %d more", len(unique)-visible)
	}
	return report
}

func dateClause(from, to *int) string {
	low, high := 1000, 3000
	if from != nil {
		low = *from
	}
	if to != nil {
		high = *to
	}
	return strconv.Itoa(low) + ":" + strconv.Itoa(high) + "[dp]"
}

func doiTerm(doi string) string {
	cleaned := strings.NewReplacer(`"`, " ", "[", " ", "]", " ").Replace(doi)
	return `"` + collapse(cleaned) + `"[doi]`
}

type searchEnvelope struct {
	Error  json.RawMessage `json:"error"`
	Result searchResult    `json:"esearchresult"`
}

type searchResult struct {
	Count            flexString                 `json:"count"`
	RetMax           flexString                 `json:"retmax"`
	RetStart         flexString                 `json:"retstart"`
	IDs              []string                   `json:"idlist"`
	QueryTranslation string                     `json:"querytranslation"`
	Error            string                     `json:"ERROR"`
	WarningList      map[string]json.RawMessage `json:"warninglist"`
	ErrorList        map[string]json.RawMessage `json:"errorlist"`
}

// flexString accepts the string-encoded numbers ESearch returns while staying
// tolerant of a plain JSON number.
type flexString string

func (f *flexString) UnmarshalJSON(raw []byte) error {
	text := strings.TrimSpace(string(raw))
	if text == "null" {
		*f = ""
		return nil
	}
	if strings.HasPrefix(text, `"`) {
		var decoded string
		if err := json.Unmarshal(raw, &decoded); err != nil {
			return err
		}
		*f = flexString(decoded)
		return nil
	}
	*f = flexString(text)
	return nil
}

func (r searchResult) warnings() []string {
	out := flatten("warning", r.WarningList)
	return append(out, flatten("error", r.ErrorList)...)
}

func flatten(kind string, entries map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(entries))
	for key := range entries {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := []string{}
	for _, key := range keys {
		values := rawList(entries[key])
		if len(values) == 0 {
			continue
		}
		out = append(out, "PubMed "+kind+" "+key+": "+shorten(strings.Join(values, "; "), 160))
		if len(out) == 5 {
			break
		}
	}
	return out
}

func rawList(raw json.RawMessage) []string {
	var values []string
	if json.Unmarshal(raw, &values) == nil {
		compacted := make([]string, 0, len(values))
		for _, value := range values {
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				compacted = append(compacted, trimmed)
			}
		}
		return compacted
	}
	var value string
	if json.Unmarshal(raw, &value) == nil && strings.TrimSpace(value) != "" {
		return []string{strings.TrimSpace(value)}
	}
	return nil
}

func rawText(raw json.RawMessage) string {
	text := strings.TrimSpace(string(raw))
	if text == "" || text == "null" {
		return ""
	}
	var message string
	if json.Unmarshal(raw, &message) == nil {
		return strings.TrimSpace(message)
	}
	var object map[string]any
	if json.Unmarshal(raw, &object) == nil {
		for _, key := range []string{"message", "error", "detail", "reason"} {
			if value, ok := object[key].(string); ok && strings.TrimSpace(value) != "" {
				return strings.TrimSpace(value)
			}
		}
	}
	return text
}

type errorEnvelope struct {
	XMLName xml.Name
	Error   string `xml:"ERROR"`
}

type articleSet struct {
	XMLName  xml.Name            `xml:"PubmedArticleSet"`
	Articles []pubmedArticle     `xml:"PubmedArticle"`
	Books    []pubmedBookArticle `xml:"PubmedBookArticle"`
	Deletes  []deleteCitation    `xml:"DeleteCitation"`
}

type deleteCitation struct {
	PMIDs []string `xml:"PMID"`
}

type pubmedArticle struct {
	Citation medlineCitation `xml:"MedlineCitation"`
	Data     pubmedData      `xml:"PubmedData"`
}

type medlineCitation struct {
	PMID    string  `xml:"PMID"`
	Article article `xml:"Article"`
}

type article struct {
	Title        richText      `xml:"ArticleTitle"`
	Abstract     abstract      `xml:"Abstract"`
	Authors      []author      `xml:"AuthorList>Author"`
	Journal      journal       `xml:"Journal"`
	Types        []string      `xml:"PublicationTypeList>PublicationType"`
	ELocationIDs []elocationID `xml:"ELocationID"`
	ArticleDates []pubDate     `xml:"ArticleDate"`
}

type journal struct {
	Title           string `xml:"Title"`
	ISOAbbreviation string `xml:"ISOAbbreviation"`
	JournalIssue    struct {
		PubDate pubDate `xml:"PubDate"`
	} `xml:"JournalIssue"`
}

func (j journal) venue() string {
	if title := collapse(j.Title); title != "" {
		return title
	}
	return collapse(j.ISOAbbreviation)
}

type pubDate struct {
	Year        string `xml:"Year"`
	Month       string `xml:"Month"`
	Day         string `xml:"Day"`
	Season      string `xml:"Season"`
	MedlineDate string `xml:"MedlineDate"`
}

var yearPattern = regexp.MustCompile(`\b\d{4}\b`)

func (d pubDate) year() *int {
	if year := parseYear(d.Year); year != nil {
		return year
	}
	return parseYear(d.MedlineDate)
}

func parseYear(raw string) *int {
	match := yearPattern.FindString(strings.TrimSpace(raw))
	if match == "" {
		return nil
	}
	year, err := strconv.Atoi(match)
	if err != nil || year < 1000 || year > 3000 {
		return nil
	}
	return &year
}

type author struct {
	LastName       string `xml:"LastName"`
	ForeName       string `xml:"ForeName"`
	Initials       string `xml:"Initials"`
	CollectiveName string `xml:"CollectiveName"`
}

func (a author) name() string {
	if name := collapse(a.CollectiveName); name != "" {
		return name
	}
	given := collapse(a.ForeName)
	if given == "" {
		given = collapse(a.Initials)
	}
	return collapse(strings.TrimSpace(given + " " + collapse(a.LastName)))
}

type abstract struct {
	Texts []abstractText `xml:"AbstractText"`
}

func (a abstract) text() string {
	parts := make([]string, 0, len(a.Texts))
	for _, text := range a.Texts {
		value := collapse(text.Text)
		if value == "" {
			continue
		}
		label := collapse(text.Label)
		if label == "" {
			label = collapse(text.NlmCategory)
		}
		if label != "" {
			value = label + ": " + value
		}
		parts = append(parts, value)
	}
	return strings.Join(parts, " ")
}

type abstractText struct {
	Label       string
	NlmCategory string
	Text        string
}

func (a *abstractText) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	for _, attr := range start.Attr {
		switch attr.Name.Local {
		case "Label":
			a.Label = attr.Value
		case "NlmCategory":
			a.NlmCategory = attr.Value
		}
	}
	text, err := elementText(decoder, start)
	if err != nil {
		return err
	}
	a.Text = text
	return nil
}

// richText keeps the text of an element that may contain inline markup such as
// <i> or <sup>, which PubMed uses inside titles and abstracts.
type richText string

func (t *richText) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	text, err := elementText(decoder, start)
	if err != nil {
		return err
	}
	*t = richText(text)
	return nil
}

func elementText(decoder *xml.Decoder, start xml.StartElement) (string, error) {
	var text strings.Builder
	depth := 1
	for depth > 0 {
		token, err := decoder.Token()
		if err != nil {
			return "", err
		}
		switch token := token.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			text.Write(token)
		}
	}
	return text.String(), nil
}

type elocationID struct {
	Type  string `xml:"EIdType,attr"`
	Value string `xml:",chardata"`
}

type pubmedData struct {
	ArticleIDs []articleID `xml:"ArticleIdList>ArticleId"`
}

func (d pubmedData) doi() string {
	for _, id := range d.ArticleIDs {
		if strings.EqualFold(strings.TrimSpace(id.Type), "doi") {
			return discovery.NormalizeDOI(id.Value)
		}
	}
	return ""
}

type articleID struct {
	Type  string `xml:"IdType,attr"`
	Value string `xml:",chardata"`
}

func (a article) doi() string {
	for _, id := range a.ELocationIDs {
		if strings.EqualFold(strings.TrimSpace(id.Type), "doi") {
			return discovery.NormalizeDOI(id.Value)
		}
	}
	return ""
}

func (a article) year() *int {
	if year := a.Journal.JournalIssue.PubDate.year(); year != nil {
		return year
	}
	for _, date := range a.ArticleDates {
		if year := date.year(); year != nil {
			return year
		}
	}
	return nil
}

func (a pubmedArticle) record() discovery.Record {
	article := a.Citation.Article
	record := discovery.Record{
		Provider:   Key,
		ProviderID: strings.TrimSpace(a.Citation.PMID),
		Title:      collapse(string(article.Title)),
		Authors:    []string{},
		Abstract:   article.Abstract.text(),
		Venue:      article.Journal.venue(),
		Type:       first(article.Types),
		DOI:        a.Data.doi(),
	}
	if record.DOI == "" {
		record.DOI = article.doi()
	}
	if year := article.year(); year != nil {
		record.Year = year
	}
	for _, author := range article.Authors {
		if name := author.name(); name != "" {
			record.Authors = append(record.Authors, name)
		}
	}
	finish(&record)
	return record
}

type pubmedBookArticle struct {
	Document bookDocument `xml:"BookDocument"`
	Data     pubmedData   `xml:"PubmedBookData"`
}

type bookDocument struct {
	PMID         string        `xml:"PMID"`
	Title        richText      `xml:"ArticleTitle"`
	Abstract     abstract      `xml:"Abstract"`
	Authors      []author      `xml:"AuthorList>Author"`
	Book         book          `xml:"Book"`
	Types        []string      `xml:"PublicationType"`
	ELocationIDs []elocationID `xml:"ELocationID"`
}

type book struct {
	Title           string  `xml:"BookTitle"`
	Publisher       string  `xml:"Publisher"`
	PublicationDate pubDate `xml:"PubDate"`
}

func (b book) venue() string {
	if title := collapse(b.Title); title != "" {
		return title
	}
	return collapse(b.Publisher)
}

func (b pubmedBookArticle) record() discovery.Record {
	document := b.Document
	record := discovery.Record{
		Provider:   Key,
		ProviderID: strings.TrimSpace(document.PMID),
		Title:      collapse(string(document.Title)),
		Authors:    []string{},
		Abstract:   document.Abstract.text(),
		Venue:      document.Book.venue(),
		Type:       first(document.Types),
		DOI:        b.Data.doi(),
	}
	if record.DOI == "" {
		for _, id := range document.ELocationIDs {
			if strings.EqualFold(strings.TrimSpace(id.Type), "doi") {
				record.DOI = discovery.NormalizeDOI(id.Value)
				break
			}
		}
	}
	if year := document.Book.PublicationDate.year(); year != nil {
		record.Year = year
	}
	for _, author := range document.Authors {
		if name := author.name(); name != "" {
			record.Authors = append(record.Authors, name)
		}
	}
	finish(&record)
	return record
}

func finish(record *discovery.Record) {
	if record.ProviderID != "" {
		record.URL = "https://pubmed.ncbi.nlm.nih.gov/" + record.ProviderID + "/"
	} else if record.DOI != "" {
		record.URL = "https://doi.org/" + record.DOI
	}
	if record.ProviderID == "" {
		record.ProviderID = record.DOI
	}
	if record.ProviderID == "" && discovery.TitleKey(record.Title) != "" {
		record.ProviderID = "pubmed-" + discovery.TitleKey(record.Title)
	}
}

func normalizeID(raw string) string {
	id := strings.TrimSpace(raw)
	lower := strings.ToLower(id)
	for _, prefix := range []string{"https://pubmed.ncbi.nlm.nih.gov/", "http://pubmed.ncbi.nlm.nih.gov/"} {
		if strings.HasPrefix(lower, prefix) {
			id = strings.Trim(strings.TrimSpace(id[len(prefix):]), "/")
			lower = strings.ToLower(id)
			break
		}
	}
	for _, prefix := range []string{"pmid:", "pubmed:", "pmid ", "pubmed "} {
		if strings.HasPrefix(lower, prefix) {
			return strings.TrimSpace(id[len(prefix):])
		}
	}
	return id
}

func isDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func failure(message string) *discovery.ProviderError {
	message = collapse(message)
	if message == "" {
		return &discovery.ProviderError{Provider: Key, Code: discovery.CodeBadRequest, Message: "PubMed rejected the request"}
	}
	lower := strings.ToLower(message)
	failure := &discovery.ProviderError{
		Provider: Key, Code: discovery.CodeBadRequest,
		Message: "PubMed rejected the request: " + shorten(message, 160),
	}
	switch {
	case strings.Contains(lower, "rate"), strings.Contains(lower, "too many requests"), strings.Contains(lower, "quota"):
		failure.Code = discovery.CodeRateLimited
		failure.Message = "PubMed rate limited the request: " + shorten(message, 160)
		failure.Retryable = true
	case strings.Contains(lower, "temporarily"), strings.Contains(lower, "try again"), strings.Contains(lower, "unavailable"),
		strings.Contains(lower, "backend failed"), strings.Contains(lower, "timed out"), strings.Contains(lower, "timeout"):
		failure.Code = discovery.CodeTemporary
		failure.Message = "PubMed is temporarily unavailable: " + shorten(message, 160)
		failure.Retryable = true
	case strings.Contains(lower, "api key"), strings.Contains(lower, "unauthorized"), strings.Contains(lower, "forbidden"):
		failure.Code = discovery.CodeAuth
	}
	return failure
}

func first(values []string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func collapse(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func shorten(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return strings.TrimSpace(string(runes[:limit])) + "..."
}

func invalidResponse(message string) error {
	return &discovery.ProviderError{Provider: Key, Code: discovery.CodeInvalidResponse, Message: message}
}

func notFound(message string) error {
	return &discovery.ProviderError{Provider: Key, Code: discovery.CodeNotFound, Message: message}
}

// PubMed stop words are ignored unless they appear inside a quoted phrase;
// only bare single-word terms are at risk, so only those are reported.
var stopwords = map[string]bool{
	"a": true, "about": true, "again": true, "all": true, "almost": true, "also": true,
	"although": true, "always": true, "among": true, "an": true, "and": true, "another": true,
	"any": true, "are": true, "as": true, "at": true, "be": true, "because": true, "been": true,
	"before": true, "being": true, "between": true, "both": true, "but": true, "by": true,
	"can": true, "could": true, "did": true, "do": true, "does": true, "done": true, "due": true,
	"during": true, "each": true, "either": true, "else": true, "enough": true, "especially": true,
	"etc": true, "even": true, "ever": true, "every": true, "few": true, "for": true, "from": true,
	"further": true, "had": true, "has": true, "have": true, "having": true, "he": true, "her": true,
	"here": true, "hers": true, "herself": true, "him": true, "himself": true, "his": true, "how": true,
	"however": true, "i": true, "if": true, "in": true, "into": true, "is": true, "it": true,
	"its": true, "itself": true, "just": true, "know": true, "large": true, "least": true, "less": true,
	"like": true, "likely": true, "may": true, "me": true, "might": true, "more": true, "most": true,
	"mostly": true, "must": true, "my": true, "neither": true, "no": true, "nor": true, "not": true,
	"now": true, "of": true, "off": true, "often": true, "on": true, "only": true, "or": true,
	"other": true, "our": true, "ours": true, "ourselves": true, "out": true, "over": true, "own": true,
	"rather": true, "really": true, "said": true, "same": true, "saw": true, "say": true, "says": true,
	"she": true, "should": true, "since": true, "so": true, "some": true, "such": true, "than": true,
	"that": true, "the": true, "their": true, "theirs": true, "them": true, "then": true, "there": true,
	"therefore": true, "these": true, "they": true, "this": true, "those": true, "though": true,
	"through": true, "thus": true, "to": true, "too": true, "under": true, "until": true, "up": true,
	"upon": true, "us": true, "use": true, "used": true, "using": true, "various": true, "very": true,
	"was": true, "we": true, "were": true, "what": true, "when": true, "where": true, "whether": true,
	"which": true, "while": true, "who": true, "whom": true, "whose": true, "why": true, "will": true,
	"with": true, "within": true, "without": true, "would": true, "yet": true, "you": true, "your": true,
	"yours": true, "yourself": true, "yourselves": true,
}

var _ discovery.Provider = (*Provider)(nil)
var _ discovery.Resolver = (*Provider)(nil)
