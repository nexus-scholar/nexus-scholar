package semanticscholar

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"app/internal/discovery"
)

func queryFixture() discovery.Query {
	from, to := 2018, 2024
	return discovery.Query{
		Concepts: []discovery.Concept{
			{Terms: []string{"weed segmentation", "weed mapping"}, Operator: "OR"},
			{Terms: []string{"uav"}, Operator: "AND"},
		},
		FromYear: &from, ToYear: &to, Languages: []string{"en"}, OpenAccess: true,
	}
}

const searchFixture = `{
  "total": 42,
  "token": "s2-token-2",
  "data": [
    {
      "paperId": "abc123",
      "title": "Multispectral weed segmentation",
      "abstract": "Weed segmentation with UAVs.",
      "venue": "Remote Sensing",
      "year": 2023,
      "externalIds": {"DOI": "10.1000/ABC", "CorpusId": 215416146},
      "url": "https://www.semanticscholar.org/paper/abc123",
      "isOpenAccess": true,
      "openAccessPdf": {"url": "https://example.org/paper.pdf", "status": "GREEN"},
      "publicationTypes": ["JournalArticle"],
      "authors": [{"authorId": "1", "name": "Ada Rossi"}, {"authorId": "2", "name": ""}]
    },
    {
      "paperId": "def456",
      "title": "Band registration study",
      "abstract": null,
      "venue": null,
      "year": null,
      "externalIds": null,
      "url": null,
      "isOpenAccess": false,
      "openAccessPdf": null,
      "publicationTypes": null,
      "authors": null
    }
  ]
}`

func TestTranslateMapsBooleanFiltersAndDisclosesDrops(t *testing.T) {
	provider := New(Config{Enabled: true})
	translated, err := provider.Translate(queryFixture())
	if err != nil {
		t.Fatal(err)
	}
	if translated.Query != `("weed segmentation" | "weed mapping") + uav` {
		t.Fatalf("executed query = %q", translated.Query)
	}
	for _, applied := range []string{"boolean_operators", "title_and_abstract_search", "from_year", "to_year", "open_access"} {
		if !contains(translated.Applied, applied) {
			t.Fatalf("applied %q missing from %+v", applied, translated.Applied)
		}
	}
	if !contains(translated.Unapplied, "languages") {
		t.Fatalf("unapplied languages missing from %+v", translated.Unapplied)
	}
	params := map[string]string{}
	for _, param := range translated.Params {
		params[param.Name] = param.Value
	}
	if params["query"] != translated.Query || params["year"] != "2018-2024" {
		t.Fatalf("unexpected params: %+v", params)
	}
	if _, sent := params["openAccessPdf"]; !sent {
		t.Fatalf("open-access filter not translated: %+v", params)
	}
	if len(translated.Notes) == 0 {
		t.Fatal("expected translation notes")
	}
}

func TestTranslateYearBoundaries(t *testing.T) {
	provider := New(Config{Enabled: true})
	from, to := 2018, 2024
	for _, tc := range []struct {
		query discovery.Query
		want  string
	}{
		{discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"uav"}}}, FromYear: &from}, "2018-"},
		{discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"uav"}}}, ToYear: &to}, "-2024"},
		{discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"uav"}}}}, ""},
	} {
		translated, err := provider.Translate(tc.query)
		if err != nil {
			t.Fatal(err)
		}
		year := ""
		for _, param := range translated.Params {
			if param.Name == "year" {
				year = param.Value
			}
		}
		if year != tc.want {
			t.Fatalf("year = %q, want %q", year, tc.want)
		}
	}
}

func TestTranslateNeutralizesMatchSyntax(t *testing.T) {
	provider := New(Config{Enabled: true})
	translated, err := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"covid-19", "C++"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if translated.Query != `("covid 19" | C)` {
		t.Fatalf("executed query = %q", translated.Query)
	}
	if !hasNote(translated.Notes, "match syntax") {
		t.Fatalf("expected a sanitization note: %+v", translated.Notes)
	}
	_, err = provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"---"}}}})
	var invalid *discovery.Invalid
	if !errors.As(err, &invalid) {
		t.Fatalf("an all-operator term mapped to %+v", err)
	}
}

