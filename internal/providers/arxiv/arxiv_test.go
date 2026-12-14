package arxiv

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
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

const searchFixture = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:opensearch="http://a9.com/-/spec/opensearch/1.1/" xmlns:arxiv="http://arxiv.org/schemas/atom">
  <link href="http://arxiv.org/api/query?search_query=all:electron" rel="self" type="application/atom+xml"/>
  <title type="html">arXiv Query: search_query=&amp;id_list=&amp;start=0&amp;max_results=10</title>
  <id>http://arxiv.org/api/cHxbiOdZaP54RwM+WHQ9dW8sz2g</id>
  <updated>2024-02-01T00:00:00Z</updated>
  <opensearch:totalResults>42</opensearch:totalResults>
  <opensearch:startIndex>0</opensearch:startIndex>
  <opensearch:itemsPerPage>10</opensearch:itemsPerPage>
  <entry>
    <id>http://arxiv.org/abs/2401.00001v2</id>
    <updated>2024-02-01T00:00:00Z</updated>
    <published>2024-01-02T00:00:00Z</published>
    <title>Multispectral   weed
      segmentation</title>
    <summary>  Weeds are segmented
      from UAV imagery.  </summary>
    <author><name>Ada Rossi</name></author>
    <author><name>Bo Chen</name></author>
    <author><name> </name></author>
    <link href="http://arxiv.org/abs/2401.00001v2" rel="alternate" type="text/html"/>
    <link title="pdf" href="http://arxiv.org/pdf/2401.00001v2" rel="related" type="application/pdf"/>
    <arxiv:primary_category term="cs.CV" scheme="http://arxiv.org/schemas/atom"/>
    <category term="cs.CV" scheme="http://arxiv.org/schemas/atom"/>
    <category term="cs.LG" scheme="http://arxiv.org/schemas/atom"/>
    <arxiv:doi>10.1000/ABC</arxiv:doi>
    <arxiv:journal_ref>Remote Sensing 12 (2024)</arxiv:journal_ref>
  </entry>
  <entry>
    <id>https://arxiv.org/abs/math/0309136v1</id>
    <published>2003-09-10T00:00:00Z</published>
    <title>Old style identifier</title>
    <summary>An older identifier.</summary>
    <author><name>Solo Author</name></author>
    <link href="https://arxiv.org/abs/math/0309136v1" rel="alternate" type="text/html"/>
  </entry>
</feed>`

const malformedQueryFixture = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>arXiv Query: search_query=&amp;id_list=1234.5678</title>
  <id>http://arxiv.org/api/errors</id>
  <updated>2024-02-01T00:00:00Z</updated>
  <entry>
    <id>http://arxiv.org/api/errors#incorrect_id_format_for_1234.5678</id>
    <title>Error</title>
    <summary>incorrect id format for 1234.5678</summary>
  </entry>
</feed>`

const rateLimitFixture = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>arXiv Query: search_query=all:electron</title>
  <id>http://arxiv.org/api/errors</id>
  <entry>
    <id>http://arxiv.org/api/errors#rate_exceeded</id>
    <title>Error</title>
    <summary>Rate exceeded: only 3 requests per second are allowed.</summary>
  </entry>
</feed>`

const temporaryFixture = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>arXiv Query: search_query=all:electron</title>
  <id>http://arxiv.org/api/errors</id>
  <entry>
    <id>http://arxiv.org/api/errors#service_unavailable</id>
    <title>Error</title>
    <summary>Service unavailable, try again later.</summary>
  </entry>
</feed>`

