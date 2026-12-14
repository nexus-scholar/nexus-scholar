// Package semanticscholar adapts the Semantic Scholar Graph API to the
// discovery provider contract. It uses the bulk search endpoint, whose match
// language supports boolean operators, and discloses the filters the API
// cannot express.
package semanticscholar

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"app/internal/discovery"
	"app/internal/providers/httpx"
)

const Key = "semanticscholar"

// recordFields is the projection both endpoints return; the Graph API only
// includes requested fields beyond paperId.
const recordFields = "paperId,title,abstract,year,venue,authors,externalIds,isOpenAccess,openAccessPdf,publicationTypes,url"

// matchOperators are the bulk match-language characters that change meaning
// when they survive inside a free-text term.
const matchOperators = "+-*~"

type Config struct {
	Enabled    bool
	APIKey     func() string
	BaseURL    string
	HTTPClient *http.Client
}

type Provider struct{ config Config }

func New(config Config) *Provider {
	if config.BaseURL == "" {
		config.BaseURL = "https://api.semanticscholar.org/graph/v1"
	}
	config.BaseURL = strings.TrimRight(config.BaseURL, "/")
	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{Timeout: 20 * time.Second}
	}
	return &Provider{config: config}
}

func (p *Provider) Describe() discovery.Descriptor {
	descriptor := discovery.Descriptor{
		Key: Key, Label: "Semantic Scholar", Version: "semantic-scholar-v1",
		Available:  p.config.Enabled,
		Purposes:   []string{discovery.PurposeHarvest, discovery.PurposeExploratory, discovery.PurposeRecall},
		Credential: "not_required",
		Capabilities: discovery.Capabilities{
			Search: true, BooleanOperators: true, FieldedSearch: false, YearRange: true,
			LanguageFilter: false, OpenAccessFilter: true, CursorPaging: true, ResolveByDOI: true,
			References: true, Citations: true,
			MaxPageSize: 1000, MaxRecords: discovery.GlobalCeiling,
		},
	}
	if !descriptor.Available {
		descriptor.DisabledReason = "live provider access is disabled; set NEXUS_DISCOVERY=live"
	}
	if p.key() != "" {
		descriptor.Credential = "present"
	}
	return descriptor
}

func (p *Provider) Translate(query discovery.Query) (discovery.TranslatedQuery, error) {
	if err := query.Validate(); err != nil {
		return discovery.TranslatedQuery{}, err
	}
	query = query.Normalize()
	query, changed := query.Sanitized()
	query, operators := stripMatchOperators(query)
	text := matchQuery(query)
	if text == "" {
		return discovery.TranslatedQuery{}, &discovery.Invalid{Field: "query.concepts", Message: "terms are empty after removing provider match syntax"}
	}
	translated := discovery.TranslatedQuery{
		Provider: Key,
		Query:    text,
		Applied:  []string{"boolean_operators", "title_and_abstract_search"},
		Notes: []string{
			"Semantic Scholar matches the boolean text against title and abstract; + joins AND, | joins OR and quoted runs are phrases",
			"the bulk endpoint has no page-size parameter; each call returns up to 1000 papers and the run cap bounds collection",
		},
	}
	if changed+operators > 0 {
		translated.Notes = append(translated.Notes, "removed characters that Semantic Scholar interprets as match syntax from the executed terms; the approved plan is unchanged")
	}
	params := []discovery.Param{{Name: "query", Value: text}}
	if year := yearFilter(query); year != "" {
		params = append(params, discovery.Param{Name: "year", Value: year})
	}
	if query.FromYear != nil {
		translated.Applied = append(translated.Applied, "from_year")
	}
	if query.ToYear != nil {
		translated.Applied = append(translated.Applied, "to_year")
	}
	if query.OpenAccess {
		params = append(params, discovery.Param{Name: "openAccessPdf"})
		translated.Applied = append(translated.Applied, "open_access")
		translated.Notes = append(translated.Notes, "the open-access filter keeps only papers with a public PDF, so open access without a public PDF may be excluded")
	}
	if len(query.Languages) > 0 {
		translated.Unapplied = append(translated.Unapplied, "languages")
		translated.Notes = append(translated.Notes, "Semantic Scholar cannot filter by language; the requested languages remain plan metadata")
	}
	translated.Params = params
	return translated, nil
}