func TestFetchSendsTranslatedFiltersAndNormalizesRecords(t *testing.T) {
	var seen url.Values
	var raw string
	var apiKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/paper/search/bulk" {
			t.Errorf("path = %q", r.URL.Path)
		}
		seen = r.URL.Query()
		raw = r.URL.RawQuery
		apiKey = r.Header.Get("x-api-key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(searchFixture))
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, err := provider.Translate(queryFixture())
	if err != nil {
		t.Fatal(err)
	}
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 50)
	if err != nil {
		t.Fatal(err)
	}
	if seen.Get("query") != `("weed segmentation" | "weed mapping") + uav` || seen.Get("year") != "2018-2024" {
		t.Fatalf("unexpected request params: %v", seen)
	}
	if !seen.Has("openAccessPdf") || strings.Contains(raw, "openAccessPdf=") {
		t.Fatalf("open-access filter was not sent as a bare parameter: %q", raw)
	}
	if seen.Get("token") != "" || seen.Get("limit") != "" {
		t.Fatalf("first page sent paging params: %v", seen)
	}
	if fields := seen.Get("fields"); !strings.Contains(fields, "paperId") || !strings.Contains(fields, "abstract") || !strings.Contains(fields, "openAccessPdf") {
		t.Fatalf("fields projection = %q", fields)
	}
	if apiKey != "" {
		t.Fatalf("unconfigured key was sent: %q", apiKey)
	}
	if !batch.HasMore || batch.Next.Token != "s2-token-2" || batch.Total == nil || *batch.Total != 42 {
		t.Fatalf("unexpected batch envelope: %+v", batch)
	}
	if len(batch.Records) != 2 {
		t.Fatalf("records = %d", len(batch.Records))
	}
	first := batch.Records[0]
	if first.Provider != Key || first.ProviderID != "abc123" || first.DOI != "10.1000/abc" ||
		first.Title != "Multispectral weed segmentation" || first.Year == nil || *first.Year != 2023 ||
		first.Abstract != "Weed segmentation with UAVs." || first.Venue != "Remote Sensing" ||
		first.Type != "JournalArticle" || len(first.Authors) != 1 || first.Authors[0] != "Ada Rossi" ||
		!first.OpenAccess || first.URL != "https://www.semanticscholar.org/paper/abc123" {
		t.Fatalf("unexpected record: %+v", first)
	}
	second := batch.Records[1]
	if second.ProviderID != "def456" || second.Abstract != "" || second.DOI != "" || second.Year != nil || second.OpenAccess {
		t.Fatalf("missing fields were invented: %+v", second)
	}
}

func TestFetchSendsContinuationTokenAndAPIKey(t *testing.T) {
	var seen url.Values
	var apiKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.URL.Query()
		apiKey = r.Header.Get("x-api-key")
		_, _ = w.Write([]byte(`{"total":0,"data":[]}`))
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, APIKey: func() string { return "secret-key" }, BaseURL: server.URL})
	translated, _ := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"uav"}}}})
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{Token: "next-page"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if seen.Get("token") != "next-page" {
		t.Fatalf("continuation token not sent: %v", seen)
	}
	if apiKey != "secret-key" {
		t.Fatalf("api key header = %q", apiKey)
	}
	if batch.HasMore {
		t.Fatalf("an empty token must end paging: %+v", batch)
	}
}