func feedFixture(total int, entries ...string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:opensearch="http://a9.com/-/spec/opensearch/1.1/">
  <opensearch:totalResults>%d</opensearch:totalResults>
  %s
</feed>`, total, strings.Join(entries, "\n"))
}

func entryFixture(id, published, title string) string {
	return fmt.Sprintf(`<entry>
    <id>http://arxiv.org/abs/%s</id>
    <published>%s</published>
    <title>%s</title>
    <summary>Abstract for %s.</summary>
    <author><name>Author</name></author>
    <link href="http://arxiv.org/abs/%s" rel="alternate" type="text/html"/>
  </entry>`, id, published, title, title, id)
}

func TestTranslateBuildsScopedBooleanQuery(t *testing.T) {
	provider := New(Config{Enabled: true})
	translated, err := provider.Translate(queryFixture())
	if err != nil {
		t.Fatal(err)
	}
	want := `((ti:"weed segmentation" OR abs:"weed segmentation") OR (ti:"weed mapping" OR abs:"weed mapping")) AND (ti:"uav" OR abs:"uav")`
	if translated.Query != want {
		t.Fatalf("executed query = %q", translated.Query)
	}
	for _, applied := range []string{"boolean_operators", "fielded_search", "title_and_abstract_search", "open_access"} {
		if !contains(translated.Applied, applied) {
			t.Fatalf("applied %q missing from %+v", applied, translated.Applied)
		}
	}
	for _, unapplied := range []string{"year_range", "languages"} {
		if !contains(translated.Unapplied, unapplied) {
			t.Fatalf("unapplied %q missing from %+v", unapplied, translated.Unapplied)
		}
	}
	params := paramsOf(translated)
	if params["search_query"] != want || params["local_from_year"] != "2018" || params["local_to_year"] != "2024" {
		t.Fatalf("unexpected params: %+v", params)
	}
	if _, sent := params["start"]; sent {
		t.Fatalf("translation recorded transport paging: %+v", params)
	}
	if !hasNote(translated.Notes, "submission year") || !hasNote(translated.Notes, "language") {
		t.Fatalf("expected honest notes: %+v", translated.Notes)
	}
}

func TestTranslateUsesAndNotForNegatedTerms(t *testing.T) {
	provider := New(Config{Enabled: true})
	translated, err := provider.Translate(discovery.Query{Concepts: []discovery.Concept{
		{Terms: []string{"drones"}},
		{Terms: []string{"-military"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := `(ti:"drones" OR abs:"drones") ANDNOT (ti:"military" OR abs:"military")`
	if translated.Query != want {
		t.Fatalf("executed query = %q", translated.Query)
	}
	if !hasNote(translated.Notes, "ANDNOT") {
		t.Fatalf("expected an exclusion note: %+v", translated.Notes)
	}
	translated, err = provider.Translate(discovery.Query{Concepts: []discovery.Concept{
		{Terms: []string{"drones"}},
		{Terms: []string{"-military", "-surveillance"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want = `(ti:"drones" OR abs:"drones") ANDNOT ((ti:"military" OR abs:"military") OR (ti:"surveillance" OR abs:"surveillance"))`
	if translated.Query != want {
		t.Fatalf("guarded exclusion = %q", translated.Query)
	}
	_, err = provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"-military"}}}})
	var invalid *discovery.Invalid
	if !errors.As(err, &invalid) {
		t.Fatalf("an all-exclusion query mapped to %+v", err)
	}
}

func TestTranslateReportsDroppedPhrases(t *testing.T) {
	terms := make([]string, 20)
	for index := range terms {
		terms[index] = fmt.Sprintf("a rather long concept phrase number %d", index)
	}
	provider := New(Config{Enabled: true})
	translated, err := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: terms}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(translated.Query) > maxSearchQueryLength {
		t.Fatalf("query is %d characters", len(translated.Query))
	}
	if translated.Query == "" {
		t.Fatal("every phrase was dropped")
	}
	if !hasNote(translated.Notes, "dropped phrases") || !hasNote(translated.Notes, "query budget") {
		t.Fatalf("dropped phrases were not reported: %+v", translated.Notes)
	}
}

func TestFetchSendsPagingAndNormalizesRecords(t *testing.T) {
	var seen url.Values
	var accept string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/query" {
			t.Errorf("path = %q", r.URL.Path)
		}
		seen = r.URL.Query()
		accept = r.Header.Get("Accept")
		w.Header().Set("Content-Type", "application/atom+xml")
		_, _ = w.Write([]byte(searchFixture))
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, err := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{Offset: 20}, 50)
	if err != nil {
		t.Fatal(err)
	}
	if seen.Get("search_query") != `(ti:"weed" OR abs:"weed")` || seen.Get("start") != "20" || seen.Get("max_results") != "50" {
		t.Fatalf("unexpected request params: %v", seen)
	}
	if accept != "application/atom+xml" {
		t.Fatalf("accept = %q", accept)
	}
	if !batch.HasMore || batch.Next.Offset != 22 || batch.Total == nil || *batch.Total != 42 {
		t.Fatalf("unexpected batch envelope: %+v", batch)
	}
	if len(batch.Records) != 2 {
		t.Fatalf("records = %d", len(batch.Records))
	}
	first := batch.Records[0]
	if first.Provider != Key || first.ProviderID != "2401.00001" || first.DOI != "10.1000/abc" ||
		first.Title != "Multispectral weed segmentation" || first.Year == nil || *first.Year != 2024 ||
		first.Abstract != "Weeds are segmented from UAV imagery." || first.Venue != "Remote Sensing 12 (2024)" ||
		first.Type != "preprint" || len(first.Authors) != 2 || first.Authors[0] != "Ada Rossi" ||
		first.Authors[1] != "Bo Chen" || !first.OpenAccess || first.URL != "http://arxiv.org/abs/2401.00001v2" {
		t.Fatalf("unexpected record: %+v", first)
	}
	second := batch.Records[1]
	if second.ProviderID != "math/0309136" || second.Year == nil || *second.Year != 2003 ||
		second.Venue != "" || second.DOI != "" || second.URL != "https://arxiv.org/abs/math/0309136v1" {
		t.Fatalf("unexpected record: %+v", second)
	}
}

func TestFetchStopsAtReportedTotal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(feedFixture(2, entryFixture("2401.00002v1", "2024-01-01T00:00:00Z", "Second"), entryFixture("2401.00003v1", "2024-01-01T00:00:00Z", "Third"))))
	}))
	defer server.Close()
	provider := New(Config{Enabled: true, BaseURL: server.URL})
	batch, err := provider.Fetch(context.Background(), discovery.TranslatedQuery{Provider: Key}, discovery.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if batch.HasMore {
		t.Fatalf("a page ending at the reported total kept paging: %+v", batch)
	}
}

func TestFetchFiltersYearsLocally(t *testing.T) {
	starts := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := r.URL.Query().Get("start")
		starts = append(starts, start)
		switch start {
		case "0":
			_, _ = w.Write([]byte(feedFixture(4,
				entryFixture("2401.00010v1", "2010-01-01T00:00:00Z", "Too early"),
				entryFixture("2401.00011v1", "2011-01-01T00:00:00Z", "Still early"),
			)))
		case "2":
			_, _ = w.Write([]byte(feedFixture(4,
				entryFixture("2401.00012v1", "2020-01-01T00:00:00Z", "In range one"),
				entryFixture("2401.00013v1", "2020-06-01T00:00:00Z", "In range two"),
				entryFixture("2401.00014v1", "2021-01-01T00:00:00Z", "In range three"),
			)))
		default:
			t.Errorf("unexpected start %q", start)
			_, _ = w.Write([]byte(feedFixture(4)))
		}
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	from, to := 2018, 2024
	translated, err := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}, FromYear: &from, ToYear: &to})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Records) != 3 {
		t.Fatalf("records = %d", len(batch.Records))
	}
	for _, record := range batch.Records {
		if record.Year == nil || *record.Year < from || *record.Year > to {
			t.Fatalf("out-of-range record survived: %+v", record)
		}
	}
	if batch.Total != nil {
		t.Fatalf("filtered batch claimed a provider total: %+v", batch.Total)
	}
	if batch.HasMore || batch.Next.Offset != 5 {
		t.Fatalf("unexpected paging: %+v", batch)
	}
	if len(starts) != 2 || starts[0] != "0" || starts[1] != "2" {
		t.Fatalf("starts = %v", starts)
	}
}

func TestFetchMapsErrorEntriesInSuccessfulFeeds(t *testing.T) {
	for _, tc := range []struct {
		fixture   string
		code      string
		retryable bool
	}{
		{malformedQueryFixture, discovery.CodeBadRequest, false},
		{rateLimitFixture, discovery.CodeRateLimited, true},
		{temporaryFixture, discovery.CodeTemporary, true},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(tc.fixture))
		}))
		provider := New(Config{Enabled: true, BaseURL: server.URL})
		batch, err := provider.Fetch(context.Background(), discovery.TranslatedQuery{Provider: Key}, discovery.Cursor{}, 10)
		var failure *discovery.ProviderError
		if !errors.As(err, &failure) || failure.Code != tc.code || failure.Retryable != tc.retryable {
			t.Fatalf("fixture mapped to %+v (batch %+v)", err, batch)
		}
		server.Close()
	}
}

func TestFetchRejectsMalformedXML(t *testing.T) {
	for _, fixture := range []string{
		`not xml at all`,
		`<html><body>proxy error</body></html>`,
		`<feed xmlns="http://www.w3.org/2005/Atom"><entry>`,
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

func TestFetchMapsHTTPFailures(t *testing.T) {
	for _, tc := range []struct {
		status    int
		code      string
		retryable bool
	}{
		{http.StatusForbidden, discovery.CodeAuth, false},
		{http.StatusTooManyRequests, discovery.CodeRateLimited, true},
		{http.StatusBadGateway, discovery.CodeTemporary, true},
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

func TestFetchBoundsPageSizeAndQueryWindow(t *testing.T) {
	var seen url.Values
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		seen = r.URL.Query()
		_, _ = w.Write([]byte(feedFixture(0)))
	}))
	defer server.Close()
	provider := New(Config{Enabled: true, BaseURL: server.URL})
	if _, err := provider.Fetch(context.Background(), discovery.TranslatedQuery{Provider: Key}, discovery.Cursor{}, 5000); err != nil {
		t.Fatal(err)
	}
	if seen.Get("max_results") != strconv.Itoa(maxPageSize) {
		t.Fatalf("max_results = %q", seen.Get("max_results"))
	}
	requests = 0
	batch, err := provider.Fetch(context.Background(), discovery.TranslatedQuery{Provider: Key}, discovery.Cursor{Offset: maxQueryResults}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if requests != 0 || batch.HasMore || len(batch.Records) != 0 {
		t.Fatalf("a cursor beyond the query window made a request: %+v", batch)
	}
}

func TestResolveByArxivID(t *testing.T) {
	var seen url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.URL.Query()
		_, _ = w.Write([]byte(feedFixture(1, entryFixture("2401.00001v3", "2024-01-02T00:00:00Z", "Resolved paper"))))
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	record, err := provider.Resolve(context.Background(), discovery.Identifier{ProviderID: "arXiv:2401.00001v3"})
	if err != nil {
		t.Fatal(err)
	}
	if seen.Get("id_list") != "2401.00001v3" || seen.Get("search_query") != "" {
		t.Fatalf("resolve params: %v", seen)
	}
	if record.ProviderID != "2401.00001" || record.Title != "Resolved paper" || record.Year == nil || *record.Year != 2024 {
		t.Fatalf("unexpected resolved record: %+v", record)
	}
	var failure *discovery.ProviderError
	if _, err := provider.Resolve(context.Background(), discovery.Identifier{DOI: "10.1000/ abc"}); !errors.As(err, &failure) || failure.Code != discovery.CodeBadRequest {
		t.Fatalf("DOI lookup mapped to %+v", err)
	}
	if _, err := provider.Resolve(context.Background(), discovery.Identifier{}); !errors.As(err, &failure) || failure.Code != discovery.CodeBadRequest {
		t.Fatalf("empty lookup mapped to %+v", err)
	}
}

func TestDescriptorDeclaresHonestCapabilities(t *testing.T) {
	descriptor := New(Config{}).Describe()
	if descriptor.Available || descriptor.DisabledReason == "" || descriptor.Credential != "not_required" {
		t.Fatalf("unexpected descriptor: %+v", descriptor)
	}
	if descriptor.Key != "arxiv" || descriptor.Label != "arXiv" {
		t.Fatalf("unexpected identity: %+v", descriptor)
	}
	caps := New(Config{Enabled: true}).Describe().Capabilities
	if !caps.Search || !caps.BooleanOperators || !caps.FieldedSearch || !caps.OpenAccessFilter {
		t.Fatalf("unexpected capabilities: %+v", caps)
	}
	if caps.YearRange || caps.LanguageFilter || caps.ResolveByDOI {
		t.Fatalf("capabilities overclaim provider filters: %+v", caps)
	}
	if caps.MaxPageSize != maxPageSize || caps.MaxRecords != discovery.GlobalCeiling {
		t.Fatalf("unexpected limits: %+v", caps)
	}
}

func paramsOf(translated discovery.TranslatedQuery) map[string]string {
	params := map[string]string{}
	for _, param := range translated.Params {
		params[param.Name] = param.Value
	}
	return params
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
