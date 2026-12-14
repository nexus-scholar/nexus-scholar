package semanticscholar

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

const (
	citationMaxPageSize = 1000
	// The Graph API refuses offset+limit >= 10000 for reference and citation
	// lists, so the last reachable page is a provider bound rather than
	// complete coverage.
	citationOffsetCeiling = 10_000
)

// CitationPage reads one bounded page of a paper's references or citing
// papers. The Graph API pages these lists with limit/offset, so every page is
// reported as bounded and capped: the provider window can never be credited as
// complete coverage. A requested year window is applied locally and disclosed
// because these endpoints accept no year filter.
func (p *Provider) CitationPage(ctx context.Context, request discovery.CitationRequest, cursor discovery.Cursor, pageSize int) (discovery.CitationBatch, error) {
	if err := request.Validate(); err != nil {
		return discovery.CitationBatch{}, err
	}
	if !p.Describe().Capabilities.SupportsCitation(request.Direction) {
		return discovery.CitationBatch{}, &discovery.ProviderError{Provider: Key, Code: discovery.CodeBadRequest, Message: "Semantic Scholar does not support " + request.Direction + " citation reads"}
	}
	seedID, err := citationSeedID(request.Seed)
	if err != nil {
		return discovery.CitationBatch{}, err
	}
	seedEndpoint := discovery.CitationEndpoint{
		Provider: Key, ProviderID: seedID, DOI: discovery.NormalizeDOI(request.Seed.DOI),
	}
	batch := discovery.CitationBatch{
		Provider: Key, Direction: request.Direction, Seed: request.Seed,
		Records: []discovery.Record{}, Edges: []discovery.CitationEdge{},
		Bounded: true, Capped: true,
	}
	batch.Warn("Semantic Scholar reference and citation lists are bounded by limit/offset; a bounded read is never complete coverage")
	offset := cursor.Offset
	if offset < 0 {
		offset = 0
	}
	if offset >= citationOffsetCeiling-1 {
		batch.Warn("Semantic Scholar stops serving reference and citation lists at offset 9999; no further page was requested")
		return batch, nil
	}
	limit := pageSize
	if limit < 1 {
		limit = discovery.DefaultPageSize
	}
	if limit > citationMaxPageSize {
		limit = citationMaxPageSize
	}
	if offset+limit >= citationOffsetCeiling {
		limit = citationOffsetCeiling - offset - 1
		batch.Warn(fmt.Sprintf("Semantic Scholar refuses offset+limit >= 10000; the page was reduced to %d records at offset %d", limit, offset))
	}
	values := url.Values{}
	values.Set("fields", recordFields)
	values.Set("limit", strconv.Itoa(limit))
	values.Set("offset", strconv.Itoa(offset))
	path := "/paper/" + escapeSegments(seedID) + "/" + citationPath(request.Direction)
	body, err := httpx.Get(ctx, p.config.HTTPClient, Key, p.config.BaseURL+path+"?"+values.Encode(), p.headers())
	if err != nil {
		return discovery.CitationBatch{}, err
	}
	var envelope citationEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Data == nil {
		return discovery.CitationBatch{}, invalidResponse("the Semantic Scholar response was not a citation list")
	}
	if envelope.Total != nil {
		batch.Total = envelope.Total
	}
	dropped, unknownYear, missing := 0, 0, 0
	for _, item := range envelope.Data {
		var nested *paper
		if request.Direction == discovery.DirectionBackward {
			nested = item.CitedPaper
		} else {
			nested = item.CitingPaper
		}
		if nested == nil {
			missing++
			continue
		}
		record := nested.record()
		keep, yearUnknown := withinWindow(record, request)
		if !keep {
			dropped++
			continue
		}
		if yearUnknown {
			unknownYear++
		}
		batch.Records = append(batch.Records, record)
		batch.Edges = append(batch.Edges, discovery.CitationEdge{From: seedEndpoint, To: record.Endpoint()})
	}
	if request.FromYear != nil || request.ToYear != nil {
		batch.Warn("Semantic Scholar reference and citation endpoints cannot filter by publication year; the requested window was applied to returned records locally")
		if dropped > 0 {
			batch.Warn(fmt.Sprintf("dropped %d record(s) outside the requested year window locally", dropped))
		}
		if unknownYear > 0 {
			batch.Warn(fmt.Sprintf("kept %d record(s) without a publication year because the window cannot be verified", unknownYear))
		}
		if envelope.Total != nil && dropped > 0 {
			batch.Warn("the reported total is the provider's unfiltered count, not the locally filtered records")
		}
	}
	if missing > 0 {
		batch.Warn(fmt.Sprintf("dropped %d citation entr(ies) without a paper object", missing))
	}
	if envelope.Next != nil && *envelope.Next > offset {
		batch.HasMore = true
		batch.Next = discovery.Cursor{Offset: *envelope.Next}
	}
	return batch, nil
}

type citationEnvelope struct {
	Offset int            `json:"offset"`
	Limit  int            `json:"limit"`
	Next   *int           `json:"next"`
	Total  *int           `json:"total"`
	Data   []citationItem `json:"data"`
}

type citationItem struct {
	CitedPaper  *paper `json:"citedPaper"`
	CitingPaper *paper `json:"citingPaper"`
}

func citationSeedID(id discovery.Identifier) (string, error) {
	if providerID := strings.TrimSpace(id.ProviderID); providerID != "" {
		return providerID, nil
	}
	if doi := discovery.NormalizeDOI(id.DOI); doi != "" {
		return "DOI:" + doi, nil
	}
	return "", &discovery.ProviderError{Provider: Key, Code: discovery.CodeBadRequest, Message: "provide a DOI or Semantic Scholar paper identifier"}
}

func citationPath(direction string) string {
	if direction == discovery.DirectionBackward {
		return "references"
	}
	return "citations"
}

// withinWindow applies the requested year bounds locally. A record without a
// year is kept and reported as unverified rather than silently discarded.
func withinWindow(record discovery.Record, request discovery.CitationRequest) (keep, unknown bool) {
	if request.FromYear == nil && request.ToYear == nil {
		return true, false
	}
	if record.Year == nil {
		return true, true
	}
	if request.FromYear != nil && *record.Year < *request.FromYear {
		return false, false
	}
	if request.ToYear != nil && *record.Year > *request.ToYear {
		return false, false
	}
	return true, false
}

var _ discovery.CitationProvider = (*Provider)(nil)
