package semanticscholar

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"app/internal/discovery"
)

func TestCitationReferencesSendFieldsLimitOffsetAndKey(t *testing.T) {
	var seen url.Values
	var apiKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/paper/DOI:10.1000/abc/references" {
			t.Errorf("path = %q", r.URL.Path)
		}
		seen = r.URL.Query()
		apiKey = r.Header.Get("x-api-key")
		_, _ = w.Write([]byte(`{
			"offset": 0, "limit": 2, "next": 2, "total": 5,
			"data": [
				{"citedPaper": {"paperId": "p1", "title": "One", "year": 2019, "externalIds": {"DOI": "10.1000/ONE"}}},
				{"citedPaper": {"paperId": "p2", "title": "Two", "year": 2025}},
				{"citedPaper": null},
				{"citedPaper": {"paperId": "p4", "title": "Four"}}
			]
		}`))
	}))
	defer server.Close()

	from, to := 2018, 2024
	provider := New(Config{Enabled: true, APIKey: func() string { return "secret-key" }, BaseURL: server.URL})
	batch, err := provider.CitationPage(context.Background(), discovery.CitationRequest{
		Seed:      discovery.Identifier{DOI: "https://doi.org/10.1000/ABC"},
		Direction: discovery.DirectionBackward,
		FromYear:  &from, ToYear: &to,
	}, discovery.Cursor{}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if fields := seen.Get("fields"); !strings.Contains(fields, "paperId") || !strings.Contains(fields, "openAccessPdf") {
		t.Fatalf("fields = %q", fields)
	}
	if seen.Get("limit") != "2" || seen.Get("offset") != "0" {
		t.Fatalf("paging params = %v", seen)
	}
	if seen.Get("year") != "" {
		t.Fatalf("the citation endpoint was sent a year filter: %v", seen)
	}
	if apiKey != "secret-key" {
		t.Fatalf("api key header = %q", apiKey)
	}
	if batch.Provider != Key || batch.Direction != discovery.DirectionBackward || batch.Seed.DOI != "https://doi.org/10.1000/ABC" {
		t.Fatalf("batch provenance = %+v", batch)
	}
	if !batch.Bounded || !batch.Capped {
		t.Fatalf("a bounded Semantic Scholar read was not capped: %+v", batch)
	}
	if len(batch.Records) != 2 || batch.Records[0].ProviderID != "p1" || batch.Records[0].DOI != "10.1000/one" ||
		batch.Records[1].ProviderID != "p4" || batch.Records[1].Year != nil {
		t.Fatalf("records = %+v", batch.Records)
	}
	if len(batch.Edges) != 2 {
		t.Fatalf("edges = %+v", batch.Edges)
	}
	seed := discovery.CitationEndpoint{Provider: Key, ProviderID: "DOI:10.1000/abc", DOI: "10.1000/abc"}
	if batch.Edges[0].From != seed || batch.Edges[0].To.ProviderID != "p1" || batch.Edges[0].To.DOI != "10.1000/one" {
		t.Fatalf("first edge = %+v", batch.Edges[0])
	}
	if batch.Total == nil || *batch.Total != 5 || !batch.HasMore || batch.Next != (discovery.Cursor{Offset: 2}) {
		t.Fatalf("batch envelope = %+v", batch)
	}
	warnings := strings.Join(batch.Warnings, "\n")
	for _, want := range []string{"bounded by limit/offset", "applied to returned records locally", "dropped 1 record", "kept 1 record", "dropped 1 citation entr"} {
		if !strings.Contains(warnings, want) {
			t.Fatalf("warnings %q do not contain %q", warnings, want)
		}
	}
}