func TestFetchAcceptsAStringTotal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"total":"42","data":[]}`))
	}))
	defer server.Close()
	provider := New(Config{Enabled: true, BaseURL: server.URL})
	batch, err := provider.Fetch(context.Background(), discovery.TranslatedQuery{Provider: Key}, discovery.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if batch.Total == nil || *batch.Total != 42 || batch.HasMore {
		t.Fatalf("unexpected batch: %+v", batch)
	}
}

func TestFetchMapsProviderFailures(t *testing.T) {
	for _, tc := range []struct {
		status    int
		code      string
		retryable bool
	}{
		{http.StatusUnauthorized, discovery.CodeAuth, false},
		{http.StatusForbidden, discovery.CodeAuth, false},
		{http.StatusTooManyRequests, discovery.CodeRateLimited, true},
		{http.StatusBadGateway, discovery.CodeTemporary, true},
		{http.StatusBadRequest, discovery.CodeBadRequest, false},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
		}))
		provider := New(Config{Enabled: true, BaseURL: server.URL})
		_, err := provider.Fetch(context.Background(), discovery.TranslatedQuery{Provider: Key}, discovery.Cursor{}, 10)
		var failure *discovery.ProviderError
		if !errors.As(err, &failure) || failure.Code != tc.code || failure.Retryable != tc.retryable {
			t.Fatalf("status %d mapped to %+v", tc.status, err)
		}
		server.Close()
	}
}

func TestFetchRejectsMalformedEnvelopes(t *testing.T) {
	for _, fixture := range []string{
		`{"unexpected":true}`,
		`{"data":null}`,
		`{"total":"many","data":[]}`,
		`not json`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(fixture))
		}))
		provider := New(Config{Enabled: true, BaseURL: server.URL})
		_, err := provider.Fetch(context.Background(), discovery.TranslatedQuery{Provider: Key}, discovery.Cursor{}, 10)
		var failure *discovery.ProviderError
		if !errors.As(err, &failure) || failure.Code != discovery.CodeInvalidResponse {
			t.Fatalf("fixture %q mapped to %+v", fixture, err)
		}
		server.Close()
	}
}

func TestResolveByDOI(t *testing.T) {
	var seen url.Values
	var apiKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/paper/DOI:10.1000/abc" {
			t.Errorf("resolve path = %q", r.URL.Path)
		}
		seen = r.URL.Query()
		apiKey = r.Header.Get("x-api-key")
		_, _ = w.Write([]byte(`{
			"paperId": "abc123",
			"title": "Resolved paper",
			"year": 2020,
			"externalIds": {"DOI": "10.1000/abc"},
			"authors": [{"name": "Ada Rossi"}],
			"venue": "Journal",
			"openAccessPdf": {"url": "https://example.org/resolved.pdf"},
			"publicationTypes": ["JournalArticle"]
		}`))
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, APIKey: func() string { return "secret-key" }, BaseURL: server.URL})
	record, err := provider.Resolve(context.Background(), discovery.Identifier{DOI: "https://doi.org/10.1000/ABC"})
	if err != nil {
		t.Fatal(err)
	}
	if record.ProviderID != "abc123" || record.DOI != "10.1000/abc" || record.Title != "Resolved paper" ||
		record.Year == nil || *record.Year != 2020 || len(record.Authors) != 1 || !record.OpenAccess ||
		record.URL != "https://example.org/resolved.pdf" {
		t.Fatalf("unexpected resolved record: %+v", record)
	}
	if !strings.Contains(seen.Get("fields"), "externalIds") || apiKey != "secret-key" {
		t.Fatalf("resolve request: fields=%q key=%q", seen.Get("fields"), apiKey)
	}
	if _, err := provider.Resolve(context.Background(), discovery.Identifier{}); err == nil {
		t.Fatal("expected an invalid identifier refusal")
	}
}

func TestResolveMapsMissingPaper(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	provider := New(Config{Enabled: true, BaseURL: server.URL})
	_, err := provider.Resolve(context.Background(), discovery.Identifier{DOI: "10.1000/missing"})
	var failure *discovery.ProviderError
	if !errors.As(err, &failure) || failure.Code != discovery.CodeNotFound {
		t.Fatalf("missing paper mapped to %+v", err)
	}
}

func TestDescriptorDeclaresHonestCapabilities(t *testing.T) {
	descriptor := New(Config{}).Describe()
	if descriptor.Available || descriptor.DisabledReason == "" || descriptor.Credential != "not_required" {
		t.Fatalf("unexpected descriptor: %+v", descriptor)
	}
	if descriptor.Key != "semanticscholar" {
		t.Fatalf("registry key = %q", descriptor.Key)
	}
	withKey := New(Config{Enabled: true, APIKey: func() string { return "k" }}).Describe()
	if !withKey.Available || withKey.Credential != "present" {
		t.Fatalf("unexpected keyed descriptor: %+v", withKey)
	}
	caps := withKey.Capabilities
	if !caps.Search || !caps.BooleanOperators || !caps.CursorPaging || !caps.ResolveByDOI ||
		!caps.OpenAccessFilter || !caps.YearRange || caps.FieldedSearch || caps.LanguageFilter {
		t.Fatalf("unexpected capabilities: %+v", caps)
	}
	if caps.MaxPageSize != 1000 || caps.MaxRecords != discovery.GlobalCeiling {
		t.Fatalf("unexpected limits: %+v", caps)
	}
	raw, err := json.Marshal(caps)
	if err != nil || !strings.Contains(string(raw), `"boolean_operators":true`) || !strings.Contains(string(raw), `"language_filter":false`) {
		t.Fatalf("capability contract changed: %s %v", raw, err)
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func hasNote(notes []string, fragment string) bool {
	for _, note := range notes {
		if strings.Contains(note, fragment) {
			return true
		}
	}
	return false
}
