// Package crossref adapts the Crossref works API to the discovery provider
// contract. Crossref matches free text approximately, so its translations
// disclose which approved constraints it cannot express.
package crossref

import (
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/internal/discovery"
	"app/internal/providers/httpx"
)

const Key = "crossref"

var markup = regexp.MustCompile(`<[^>]+>`)

type Config struct {
	Enabled    bool
	Mailto     func() string
	BaseURL    string
	HTTPClient *http.Client
}

type Provider struct{ config Config }

func New(config Config) *Provider {
	if config.BaseURL == "" {
		config.BaseURL = "https://api.crossref.org"
	}
	config.BaseURL = strings.TrimRight(config.BaseURL, "/")
	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{Timeout: 20 * time.Second}
	}
	return &Provider{config: config}
}

func (p *Provider) Describe() discovery.Descriptor {
	descriptor := discovery.Descriptor{
		Key: Key, Label: "Crossref", Version: "crossref-v1",
		Available:  p.config.Enabled,
		Purposes:   []string{discovery.PurposeHarvest, discovery.PurposeExploratory, discovery.PurposeRecall},
		Credential: "not_required",
		Capabilities: discovery.Capabilities{
			Search: true, BooleanOperators: false, FieldedSearch: false, YearRange: true,
			LanguageFilter: false, OpenAccessFilter: false, CursorPaging: true, ResolveByDOI: true,
			MaxPageSize: 100, MaxRecords: discovery.GlobalCeiling,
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
	query, changed := query.Sanitized()
	translated := discovery.TranslatedQuery{
		Provider:  Key,
		Query:     plainText(query),
		Applied:   []string{"free_text"},
		Unapplied: []string{"boolean_operators", "fielded_search"},
		Notes: []string{
			"Crossref receives a free-text approximation; the approved boolean structure is recorded in the plan but not sent verbatim",
		},
	}
	if changed > 0 {
		translated.Notes = append(translated.Notes, "removed provider syntax punctuation from the executed query; the approved plan is unchanged")
	}
	filters := []string{}
	if query.FromYear != nil {
		filters = append(filters, "from-pub-date:"+strconv.Itoa(*query.FromYear)+"-01-01")
		translated.Applied = append(translated.Applied, "from_year")
	}
	if query.ToYear != nil {
		filters = append(filters, "until-pub-date:"+strconv.Itoa(*query.ToYear)+"-12-31")
		translated.Applied = append(translated.Applied, "to_year")
	}
	if len(query.Languages) > 0 {
		translated.Unapplied = append(translated.Unapplied, "languages")
		translated.Notes = append(translated.Notes, "Crossref cannot filter by language; the requested languages remain plan metadata")
	}
	if query.OpenAccess {
		translated.Unapplied = append(translated.Unapplied, "open_access")
		translated.Notes = append(translated.Notes, "Crossref cannot filter for open access; no access claim is made for its records")
	}
	translated.Params = []discovery.Param{{Name: "query", Value: translated.Query}}
	if len(filters) > 0 {
		translated.Params = append(translated.Params, discovery.Param{Name: "filter", Value: strings.Join(filters, ",")})
	}
	return translated, nil
}

func (p *Provider) Fetch(ctx context.Context, translated discovery.TranslatedQuery, cursor discovery.Cursor, pageSize int) (discovery.Batch, error) {
	if pageSize < 1 {
		pageSize = discovery.DefaultPageSize
	}
	values := url.Values{}
	for _, param := range translated.Params {
		values.Set(param.Name, param.Value)
	}
	if mailto := p.mailto(); mailto != "" {
		values.Set("mailto", mailto)
	}
	values.Set("rows", strconv.Itoa(pageSize))
	values.Set("select", "DOI,title,author,issued,abstract,container-title,type,URL")
	if cursor.Token == "" {
		values.Set("cursor", "*")
	} else {
		values.Set("cursor", cursor.Token)
	}
	body, err := httpx.Get(ctx, p.config.HTTPClient, Key, p.config.BaseURL+"/works?"+values.Encode(), nil)
	if err != nil {
		return discovery.Batch{}, err
	}
	var envelope worksEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Message.Items == nil {
		return discovery.Batch{}, invalidResponse("the Crossref response was not a works list")
	}
	total := envelope.Message.TotalResults
	batch := discovery.Batch{Records: make([]discovery.Record, 0, len(envelope.Message.Items)), Total: &total}
	if len(envelope.Message.Items) == pageSize && envelope.Message.NextCursor != "" && envelope.Message.NextCursor != cursor.Token {
		batch.HasMore = true
		batch.Next = discovery.Cursor{Token: envelope.Message.NextCursor}
	}
	for _, item := range envelope.Message.Items {
		batch.Records = append(batch.Records, item.record())
	}
	return batch, nil
}

func (p *Provider) Resolve(ctx context.Context, id discovery.Identifier) (discovery.Record, error) {
	doi := discovery.NormalizeDOI(id.DOI)
	if doi == "" {
		return discovery.Record{}, &discovery.ProviderError{Provider: Key, Code: discovery.CodeBadRequest, Message: "Crossref lookups require a DOI"}
	}
	values := url.Values{}
	if mailto := p.mailto(); mailto != "" {
		values.Set("mailto", mailto)
	}
	rawURL := p.config.BaseURL + "/works/" + escapeDOI(doi)
	if encoded := values.Encode(); encoded != "" {
		rawURL += "?" + encoded
	}
	body, err := httpx.Get(ctx, p.config.HTTPClient, Key, rawURL, nil)
	if err != nil {
		return discovery.Record{}, err
	}
	var envelope workEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Message.DOI == "" {
		return discovery.Record{}, invalidResponse("the Crossref response was not a work")
	}
	return envelope.Message.record(), nil
}

type worksEnvelope struct {
	Message struct {
		TotalResults int            `json:"total-results"`
		NextCursor   string         `json:"next-cursor"`
		Items        []crossrefItem `json:"items"`
	} `json:"message"`
}

type workEnvelope struct {
	Message crossrefItem `json:"message"`
}

type crossrefItem struct {
	DOI            string         `json:"DOI"`
	Title          []string       `json:"title"`
	Author         []crossrefName `json:"author"`
	Issued         dateParts      `json:"issued"`
	Abstract       string         `json:"abstract"`
	ContainerTitle []string       `json:"container-title"`
	Type           string         `json:"type"`
	URL            string         `json:"URL"`
}

type crossrefName struct {
	Given  string `json:"given"`
	Family string `json:"family"`
	Name   string `json:"name"`
}

type dateParts struct {
	DateParts [][]int `json:"date-parts"`
}

func (item crossrefItem) record() discovery.Record {
	record := discovery.Record{
		Provider: Key, ProviderID: discovery.NormalizeDOI(item.DOI),
		Title: first(item.Title), DOI: discovery.NormalizeDOI(item.DOI),
		Abstract: plainAbstract(item.Abstract), Venue: first(item.ContainerTitle),
		Type: item.Type, URL: item.URL, Authors: []string{},
	}
	for _, author := range item.Author {
		name := strings.TrimSpace(strings.TrimSpace(author.Given + " " + author.Family))
		if name == "" {
			name = strings.TrimSpace(author.Name)
		}
		if name != "" {
			record.Authors = append(record.Authors, name)
		}
	}
	if len(item.Issued.DateParts) > 0 && len(item.Issued.DateParts[0]) > 0 {
		year := item.Issued.DateParts[0][0]
		record.Year = &year
	}
	if record.URL == "" && record.DOI != "" {
		record.URL = "https://doi.org/" + record.DOI
	}
	if record.ProviderID == "" {
		record.ProviderID = "crossref-" + discovery.TitleKey(record.Title)
	}
	return record
}

func plainText(query discovery.Query) string {
	seen := map[string]bool{}
	terms := []string{}
	for _, concept := range query.Concepts {
		for _, term := range concept.Terms {
			term = strings.TrimSpace(term)
			key := strings.ToLower(term)
			if term != "" && !seen[key] {
				seen[key] = true
				terms = append(terms, term)
			}
		}
	}
	return strings.Join(terms, " ")
}

func plainAbstract(raw string) string {
	text := html.UnescapeString(markup.ReplaceAllString(raw, " "))
	return strings.Join(strings.Fields(text), " ")
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func escapeDOI(doi string) string {
	segments := strings.Split(doi, "/")
	for index := range segments {
		segments[index] = url.PathEscape(segments[index])
	}
	return strings.Join(segments, "/")
}

func (p *Provider) mailto() string {
	if p.config.Mailto == nil {
		return ""
	}
	return strings.TrimSpace(p.config.Mailto())
}

func invalidResponse(message string) error {
	return &discovery.ProviderError{Provider: Key, Code: discovery.CodeInvalidResponse, Message: message}
}

var _ discovery.Provider = (*Provider)(nil)
var _ discovery.Resolver = (*Provider)(nil)