func TestCitationForwardUsesProviderIDAndCitingPaper(t *testing.T) {
	var seen url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/paper/abc123/citations" {
			t.Errorf("path = %q", r.URL.Path)
		}
		seen = r.URL.Query()
		_, _ = w.Write([]byte(`{
			"offset": 0, "limit": 10, "next": null, "total": 1,
			"data": [{"citingPaper": {"paperId": "p3", "title": "Citing", "year": 2020}}]
		}`))
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	batch, err := provider.CitationPage(context.Background(), discovery.CitationRequest{
		Seed: discovery.Identifier{ProviderID: "abc123"}, Direction: discovery.DirectionForward,
	}, discovery.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if seen.Get("offset") != "0" || seen.Get("limit") != "10" {
		t.Fatalf("paging params = %v", seen)
	}
	if len(batch.Records) != 1 || batch.Records[0].ProviderID != "p3" {
		t.Fatalf("records = %+v", batch.Records)
	}
	if len(batch.Edges) != 1 || batch.Edges[0].From.ProviderID != "abc123" || batch.Edges[0].To.ProviderID != "p3" {
		t.Fatalf("edges = %+v", batch.Edges)
	}
	if batch.HasMore || batch.Next != (discovery.Cursor{}) || !batch.Bounded || !batch.Capped {
		t.Fatalf("forward page = %+v", batch)
	}
	if len(batch.Warnings) != 1 || !strings.Contains(batch.Warnings[0], "bounded by limit/offset") {
		t.Fatalf("warnings = %+v", batch.Warnings)
	}
}

func TestCitationClampsAtTheOffsetCeiling(t *testing.T) {
	requests := 0
	var limits []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		limits = append(limits, r.URL.Query().Get("limit")+"@"+r.URL.Query().Get("offset"))
		_, _ = w.Write([]byte(`{"offset": 9995, "limit": 4, "next": null, "total": 0, "data": []}`))
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	request := discovery.CitationRequest{Seed: discovery.Identifier{ProviderID: "abc123"}, Direction: discovery.DirectionBackward}
	batch, err := provider.CitationPage(context.Background(), request, discovery.Cursor{Offset: 9995}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !batch.Bounded || !batch.Capped || !hasWarning(batch.Warnings, "reduced to 4 records") {
		t.Fatalf("ceiling page = %+v", batch)
	}
	if len(limits) != 1 || limits[0] != "4@9995" {
		t.Fatalf("requests = %v", limits)
	}

	beyond, err := provider.CitationPage(context.Background(), request, discovery.Cursor{Offset: 9999}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if requests != 1 || len(beyond.Records) != 0 || !beyond.Capped || !hasWarning(beyond.Warnings, "offset 9999") {
		t.Fatalf("beyond-ceiling page = %+v (requests %d)", beyond, requests)
	}
}

func TestCitationMapsProviderFailures(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
	}{
		{http.StatusNotFound, discovery.CodeNotFound},
		{http.StatusUnauthorized, discovery.CodeAuth},
		{http.StatusForbidden, discovery.CodeAuth},
		{http.StatusTooManyRequests, discovery.CodeRateLimited},
		{http.StatusBadGateway, discovery.CodeTemporary},
		{http.StatusBadRequest, discovery.CodeBadRequest},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
		}))
		provider := New(Config{Enabled: true, BaseURL: server.URL})
		_, err := provider.CitationPage(context.Background(), discovery.CitationRequest{
			Seed: discovery.Identifier{ProviderID: "abc123"}, Direction: discovery.DirectionForward,
		}, discovery.Cursor{}, 10)
		var failure *discovery.ProviderError
		if !errors.As(err, &failure) || failure.Code != tc.code {
			t.Fatalf("status %d mapped to %+v", tc.status, err)
		}
		server.Close()
	}
}

func TestCitationRejectsMalformedEnvelopes(t *testing.T) {
	for _, fixture := range []string{
		`{"unexpected":true}`,
		`{"data":null}`,
		`not json`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(fixture))
		}))
		provider := New(Config{Enabled: true, BaseURL: server.URL})
		_, err := provider.CitationPage(context.Background(), discovery.CitationRequest{
			Seed: discovery.Identifier{ProviderID: "abc123"}, Direction: discovery.DirectionBackward,
		}, discovery.Cursor{}, 10)
		var failure *discovery.ProviderError
		if !errors.As(err, &failure) || failure.Code != discovery.CodeInvalidResponse {
			t.Fatalf("fixture %q mapped to %+v", fixture, err)
		}
		server.Close()
	}
}

func TestCitationDescriptorDeclaresDirections(t *testing.T) {
	caps := New(Config{Enabled: true}).Describe().Capabilities
	if !caps.References || !caps.Citations {
		t.Fatalf("citation capabilities = %+v", caps)
	}
}

func hasWarning(warnings []string, fragment string) bool {
	for _, warning := range warnings {
		if strings.Contains(warning, fragment) {
			return true
		}
	}
	return false
}
