package openalex

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"app/internal/discovery"
	"app/internal/providers/httpx"
)

// referenceBatch is the largest set of OpenAlex work IDs hydrated in one
// filter request. The filter repeats each ID, so the batch stays well inside a
// practical URL length while cursor paging covers the rest.
const referenceBatch = 50

// CitationPage reads one bounded page of a seed's references or citing works.
// Backward pages hydrate referenced_works in ID batches; forward pages ask for
// works that cite the resolved seed. Both directions resolve the seed first so
// edges use bare OpenAlex work IDs rather than DOI or URL forms.
func (p *Provider) CitationPage(ctx context.Context, request discovery.CitationRequest, cursor discovery.Cursor, pageSize int) (discovery.CitationBatch, error) {
	if err := request.Validate(); err != nil {
		return discovery.CitationBatch{}, err
	}
	if !p.Describe().Capabilities.SupportsCitation(request.Direction) {
		return discovery.CitationBatch{}, &discovery.ProviderError{Provider: Key, Code: discovery.CodeBadRequest, Message: "OpenAlex does not support " + request.Direction + " citation reads"}
	}
	seed, err := p.resolveWork(ctx, request.Seed)
	if err != nil {
		return discovery.CitationBatch{}, err
	}
	if request.Direction == discovery.DirectionBackward {
		return p.referencePage(ctx, request, seed, cursor, pageSize)
	}
	return p.citingPage(ctx, request, seed, cursor, pageSize)
}

func (p *Provider) referencePage(ctx context.Context, request discovery.CitationRequest, seed openAlexWork, cursor discovery.Cursor, pageSize int) (discovery.CitationBatch, error) {
	references := referencedWorks(seed)
	seedEndpoint := seed.record().Endpoint()
	batch := discovery.CitationBatch{
		Provider: Key, Direction: request.Direction, Seed: request.Seed,
		Records: []discovery.Record{}, Edges: []discovery.CitationEdge{},
	}
	total := len(references)
	batch.Total = &total
	start := cursor.Offset
	if start < 0 {
		start = 0
	}
	if start >= len(references) {
		if len(references) == 0 {
			batch.Warn("the seed declares no referenced works")
		}
		return batch, nil
	}
	size := pageSize
	if size < 1 {
		size = discovery.DefaultPageSize
	}
	if size > referenceBatch {
		size = referenceBatch
	}
	end := start + size
	if end > len(references) {
		end = len(references)
	}
	filters := []string{"openalex_id:" + strings.Join(references[start:end], "|")}
	filters = append(filters, publicationFilters(request.FromYear, request.ToYear)...)
	values := url.Values{}
	values.Set("filter", strings.Join(filters, ","))
	values.Set("per-page", strconv.Itoa(end-start))
	values.Set("cursor", openAlexCursor(cursor.Token))
	if key := p.key(); key != "" {
		values.Set("api_key", key)
	}
	body, err := httpx.Get(ctx, p.config.HTTPClient, Key, p.config.BaseURL+"/works?"+values.Encode(), nil)
	if err != nil {
		return discovery.CitationBatch{}, err
	}
	var envelope worksEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Results == nil {
		return discovery.CitationBatch{}, invalidResponse("the OpenAlex response was not a works list")
	}
	for _, work := range envelope.Results {
		record := work.record()
		batch.Records = append(batch.Records, record)
		batch.Edges = append(batch.Edges, discovery.CitationEdge{From: seedEndpoint, To: record.Endpoint()})
	}
	next := strings.TrimSpace(envelope.Meta.NextCursor)
	switch {
	case next != "" && next != cursor.Token:
		batch.HasMore = true
		batch.Next = discovery.Cursor{Offset: start, Token: next}
		batch.Bounded, batch.Capped = true, true
	case next != "":
		batch.Warn("OpenAlex repeated the paging cursor; the read ended capped")
		batch.Bounded, batch.Capped = true, true
	case end < len(references):
		batch.HasMore = true
		batch.Next = discovery.Cursor{Offset: end}
		batch.Bounded, batch.Capped = true, true
	}
	if len(envelope.Results) < end-start {
		batch.Warn(fmt.Sprintf("OpenAlex returned %d of %d requested referenced works; missing works are not evidence of absence", len(envelope.Results), end-start))
	}
	return batch, nil
}

func (p *Provider) citingPage(ctx context.Context, request discovery.CitationRequest, seed openAlexWork, cursor discovery.Cursor, pageSize int) (discovery.CitationBatch, error) {
	seedID := openAlexID(seed.ID)
	if seedID == "" {
		return discovery.CitationBatch{}, invalidResponse("the resolved OpenAlex seed has no work identifier")
	}
	seedEndpoint := seed.record().Endpoint()
	if pageSize < 1 {
		pageSize = discovery.DefaultPageSize
	}
	if pageSize > 100 {
		pageSize = 100
	}
	filters := []string{"cites:" + seedID}
	filters = append(filters, publicationFilters(request.FromYear, request.ToYear)...)
	values := url.Values{}
	values.Set("filter", strings.Join(filters, ","))
	values.Set("per-page", strconv.Itoa(pageSize))
	values.Set("cursor", openAlexCursor(cursor.Token))
	if key := p.key(); key != "" {
		values.Set("api_key", key)
	}
	body, err := httpx.Get(ctx, p.config.HTTPClient, Key, p.config.BaseURL+"/works?"+values.Encode(), nil)
	if err != nil {
		return discovery.CitationBatch{}, err
	}
	var envelope worksEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Results == nil {
		return discovery.CitationBatch{}, invalidResponse("the OpenAlex response was not a works list")
	}
	batch := discovery.CitationBatch{
		Provider: Key, Direction: request.Direction, Seed: request.Seed,
		Records: []discovery.Record{}, Edges: []discovery.CitationEdge{},
	}
	if envelope.Meta.Count != nil {
		total := *envelope.Meta.Count
		batch.Total = &total
	}
	for _, work := range envelope.Results {
		record := work.record()
		batch.Records = append(batch.Records, record)
		batch.Edges = append(batch.Edges, discovery.CitationEdge{From: seedEndpoint, To: record.Endpoint()})
	}
	next := strings.TrimSpace(envelope.Meta.NextCursor)
	switch {
	case next != "" && next != cursor.Token:
		batch.HasMore = true
		batch.Next = discovery.Cursor{Token: next}
		batch.Bounded, batch.Capped = true, true
	case next != "":
		batch.Warn("OpenAlex repeated the paging cursor; the read ended capped")
		batch.Bounded, batch.Capped = true, true
	}
	return batch, nil
}

func referencedWorks(work openAlexWork) []string {
	seen := map[string]bool{}
	ids := make([]string, 0, len(work.ReferencedWorks))
	for _, raw := range work.ReferencedWorks {
		id := openAlexID(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

func publicationFilters(fromYear, toYear *int) []string {
	filters := []string{}
	if fromYear != nil {
		filters = append(filters, "from_publication_date:"+strconv.Itoa(*fromYear)+"-01-01")
	}
	if toYear != nil {
		filters = append(filters, "to_publication_date:"+strconv.Itoa(*toYear)+"-12-31")
	}
	return filters
}

func openAlexCursor(token string) string {
	if strings.TrimSpace(token) == "" {
		return "*"
	}
	return token
}

var _ discovery.CitationProvider = (*Provider)(nil)
