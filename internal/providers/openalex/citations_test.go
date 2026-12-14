package openalex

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

func TestCitationBackwardHydratesReferencedWorksWithFilterAndDates(t *testing.T) {
	var hydration url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/works/https://doi.org/10.1000/seed"):
			_, _ = w.Write([]byte(`{
				"id": "https://openalex.org/W1",
				"doi": "https://doi.org/10.1000/SEED",
				"title": "Seed",
				"referenced_works": ["https://openalex.org/W2", "W3", "https://openalex.org/W2", "W4"]
			}`))
		case r.URL.Path == "/works":
			hydration = r.URL.Query()
			_, _ = w.Write([]byte(`{
				"meta": {"count": 2, "next_cursor": "ref-next"},
				"results": [
					{"id": "https://openalex.org/W2", "doi": "https://doi.org/10.1000/TWO", "title": "Two", "publication_year": 2020, "authorships": [{"author": {"display_name": "Ada Rossi"}}], "open_access": {"is_oa": true}},
					{"id": "https://openalex.org/W3", "title": "Three", "publication_year": 2021}
				]
			}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	from, to := 2018, 2024
	batch, err := provider.CitationPage(context.Background(), discovery.CitationRequest{
		Seed:      discovery.Identifier{DOI: "https://doi.org/10.1000/SEED"},
		Direction: discovery.DirectionBackward,
		FromYear:  &from, ToYear: &to,
	}, discovery.Cursor{}, 2)
	if err != nil {
		t.Fatal(err)
	}
	filter := hydration.Get("filter")
	for _, want := range []string{
		"openalex_id:W2|W3",
		"from_publication_date:2018-01-01",
		"to_publication_date:2024-12-31",
	} {
		if !strings.Contains(filter, want) {
			t.Fatalf("filter %q does not contain %q", filter, want)
		}
	}
	if strings.Contains(filter, "W4") {
		t.Fatalf("page size did not bound the hydration filter: %q", filter)
	}
	if hydration.Get("per-page") != "2" || hydration.Get("cursor") != "*" {
		t.Fatalf("unexpected paging params: %v", hydration)
	}
	if hydration.Get("api_key") != "" {
		t.Fatalf("unconfigured key was sent: %v", hydration)
	}
	if batch.Provider != Key || batch.Direction != discovery.DirectionBackward || batch.Seed.DOI != "https://doi.org/10.1000/SEED" {
		t.Fatalf("batch provenance = %+v", batch)
	}
	if len(batch.Records) != 2 || batch.Records[0].ProviderID != "W2" || batch.Records[0].DOI != "10.1000/two" {
		t.Fatalf("references were not normalized: %+v", batch.Records)
	}
	if len(batch.Edges) != 2 || batch.Edges[0].From.ProviderID != "W1" || batch.Edges[0].To.ProviderID != "W2" ||
		batch.Edges[1].From.ProviderID != "W1" || batch.Edges[1].To.ProviderID != "W3" {
		t.Fatalf("edges = %+v", batch.Edges)
	}
	if !batch.HasMore || batch.Next != (discovery.Cursor{Offset: 0, Token: "ref-next"}) || !batch.Bounded || !batch.Capped {
		t.Fatalf("bounded read not reported: %+v", batch)
	}
	if batch.Total == nil || *batch.Total != 3 {
		t.Fatalf("reference total = %v", batch.Total)
	}
}

func TestCitationBackwardContinuesCursorThenAdvancesTheChunk(t *testing.T) {
	cursors := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/works/https://doi.org/") {
			_, _ = w.Write([]byte(`{"id":"https://openalex.org/W1","referenced_works":["W2","W3","W4"]}`))
			return
		}
		values := r.URL.Query()
		cursors = append(cursors, values.Get("cursor"))
		filter := values.Get("filter")
		switch {
		case strings.Contains(filter, "W2|W3") && values.Get("cursor") == "*":
			_, _ = w.Write([]byte(`{"meta":{"count":2,"next_cursor":"next"},"results":[{"id":"https://openalex.org/W2","title":"Two"}]}`))
		case strings.Contains(filter, "W2|W3") && values.Get("cursor") == "next":
			_, _ = w.Write([]byte(`{"meta":{"count":2,"next_cursor":null},"results":[{"id":"https://openalex.org/W3","title":"Three"}]}`))
		case strings.Contains(filter, "W4"):
			_, _ = w.Write([]byte(`{"meta":{"count":1,"next_cursor":null},"results":[{"id":"https://openalex.org/W4","title":"Four"}]}`))
		default:
			t.Errorf("unexpected hydration filter %q", filter)
		}
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	request := discovery.CitationRequest{Seed: discovery.Identifier{DOI: "10.1/seed"}, Direction: discovery.DirectionBackward}
	first, err := provider.CitationPage(context.Background(), request, discovery.Cursor{}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !first.HasMore || first.Next != (discovery.Cursor{Offset: 0, Token: "next"}) {
		t.Fatalf("first page = %+v", first)
	}
	second, err := provider.CitationPage(context.Background(), request, first.Next, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !second.HasMore || second.Next != (discovery.Cursor{Offset: 2}) || !second.Capped {
		t.Fatalf("second page = %+v", second)
	}
	third, err := provider.CitationPage(context.Background(), request, second.Next, 2)
	if err != nil {
		t.Fatal(err)
	}
	if third.HasMore || third.Capped || third.Bounded || len(third.Records) != 1 || third.Records[0].ProviderID != "W4" {
		t.Fatalf("final page = %+v", third)
	}
	want := []string{"*", "next", "*"}
	if len(cursors) != len(want) {
		t.Fatalf("cursors = %v", cursors)
	}
	for i := range want {
		if cursors[i] != want[i] {
			t.Fatalf("cursors = %v, want %v", cursors, want)
		}
	}
}

func TestCitationForwardPagesCitingWorks(t *testing.T) {
	cursors := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/works/W1" {
			_, _ = w.Write([]byte(`{"id":"https://openalex.org/W1","title":"Seed"}`))
			return
		}
		values := r.URL.Query()
		cursors = append(cursors, values.Get("cursor"))
		filter := values.Get("filter")
		if !strings.Contains(filter, "cites:W1") || !strings.Contains(filter, "from_publication_date:2020-01-01") {
			t.Errorf("forward filter = %q", filter)
		}
		if values.Get("per-page") != "1" {
			t.Errorf("per-page = %q", values.Get("per-page"))
		}
		if values.Get("cursor") == "*" {
			_, _ = w.Write([]byte(`{"meta":{"count":5,"next_cursor":"cite-next"},"results":[{"id":"https://openalex.org/W9","doi":"https://doi.org/10.1/NINE","title":"Citing"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"meta":{"count":5,"next_cursor":null},"results":[]}`))
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	from := 2020
	request := discovery.CitationRequest{Seed: discovery.Identifier{ProviderID: "W1"}, Direction: discovery.DirectionForward, FromYear: &from}
	first, err := provider.CitationPage(context.Background(), request, discovery.Cursor{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Records) != 1 || first.Records[0].ProviderID != "W9" || first.Records[0].DOI != "10.1/nine" {
		t.Fatalf("records = %+v", first.Records)
	}
	if len(first.Edges) != 1 || first.Edges[0].From.ProviderID != "W1" || first.Edges[0].To.ProviderID != "W9" {
		t.Fatalf("edges = %+v", first.Edges)
	}
	if first.Total == nil || *first.Total != 5 || !first.HasMore || first.Next.Token != "cite-next" || !first.Capped {
		t.Fatalf("forward page = %+v", first)
	}
	second, err := provider.CitationPage(context.Background(), request, first.Next, 1)
	if err != nil {
		t.Fatal(err)
	}
	if second.HasMore || second.Capped || second.Bounded || second.Total == nil || *second.Total != 5 {
		t.Fatalf("final forward page = %+v", second)
	}
	if len(cursors) != 2 || cursors[0] != "*" || cursors[1] != "cite-next" {
		t.Fatalf("cursors = %v", cursors)
	}
}

func TestCitationMapsSeedLookupFailures(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
	}{
		{http.StatusNotFound, discovery.CodeNotFound},
		{http.StatusUnauthorized, discovery.CodeAuth},
		{http.StatusTooManyRequests, discovery.CodeRateLimited},
		{http.StatusBadGateway, discovery.CodeTemporary},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
		}))
		provider := New(Config{Enabled: true, BaseURL: server.URL})
		_, err := provider.CitationPage(context.Background(), discovery.CitationRequest{
			Seed: discovery.Identifier{DOI: "10.1/missing"}, Direction: discovery.DirectionBackward,
		}, discovery.Cursor{}, 10)
		var failure *discovery.ProviderError
		if !errors.As(err, &failure) || failure.Code != tc.code {
			t.Fatalf("status %d mapped to %+v", tc.status, err)
		}
		server.Close()
	}

	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	provider := New(Config{Enabled: true, BaseURL: server.URL})
	var invalid *discovery.Invalid
	if _, err := provider.CitationPage(context.Background(), discovery.CitationRequest{Direction: discovery.DirectionBackward}, discovery.Cursor{}, 10); !errors.As(err, &invalid) {
		t.Fatalf("missing seed mapped to %v", err)
	}
	if requests != 0 {
		t.Fatalf("an invalid request reached the network %d time(s)", requests)
	}
}

func TestCitationRejectsMalformedWorksEnvelope(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/works/") {
			_, _ = w.Write([]byte(`{"id":"https://openalex.org/W1"}`))
			return
		}
		_, _ = w.Write([]byte(`{"unexpected":true}`))
	}))
	defer server.Close()
	provider := New(Config{Enabled: true, BaseURL: server.URL})
	_, err := provider.CitationPage(context.Background(), discovery.CitationRequest{
		Seed: discovery.Identifier{ProviderID: "W1"}, Direction: discovery.DirectionForward,
	}, discovery.Cursor{}, 10)
	var failure *discovery.ProviderError
	if !errors.As(err, &failure) || failure.Code != discovery.CodeInvalidResponse {
		t.Fatalf("malformed envelope mapped to %+v", err)
	}
}

func TestDescriptorDeclaresCitationDirections(t *testing.T) {
	caps := New(Config{Enabled: true}).Describe().Capabilities
	if !caps.References || !caps.Citations {
		t.Fatalf("citation capabilities = %+v", caps)
	}
}