func (p *Provider) Fetch(ctx context.Context, translated discovery.TranslatedQuery, cursor discovery.Cursor, pageSize int) (discovery.Batch, error) {
	values := url.Values{}
	bare := []string{}
	for _, param := range translated.Params {
		if param.Name == "openAccessPdf" {
			bare = append(bare, param.Name)
			continue
		}
		values.Set(param.Name, param.Value)
	}
	values.Set("fields", recordFields)
	if cursor.Token != "" {
		values.Set("token", cursor.Token)
	}
	encoded := values.Encode()
	for _, name := range bare {
		if encoded != "" {
			encoded += "&"
		}
		encoded += name
	}
	body, err := httpx.Get(ctx, p.config.HTTPClient, Key, p.config.BaseURL+"/paper/search/bulk?"+encoded, p.headers())
	if err != nil {
		return discovery.Batch{}, err
	}
	var envelope bulkEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Data == nil {
		return discovery.Batch{}, invalidResponse("the Semantic Scholar response was not a paper list")
	}
	batch := discovery.Batch{Records: make([]discovery.Record, 0, len(envelope.Data))}
	if envelope.Total.Set {
		total := envelope.Total.Value
		batch.Total = &total
	}
	if token := strings.TrimSpace(envelope.Token); token != "" && token != cursor.Token {
		batch.HasMore = true
		batch.Next = discovery.Cursor{Token: token}
	}
	for _, item := range envelope.Data {
		batch.Records = append(batch.Records, item.record())
	}
	return batch, nil
}

func (p *Provider) Resolve(ctx context.Context, id discovery.Identifier) (discovery.Record, error) {
	doi := discovery.NormalizeDOI(id.DOI)
	if doi == "" {
		return discovery.Record{}, &discovery.ProviderError{Provider: Key, Code: discovery.CodeBadRequest, Message: "Semantic Scholar lookups require a DOI"}
	}
	values := url.Values{}
	values.Set("fields", recordFields)
	rawURL := p.config.BaseURL + "/paper/DOI:" + escapeSegments(doi) + "?" + values.Encode()
	body, err := httpx.Get(ctx, p.config.HTTPClient, Key, rawURL, p.headers())
	if err != nil {
		return discovery.Record{}, err
	}
	var item paper
	if err := json.Unmarshal(body, &item); err != nil || item.PaperID == "" {
		return discovery.Record{}, invalidResponse("the Semantic Scholar response was not a paper")
	}
	return item.record(), nil
}

type bulkEnvelope struct {
	Total totalCount `json:"total"`
	Token string     `json:"token"`
	Data  []paper    `json:"data"`
}

// totalCount decodes the estimated match count, which the Graph API documents
// as a string but returns as a JSON number.
type totalCount struct {
	Value int
	Set   bool
}

func (t *totalCount) UnmarshalJSON(raw []byte) error {
	text := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if text == "" || text == "null" {
		return nil
	}
	value, err := strconv.Atoi(text)
	if err != nil {
		return fmt.Errorf("total %q is not a whole number", text)
	}
	t.Value, t.Set = value, true
	return nil
}

type paper struct {
	PaperID          string         `json:"paperId"`
	ExternalIDs      externalIDs    `json:"externalIds"`
	URL              string         `json:"url"`
	Title            string         `json:"title"`
	Abstract         string         `json:"abstract"`
	Venue            string         `json:"venue"`
	Year             int            `json:"year"`
	IsOpenAccess     bool           `json:"isOpenAccess"`
	OpenAccessPDF    *openAccessPDF `json:"openAccessPdf"`
	PublicationTypes []string       `json:"publicationTypes"`
	Authors          []author       `json:"authors"`
}

type externalIDs struct {
	DOI string `json:"DOI"`
}

type openAccessPDF struct {
	URL string `json:"url"`
}

type author struct {
	Name string `json:"name"`
}

