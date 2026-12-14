// Package arxiv adapts the arXiv Atom API to the discovery provider
// contract. It scopes boolean text to title and abstract, pages by start
// offset, and accounts for the requested year range locally because arXiv
// dates are submission dates rather than publication years.
package arxiv

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/internal/discovery"
	"app/internal/providers/httpx"
)

const Key = "arxiv"

const (
	// maxPageSize is arXiv's per-slice limit; a query serves at most
	// maxQueryResults entries in total.
	maxPageSize     = 2000
	maxQueryResults = 30000
	// maxSearchQueryLength keeps the encoded query URL bounded. It is a
	// client-side budget, not a documented arXiv limit.
	maxSearchQueryLength = 500
	// pageBudget bounds how many provider pages one Fetch may scan while the
	// local year filter is thinning results, so a hopeless query cannot walk
	// the whole result set in a single call.
	pageBudget = 30
)

const (
	paramSearchQuery = "search_query"
	paramStart       = "start"
	paramMaxResults  = "max_results"
	paramIDList      = "id_list"
	// Local params travel with the stored plan so a replay applies exactly the
	// same post-retrieval filters, but they are never sent to arXiv.
	paramFromYear = "local_from_year"
	paramToYear   = "local_to_year"
)

type Config struct {
	Enabled    bool
	BaseURL    string
	HTTPClient *http.Client
}

type Provider struct{ config Config }

func New(config Config) *Provider {
	if config.BaseURL == "" {
		config.BaseURL = "https://export.arxiv.org/api"
	}
	config.BaseURL = strings.TrimRight(config.BaseURL, "/")
	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{Timeout: 20 * time.Second}
	}
	return &Provider{config: config}
}

