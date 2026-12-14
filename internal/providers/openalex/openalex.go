// Package openalex adapts the OpenAlex works API to the discovery provider
// contract. It uses cursor paging, scopes boolean text to title and abstract,
// and never sends contact details.
package openalex

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"app/internal/discovery"
	"app/internal/providers/httpx"
)

const Key = "openalex"

type Config struct {
	Enabled    bool
	APIKey     func() string
	BaseURL    string
	HTTPClient *http.Client
}

type Provider struct{ config Config }

func New(config Config) *Provider {
	if config.BaseURL == "" {
		config.BaseURL = "https://api.openalex.org"
	}
	config.BaseURL = strings.TrimRight(config.BaseURL, "/")
	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{Timeout: 20 * time.Second}
	}
	return &Provider{config: config}
}

func (p *Provider) Describe() discovery.Descriptor {
	descriptor := discovery.Descriptor{
		Key: Key, Label: "OpenAlex", Version: "openalex-v1",
		Available:  p.config.Enabled,
		Purposes:   []string{discovery.PurposeHarvest, discovery.PurposeExploratory, discovery.PurposeRecall},
		Credential: "not_required",
		Capabilities: discovery.Capabilities{
			Search: true, BooleanOperators: true, FieldedSearch: true, YearRange: true,
			LanguageFilter: true, OpenAccessFilter: true, CursorPaging: true, ResolveByDOI: true,
			References: true, Citations: true,
			MaxPageSize: 100, MaxRecords: discovery.GlobalCeiling,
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
	translated := discovery.TranslatedQuery{
		Provider: Key,
		Query:    query.Boolean(),
		Applied:  []string{"title_and_abstract_search"},
		Notes: []string{
			"OpenAlex applies word and phrase matching inside title and abstract; the approved boolean expression is sent verbatim and its grouping is not independently verified",
		},
	}
	if changed > 0 {
		translated.Notes = append(translated.Notes, "removed provider syntax punctuation from the executed query; the approved plan is unchanged")
	}
	filters := []string{"title_and_abstract.search:" + query.Boolean()}
	if query.FromYear != nil {
		filters = append(filters, "from_publication_date:"+strconv.Itoa(*query.FromYear)+"-01-01")
		translated.Applied = append(translated.Applied, "from_year")
	}
	if query.ToYear != nil {
		filters = append(filters, "to_publication_date:"+strconv.Itoa(*query.ToYear)+"-12-31")
		translated.Applied = append(translated.Applied, "to_year")
	}
	if len(query.Languages) > 0 {
		filters = append(filters, "language:"+strings.Join(query.Languages, "|"))
		translated.Applied = append(translated.Applied, "languages")
	}
	if query.OpenAccess {
		filters = append(filters, "is_oa:true")
		translated.Applied = append(translated.Applied, "open_access")
	}
	sort.Strings(translated.Applied)
	translated.Params = []discovery.Param{{Name: "filter", Value: strings.Join(filters, ",")}}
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
	values.Set("per-page", strconv.Itoa(pageSize))
	values.Set("cursor", openAlexCursor(cursor.Token))
	if key := p.key(); key != "" {
		values.Set("api_key", key)
	}
	body, err := httpx.Get(ctx, p.config.HTTPClient, Key, p.config.BaseURL+"/works?"+values.Encode(), nil)
	if err != nil {
		return discovery.Batch{}, err
	}
	var envelope worksEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Results == nil {
		return discovery.Batch{}, invalidResponse("the OpenAlex response was not a works list")
	}
	batch := discovery.Batch{Records: make([]discovery.Record, 0, len(envelope.Results))}
	if envelope.Meta.NextCursor != "" {
		batch.HasMore = true
		batch.Next = discovery.Cursor{Token: envelope.Meta.NextCursor}
	}
	if envelope.Meta.Count != nil {
		total := *envelope.Meta.Count
		batch.Total = &total
	}
	for _, work := range envelope.Results {
		batch.Records = append(batch.Records, work.record())
	}
	return batch, nil
}

func (p *Provider) Resolve(ctx context.Context, id discovery.Identifier) (discovery.Record, error) {
	work, err := p.resolveWork(ctx, id)
	if err != nil {
		return discovery.Record{}, err
	}
	return work.record(), nil
}

// resolveWork performs the identifier lookup shared by Resolve and citation
// chasing, which needs the referenced works that a Record does not carry.
func (p *Provider) resolveWork(ctx context.Context, id discovery.Identifier) (openAlexWork, error) {
	doi := discovery.NormalizeDOI(id.DOI)
	path := ""
	switch {
	case doi != "":
		path = "https://doi.org/" + escapeSegments(doi)
	case id.ProviderID != "":
		path = url.PathEscape(id.ProviderID)
	default:
		return openAlexWork{}, &discovery.ProviderError{Provider: Key, Code: discovery.CodeBadRequest, Message: "provide a DOI or OpenAlex identifier"}
	}
	values := url.Values{}
	if key := p.key(); key != "" {
		values.Set("api_key", key)
	}
	rawURL := p.config.BaseURL + "/works/" + path
	if encoded := values.Encode(); encoded != "" {
		rawURL += "?" + encoded
	}
	body, err := httpx.Get(ctx, p.config.HTTPClient, Key, rawURL, nil)
	if err != nil {
		return openAlexWork{}, err
	}
	var work openAlexWork
	if err := json.Unmarshal(body, &work); err != nil || work.ID == "" {
		return openAlexWork{}, invalidResponse("the OpenAlex response was not a work")
	}
	return work, nil
}

type worksEnvelope struct {
	Meta struct {
		Count      *int   `json:"count"`
		NextCursor string `json:"next_cursor"`
	} `json:"meta"`
	Results []openAlexWork `json:"results"`
}

type openAlexWork struct {
	ID                    string           `json:"id"`
	DOI                   string           `json:"doi"`
	Title                 string           `json:"title"`
	DisplayName           string           `json:"display_name"`
	PublicationYear       *int             `json:"publication_year"`
	Authorships           []authorship     `json:"authorships"`
	AbstractInvertedIndex map[string][]int `json:"abstract_inverted_index"`
	PrimaryLocation       *location        `json:"primary_location"`
	BestOALocation        *location        `json:"best_oa_location"`
	Type                  string           `json:"type"`
	ReferencedWorks       []string         `json:"referenced_works"`
	OpenAccess            *struct {
		IsOA bool `json:"is_oa"`
	} `json:"open_access"`
}

type authorship struct {
	Author struct {
		DisplayName string `json:"display_name"`
	} `json:"author"`
}

type location struct {
	LandingPageURL string `json:"landing_page_url"`
	PDFURL         string `json:"pdf_url"`
	Source         *struct {
		DisplayName string `json:"display_name"`
	} `json:"source"`
}

func (w openAlexWork) record() discovery.Record {
	record := discovery.Record{
		Provider: Key, ProviderID: openAlexID(w.ID), Title: firstNonEmpty(w.Title, w.DisplayName),
		DOI: discovery.NormalizeDOI(w.DOI), Year: w.PublicationYear, Authors: []string{},
		Abstract: rebuildAbstract(w.AbstractInvertedIndex), Type: w.Type,
	}
	for _, authorship := range w.Authorships {
		if name := strings.TrimSpace(authorship.Author.DisplayName); name != "" {
			record.Authors = append(record.Authors, name)
		}
	}
	if w.PrimaryLocation != nil {
		if w.PrimaryLocation.Source != nil {
			record.Venue = w.PrimaryLocation.Source.DisplayName
		}
		record.URL = w.PrimaryLocation.LandingPageURL
	}
	if w.BestOALocation != nil {
		if record.URL == "" {
			record.URL = w.BestOALocation.LandingPageURL
		}
		if record.URL == "" {
			record.URL = w.BestOALocation.PDFURL
		}
	}
	if record.URL == "" && record.DOI != "" {
		record.URL = "https://doi.org/" + record.DOI
	}
	record.OpenAccess = w.OpenAccess != nil && w.OpenAccess.IsOA
	if record.ProviderID == "" {
		record.ProviderID = record.DOI
	}
	return record
}

func openAlexID(raw string) string {
	return strings.TrimPrefix(strings.TrimSpace(raw), "https://openalex.org/")
}

func (p *Provider) key() string {
	if p.config.APIKey == nil {
		return ""
	}
	return strings.TrimSpace(p.config.APIKey())
}

func escapeSegments(value string) string {
	segments := strings.Split(value, "/")
	for index := range segments {
		segments[index] = url.PathEscape(segments[index])
	}
	return strings.Join(segments, "/")
}

func rebuildAbstract(index map[string][]int) string {
	highest := -1
	for _, positions := range index {
		for _, position := range positions {
			if position > highest {
				highest = position
			}
		}
	}
	if highest < 0 {
		return ""
	}
	words := make([]string, highest+1)
	for word, positions := range index {
		for _, position := range positions {
			if position >= 0 && position <= highest {
				words[position] = word
			}
		}
	}
	return strings.Join(words, " ")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func invalidResponse(message string) error {
	return &discovery.ProviderError{Provider: Key, Code: discovery.CodeInvalidResponse, Message: message}
}

var _ discovery.Provider = (*Provider)(nil)
var _ discovery.Resolver = (*Provider)(nil)
