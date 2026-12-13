package crossref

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
	from, to := 2015, 2024
	return discovery.Query{
		Concepts: []discovery.Concept{
			{Terms: []string{"weed segmentation", "weed mapping"}, Operator: "OR"},
			{Terms: []string{"uav"}, Operator: "AND"},
		},
		FromYear: &from, ToYear: &to, Languages: []string{"en"}, OpenAccess: true,
	}
}

const worksFixture = `{
  "status": "ok",
  "message-type": "work-list",
  "message": {
    "total-results": 120,
    "next-cursor": "next-page",
    "items": [
      {
        "DOI": "10.1000/ABC",
        "title": ["Weed mapping with drones"],
        "author": [
          {"given": "Ada", "family": "Rossi"},
          {"family": "Chen"}
        ],
        "issued": {"date-parts": [[2022, 5, 1]]},
        "abstract": "<jats:p>Weed &amp; crop mapping from <jats:italic>UAV</jats:italic> imagery.</jats:p>",
        "container-title": ["Precision Agriculture"],
        "type": "journal-article",
        "URL": "https://example.org/paper"
      },
      {
        "DOI": "10.1000/def",
        "title": [],
        "author": [],
        "issued": {"date-parts": []},
        "abstract": "",
        "container-title": [],
        "type": "posted-content"
      }
    ]
  }
}`

func TestTranslateDisclosesUnexpressedConstraints(t *testing.T) {
	provider := New(Config{Enabled: true, Mailto: func() string { return "lab@example.org" }})
	translated, err := provider.Translate(queryFixture())
	if err != nil {
		t.Fatal(err)
	}
	if translated.Query != "weed segmentation weed mapping uav" {
		t.Fatalf("executed text = %q", translated.Query)
	}
	for _, missing := range []string{"boolean_operators", "languages", "open_access"} {
		if !contains(translated.Unapplied, missing) {
			t.Fatalf("unapplied %q missing from %+v", missing, translated.Unapplied)
		}
	}
	if len(translated.Notes) == 0 {
		t.Fatal("expected translation notes")
	}
	params := map[string]string{}
	for _, param := range translated.Params {
		params[param.Name] = param.Value
	}
	if params["filter"] != "from-pub-date:2015-01-01,until-pub-date:2024-12-31" {
		t.Fatalf("filter = %q", params["filter"])
	}
	if _, stored := params["mailto"]; stored {
		t.Fatal("the contact email must not be part of the persisted translation")
	}
}

func TestFetchSendsContactAtTransportTime(t *testing.T) {
	var seen url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.URL.Query()
		_, _ = w.Write([]byte(`{"message":{"total-results":0,"items":[]}}`))
	}))
	defer server.Close()
	provider := New(Config{Enabled: true, Mailto: func() string { return "lab@example.org" }, BaseURL: server.URL})
	translated, _ := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"uav"}}}})
	if _, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10); err != nil {
		t.Fatal(err)
	}
	if seen.Get("mailto") != "lab@example.org" {
		t.Fatalf("contact email not sent at transport time: %v", seen)
	}
}

func TestFetchNormalizesRecordsAndPaging(t *testing.T) {
	var seen url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/works" {
			t.Errorf("path = %q", r.URL.Path)
		}
		seen = r.URL.Query()
		_, _ = w.Write([]byte(worksFixture))
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, _ := provider.Translate(queryFixture())
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if seen.Get("query") != "weed segmentation weed mapping uav" || seen.Get("rows") != "2" || seen.Get("cursor") != "*" {
		t.Fatalf("unexpected request params: %v", seen)
	}
	if !strings.Contains(seen.Get("select"), "DOI") {
		t.Fatalf("select projection missing: %q", seen.Get("select"))
	}
	if batch.Total == nil || *batch.Total != 120 || !batch.HasMore || batch.Next.Token != "next-page" {
		t.Fatalf("unexpected envelope: %+v", batch)
	}
	first := batch.Records[0]
	if first.Provider != Key || first.ProviderID != "10.1000/abc" || first.DOI != "10.1000/abc" ||
		first.Title != "Weed mapping with drones" || first.Abstract != "Weed & crop mapping from UAV imagery." ||
		first.Venue != "Precision Agriculture" || first.Year == nil || *first.Year != 2022 ||
		len(first.Authors) != 2 || first.Authors[0] != "Ada Rossi" || first.Authors[1] != "Chen" {
		t.Fatalf("unexpected record: %+v", first)
	}
	if batch.Records[1].ProviderID == "" || batch.Records[1].Year != nil {
		t.Fatalf("fallback identity missing: %+v", batch.Records[1])
	}
}

func TestFetchStopsPagingOnAShortPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"message":{"total-results":0,"next-cursor":"still-set","items":[{"DOI":"10.1/one","title":["Only"]}]}}`))
	}))
	defer server.Close()
	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, _ := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"uav"}}}})
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if batch.HasMore {
		t.Fatalf("a short page must end paging: %+v", batch)
	}
}

func TestFetchMapsFailuresAndMalformedEnvelopes(t *testing.T) {
	statusServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	provider := New(Config{Enabled: true, BaseURL: statusServer.URL})
	_, err := provider.Fetch(context.Background(), discovery.TranslatedQuery{Provider: Key}, discovery.Cursor{}, 10)
	var failure *discovery.ProviderError
	if !errors.As(err, &failure) || failure.Code != discovery.CodeAuth {
		t.Fatalf("auth failure mapped to %+v", err)
	}
	statusServer.Close()

	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"message":{}}`))
	}))
	defer broken.Close()
	provider = New(Config{Enabled: true, BaseURL: broken.URL})
	if _, err := provider.Fetch(context.Background(), discovery.TranslatedQuery{Provider: Key}, discovery.Cursor{}, 10); !errors.As(err, &failure) || failure.Code != discovery.CodeInvalidResponse {
		t.Fatalf("malformed envelope mapped to %+v", err)
	}
}

func TestResolveByDOI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/works/10.1000/abc" {
			t.Errorf("resolve path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"message":{"DOI":"10.1000/abc","title":["Resolved"],"issued":{"date-parts":[[2021]]}}}`))
	}))
	defer server.Close()
	provider := New(Config{Enabled: true, BaseURL: server.URL})
	record, err := provider.Resolve(context.Background(), discovery.Identifier{DOI: "https://doi.org/10.1000/ABC"})
	if err != nil {
		t.Fatal(err)
	}
	if record.DOI != "10.1000/abc" || record.Title != "Resolved" || record.Year == nil || *record.Year != 2021 {
		t.Fatalf("unexpected record: %+v", record)
	}
	if _, err := provider.Resolve(context.Background(), discovery.Identifier{}); err == nil {
		t.Fatal("expected a DOI requirement")
	}
}

func TestDescriptorReportsDisabledAndApproximateSearch(t *testing.T) {
	descriptor := New(Config{}).Describe()
	if descriptor.Available || descriptor.DisabledReason == "" {
		t.Fatalf("unexpected descriptor: %+v", descriptor)
	}
	raw, err := json.Marshal(descriptor.Capabilities)
	if err != nil || !strings.Contains(string(raw), `"boolean_operators":false`) || !strings.Contains(string(raw), `"language_filter":false`) {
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