func (p *Provider) Describe() discovery.Descriptor {
	descriptor := discovery.Descriptor{
		Key: Key, Label: "arXiv", Version: "arxiv-v1",
		Available:  p.config.Enabled,
		Purposes:   []string{discovery.PurposeHarvest, discovery.PurposeExploratory, discovery.PurposeRecall},
		Credential: "not_required",
		Capabilities: discovery.Capabilities{
			Search: true, BooleanOperators: true, FieldedSearch: true, YearRange: false,
			LanguageFilter: false, OpenAccessFilter: true, CursorPaging: true, ResolveByDOI: false,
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
	translated := discovery.TranslatedQuery{Provider: Key}
	text, dropped, negated, slashes := buildSearchQuery(query)
	if text == "" {
		return discovery.TranslatedQuery{}, &discovery.Invalid{Field: "query.concepts", Message: "provide at least one positive search term"}
	}
	translated.Query = text
	translated.Applied = []string{"boolean_operators", "fielded_search", "title_and_abstract_search"}
	translated.Notes = []string{
		"arXiv receives ti:/abs: scoped boolean text; AND joins concepts and each concept's operator joins its terms",
	}
	if negated > 0 {
		translated.Notes = append(translated.Notes, "terms prefixed with '-' were excluded with a parenthesized ANDNOT after the positive expression")
	}
	if sanitized > 0 {
		translated.Notes = append(translated.Notes, "removed provider syntax punctuation from the executed query; the approved plan is unchanged")
	}
	if slashes > 0 {
		translated.Notes = append(translated.Notes, "removed backslashes that could escape arXiv's quoting from the executed terms")
	}
	if len(dropped) > 0 {
		translated.Notes = append(translated.Notes, "dropped phrases that did not fit the "+strconv.Itoa(maxSearchQueryLength)+"-character query budget: "+reportDropped(dropped))
	}
	params := []discovery.Param{{Name: paramSearchQuery, Value: text}}
	if query.FromYear != nil {
		params = append(params, discovery.Param{Name: paramFromYear, Value: strconv.Itoa(*query.FromYear)})
	}
	if query.ToYear != nil {
		params = append(params, discovery.Param{Name: paramToYear, Value: strconv.Itoa(*query.ToYear)})
	}
	if query.FromYear != nil || query.ToYear != nil {
		translated.Unapplied = append(translated.Unapplied, "year_range")
		translated.Notes = append(translated.Notes, "arXiv has no publication-year filter; the requested years are applied locally to each record's submission year and no provider total is reported")
	}
	if len(query.Languages) > 0 {
		translated.Unapplied = append(translated.Unapplied, "languages")
		translated.Notes = append(translated.Notes, "arXiv cannot filter by language; the requested languages remain plan metadata")
	}
	if query.OpenAccess {
		translated.Applied = append(translated.Applied, "open_access")
		translated.Notes = append(translated.Notes, "all arXiv records are open access, so an open-access request needs no filter parameter")
	}
	translated.Params = params
	return translated, nil
}

func (p *Provider) Fetch(ctx context.Context, translated discovery.TranslatedQuery, cursor discovery.Cursor, pageSize int) (discovery.Batch, error) {
	if pageSize < 1 {
		pageSize = discovery.DefaultPageSize
	}
	pageSize = min(pageSize, maxPageSize)
	values := url.Values{}
	var fromYear, toYear *int
	for _, param := range translated.Params {
		switch param.Name {
		case paramFromYear:
			if year, err := strconv.Atoi(param.Value); err == nil {
				fromYear = &year
			}
		case paramToYear:
			if year, err := strconv.Atoi(param.Value); err == nil {
				toYear = &year
			}
		default:
			values.Set(param.Name, param.Value)
		}
	}
	filtering := fromYear != nil || toYear != nil
	start := cursor.Offset
	if start < 0 {
		start = 0
	}
	batch := discovery.Batch{Records: []discovery.Record{}}
	for pages := 0; ; pages++ {
		if start >= maxQueryResults {
			batch.HasMore = false
			batch.Next = discovery.Cursor{Offset: start}
			batch.Warnings = append(batch.Warnings, fmt.Sprintf("arXiv serves at most %d results per query; paging stopped at the provider cap", maxQueryResults))
			return batch, nil
		}
		size := min(pageSize, maxQueryResults-start)
		values.Set(paramStart, strconv.Itoa(start))
		values.Set(paramMaxResults, strconv.Itoa(size))
		feed, err := p.query(ctx, values)
		if err != nil {
			return discovery.Batch{}, err
		}
		total := feed.total()
		start += len(feed.Entries)
		if !filtering && total != nil {
			reported := *total
			batch.Total = &reported
		}
		for _, entry := range feed.Entries {
			record := entry.record()
			if filtering && !withinYears(record.Year, fromYear, toYear) {
				continue
			}
			batch.Records = append(batch.Records, record)
		}
		more := len(feed.Entries) > 0
		switch {
		case !more:
		case total != nil:
			more = start < *total
		default:
			more = len(feed.Entries) >= size
		}
		full := !filtering || len(batch.Records) >= pageSize
		if !more || full || pages+1 >= pageBudget {
			if more && pages+1 >= pageBudget {
				batch.Warnings = append(batch.Warnings, fmt.Sprintf("the local year filter scanned %d provider pages without filling the page; paging stopped with more results possibly unread", pageBudget))
			}
			batch.HasMore = more
			batch.Next = discovery.Cursor{Offset: start}
			return batch, nil
		}
	}
}

// Resolve supports arXiv identifiers through id_list. The engine exposes
// known-item lookups only when ResolveByDOI is set, so this adapter is reached
// directly rather than through the engine's DOI-gated Resolve.
func (p *Provider) Resolve(ctx context.Context, id discovery.Identifier) (discovery.Record, error) {
	normalized := normalizeID(id.ProviderID)
	if normalized == "" {
		if discovery.NormalizeDOI(id.DOI) != "" {
			return discovery.Record{}, &discovery.ProviderError{Provider: Key, Code: discovery.CodeBadRequest, Message: "arXiv does not support DOI lookups; provide an arXiv identifier"}
		}
		return discovery.Record{}, &discovery.ProviderError{Provider: Key, Code: discovery.CodeBadRequest, Message: "provide an arXiv identifier"}
	}
	values := url.Values{}
	values.Set(paramIDList, normalized)
	feed, err := p.query(ctx, values)
	if err != nil {
		return discovery.Record{}, err
	}
	if len(feed.Entries) == 0 {
		return discovery.Record{}, &discovery.ProviderError{Provider: Key, Code: discovery.CodeNotFound, Message: "arXiv returned no paper for the identifier"}
	}
	return feed.Entries[0].record(), nil
}

func (p *Provider) query(ctx context.Context, values url.Values) (atomFeed, error) {
	rawURL := p.config.BaseURL + "/query?" + values.Encode()
	body, err := httpx.Get(ctx, p.config.HTTPClient, Key, rawURL, http.Header{"Accept": []string{"application/atom+xml"}})
	if err != nil {
		return atomFeed{}, err
	}
	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return atomFeed{}, invalidResponse("the arXiv response was not an Atom feed")
	}
	for _, entry := range feed.Entries {
		if entry.isError() {
			return atomFeed{}, entry.failure()
		}
	}
	return feed, nil
}

type atomFeed struct {
	XMLName      xml.Name    `xml:"feed"`
	TotalResults string      `xml:"http://a9.com/-/spec/opensearch/1.1/ totalResults"`
	Entries      []atomEntry `xml:"entry"`
}

func (f atomFeed) total() *int {
	value, err := strconv.Atoi(strings.TrimSpace(f.TotalResults))
	if err != nil || value < 0 {
		return nil
	}
	return &value
}

type atomEntry struct {
	ID              string         `xml:"id"`
	Title           string         `xml:"title"`
	Summary         string         `xml:"summary"`
	Published       string         `xml:"published"`
	Authors         []atomAuthor   `xml:"author"`
	Links           []atomLink     `xml:"link"`
	Categories      []atomCategory `xml:"category"`
	PrimaryCategory atomCategory   `xml:"http://arxiv.org/schemas/atom primary_category"`
	DOI             string         `xml:"http://arxiv.org/schemas/atom doi"`
	JournalRef      string         `xml:"http://arxiv.org/schemas/atom journal_ref"`
}

type atomAuthor struct {
	Name string `xml:"name"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
}

type atomCategory struct {
	Term string `xml:"term,attr"`
}

// isError recognizes arXiv's error entries, which arrive inside an HTTP 200
// Atom feed instead of a status code.
func (e atomEntry) isError() bool {
	return strings.Contains(e.ID, "/api/errors#") ||
		(strings.EqualFold(strings.TrimSpace(e.Title), "error") && strings.TrimSpace(e.Published) == "")
}

func (e atomEntry) failure() *discovery.ProviderError {
	message := collapse(e.Summary)
	if message == "" {
		message = collapse(e.Title)
	}
	if message == "" {
		message = "the provider returned an error entry"
	}
	message = shorten(message, 160)
	failure := &discovery.ProviderError{Provider: Key, Message: "arXiv rejected the request: " + message}
	lower := strings.ToLower(message)
	switch {
	case strings.Contains(lower, "rate"), strings.Contains(lower, "exceeded"), strings.Contains(lower, "too many"):
		failure.Code = discovery.CodeRateLimited
		failure.Message = "arXiv rate limited the request: " + message
		failure.Retryable = true
	case strings.Contains(lower, "unavailable"), strings.Contains(lower, "try again"),
		strings.Contains(lower, "timeout"), strings.Contains(lower, "timed out"):
		failure.Code = discovery.CodeTemporary
		failure.Retryable = true
	default:
		failure.Code = discovery.CodeBadRequest
	}
	return failure
}

var versionSuffix = regexp.MustCompile(`v\d+$`)

func (e atomEntry) record() discovery.Record {
	record := discovery.Record{
		Provider: Key, ProviderID: arxivID(e.ID), Title: collapse(e.Title),
		DOI: discovery.NormalizeDOI(e.DOI), Abstract: collapse(e.Summary),
		Authors: []string{}, OpenAccess: true, Type: "preprint",
	}
	for _, author := range e.Authors {
		if name := collapse(author.Name); name != "" {
			record.Authors = append(record.Authors, name)
		}
	}
	if year := submissionYear(e.Published); year != nil {
		record.Year = year
	}
	if venue := collapse(e.JournalRef); venue != "" {
		record.Venue = venue
	} else if category := primaryCategory(e); category != "" {
		record.Venue = "arXiv " + category
	}
	for _, link := range e.Links {
		if link.Rel == "alternate" && strings.TrimSpace(link.Href) != "" {
			record.URL = strings.TrimSpace(link.Href)
			break
		}
	}
	if record.URL == "" && record.ProviderID != "" {
		record.URL = "https://arxiv.org/abs/" + record.ProviderID
	}
	if record.ProviderID == "" {
		record.ProviderID = record.DOI
	}
	if record.ProviderID == "" && discovery.TitleKey(record.Title) != "" {
		record.ProviderID = "arxiv-" + discovery.TitleKey(record.Title)
	}
	return record
}

// arxivID keeps the stable abs path segment and drops the version so the same
// paper does not become a new identity when it is revised.
func arxivID(raw string) string {
	id := strings.TrimSpace(raw)
	if index := strings.Index(id, "/abs/"); index >= 0 {
		id = id[index+len("/abs/"):]
	}
	id = strings.TrimSpace(id)
	return strings.TrimSuffix(id, versionSuffix.FindString(id))
}

func normalizeID(raw string) string {
	id := strings.TrimSpace(raw)
	lower := strings.ToLower(id)
	for _, prefix := range []string{
		"arxiv:", "https://arxiv.org/abs/", "http://arxiv.org/abs/",
		"https://export.arxiv.org/abs/", "http://export.arxiv.org/abs/",
	} {
		if strings.HasPrefix(lower, prefix) {
			return strings.TrimSpace(id[len(prefix):])
		}
	}
	return id
}

func submissionYear(raw string) *int {
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	if err != nil {
		return nil
	}
	year := parsed.Year()
	return &year
}

func primaryCategory(entry atomEntry) string {
	if term := collapse(entry.PrimaryCategory.Term); term != "" {
		return term
	}
	if len(entry.Categories) > 0 {
		return collapse(entry.Categories[0].Term)
	}
	return ""
}

func withinYears(year *int, from, to *int) bool {
	if year == nil {
		return false
	}
	if from != nil && *year < *from {
		return false
	}
	if to != nil && *year > *to {
		return false
	}
	return true
}

type searchTerm struct {
	clause  string
	phrase  string
	concept int
	negated bool
}

func buildSearchQuery(query discovery.Query) (string, []string, int, int) {
	terms := []searchTerm{}
	negated, slashes := 0, 0
	for index, concept := range query.Concepts {
		for _, term := range concept.Terms {
			term = strings.TrimSpace(term)
			isNegated := strings.HasPrefix(term, "-")
			if isNegated {
				term = strings.TrimSpace(strings.TrimPrefix(term, "-"))
			}
			if strings.Contains(term, `\`) {
				slashes++
				term = collapse(strings.ReplaceAll(term, `\`, " "))
			}
			if term == "" {
				continue
			}
			if isNegated {
				negated++
			}
			terms = append(terms, searchTerm{
				clause:  "(ti:" + quote(term) + " OR abs:" + quote(term) + ")",
				phrase:  term,
				concept: index,
				negated: isNegated,
			})
		}
	}
	operators := make([]string, len(query.Concepts))
	for index, concept := range query.Concepts {
		operators[index] = "OR"
		if concept.Operator == "AND" {
			operators[index] = "AND"
		}
	}
	dropped := []string{}
	for len(terms) > 0 && len(assemble(terms, operators)) > maxSearchQueryLength {
		dropped = append([]string{terms[len(terms)-1].phrase}, dropped...)
		terms = terms[:len(terms)-1]
	}
	return assemble(terms, operators), dropped, negated, slashes
}

// assemble parenthesizes every scoped term and every multi-term group so
// arXiv's operator precedence can never re-associate the approved structure.
func assemble(terms []searchTerm, operators []string) string {
	groups := make([]string, 0, len(operators))
	for index, operator := range operators {
		clauses := []string{}
		for _, term := range terms {
			if term.concept == index && !term.negated {
				clauses = append(clauses, term.clause)
			}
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
	excluded := []string{}
	for _, term := range terms {
		if term.negated {
			excluded = append(excluded, term.clause)
		}
	}
	text := strings.Join(groups, " AND ")
	if len(excluded) == 0 {
		return text
	}
	guard := strings.Join(excluded, " OR ")
	if len(excluded) > 1 {
		guard = "(" + guard + ")"
	}
	if text == "" {
		return ""
	}
	return text + " ANDNOT " + guard
}

func reportDropped(dropped []string) string {
	const visible = 5
	quoted := make([]string, 0, min(len(dropped), visible))
	for _, phrase := range dropped[:min(len(dropped), visible)] {
		quoted = append(quoted, quote(phrase))
	}
	report := strings.Join(quoted, ", ")
	if len(dropped) > visible {
		report += fmt.Sprintf(" and %d more", len(dropped)-visible)
	}
	return report
}

func quote(term string) string {
	return `"` + term + `"`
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

var _ discovery.Provider = (*Provider)(nil)
var _ discovery.Resolver = (*Provider)(nil)