func (item paper) record() discovery.Record {
	record := discovery.Record{
		Provider: Key, ProviderID: strings.TrimSpace(item.PaperID),
		Title: strings.TrimSpace(item.Title), DOI: discovery.NormalizeDOI(item.ExternalIDs.DOI),
		Authors: []string{}, Abstract: strings.TrimSpace(item.Abstract),
		Venue: strings.TrimSpace(item.Venue), Type: first(item.PublicationTypes),
		OpenAccess: item.IsOpenAccess || (item.OpenAccessPDF != nil && strings.TrimSpace(item.OpenAccessPDF.URL) != ""),
		URL:        strings.TrimSpace(item.URL),
	}
	if item.Year > 0 {
		year := item.Year
		record.Year = &year
	}
	for _, author := range item.Authors {
		if name := strings.TrimSpace(author.Name); name != "" {
			record.Authors = append(record.Authors, name)
		}
	}
	if record.URL == "" && item.OpenAccessPDF != nil {
		record.URL = strings.TrimSpace(item.OpenAccessPDF.URL)
	}
	if record.URL == "" && record.DOI != "" {
		record.URL = "https://doi.org/" + record.DOI
	}
	if record.ProviderID == "" {
		record.ProviderID = record.DOI
	}
	if record.ProviderID == "" {
		record.ProviderID = "s2-" + discovery.TitleKey(record.Title)
	}
	return record
}

func matchQuery(query discovery.Query) string {
	concepts := make([]string, 0, len(query.Concepts))
	for _, concept := range query.Concepts {
		terms := make([]string, 0, len(concept.Terms))
		for _, term := range concept.Terms {
			term = strings.TrimSpace(term)
			if term == "" {
				continue
			}
			if strings.ContainsAny(term, " \t") {
				term = `"` + term + `"`
			}
			terms = append(terms, term)
		}
		if len(terms) == 0 {
			continue
		}
		operator := " | "
		if concept.Operator == "AND" {
			operator = " + "
		}
		group := strings.Join(terms, operator)
		if len(terms) > 1 {
			group = "(" + group + ")"
		}
		concepts = append(concepts, group)
	}
	return strings.Join(concepts, " + ")
}

func stripMatchOperators(query discovery.Query) (discovery.Query, int) {
	out := query
	out.Concepts = make([]discovery.Concept, len(query.Concepts))
	changed := 0
	for i, concept := range query.Concepts {
		terms := make([]string, len(concept.Terms))
		for j, term := range concept.Terms {
			cleaned := strings.Map(func(r rune) rune {
				if strings.ContainsRune(matchOperators, r) {
					return ' '
				}
				return r
			}, term)
			cleaned = strings.Join(strings.Fields(cleaned), " ")
			if cleaned != term {
				changed++
			}
			terms[j] = cleaned
		}
		out.Concepts[i] = discovery.Concept{Terms: terms, Operator: concept.Operator}
	}
	return out, changed
}

func yearFilter(query discovery.Query) string {
	switch {
	case query.FromYear != nil && query.ToYear != nil:
		return strconv.Itoa(*query.FromYear) + "-" + strconv.Itoa(*query.ToYear)
	case query.FromYear != nil:
		return strconv.Itoa(*query.FromYear) + "-"
	case query.ToYear != nil:
		return "-" + strconv.Itoa(*query.ToYear)
	}
	return ""
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func escapeSegments(value string) string {
	segments := strings.Split(value, "/")
	for index := range segments {
		segments[index] = url.PathEscape(segments[index])
	}
	return strings.Join(segments, "/")
}

func (p *Provider) headers() http.Header {
	if key := p.key(); key != "" {
		return http.Header{"x-api-key": []string{key}}
	}
	return nil
}

func (p *Provider) key() string {
	if p.config.APIKey == nil {
		return ""
	}
	return strings.TrimSpace(p.config.APIKey())
}

func invalidResponse(message string) error {
	return &discovery.ProviderError{Provider: Key, Code: discovery.CodeInvalidResponse, Message: message}
}

var _ discovery.Provider = (*Provider)(nil)
var _ discovery.Resolver = (*Provider)(nil)
