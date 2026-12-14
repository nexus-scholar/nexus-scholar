package biorxiv

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"app/internal/discovery"
)

func queryFixture() discovery.Query {
	from, to := 2018, 2024
	return discovery.Query{
		Concepts: []discovery.Concept{
			{Terms: []string{"weed segmentation", "crop mapping"}, Operator: "OR"},
			{Terms: []string{"uav"}, Operator: "AND"},
			{Terms: []string{"-military"}},
		},
		FromYear: &from, ToYear: &to, Languages: []string{"en"}, OpenAccess: true,
	}
}

const entryTemplate = `{"doi":%q,"title":%q,"authors":"Ada Rossi; Bo Chen","author_corresponding":"Ada Rossi","date":%q,"version":"2","type":"new results","license":"cc_by","category":"plant biology","abstract":%q,"published":"NA","server":"bioRxiv"}`

func entryFixture(doi, title, date, abstract string) string {
	return fmt.Sprintf(entryTemplate, doi, title, date, abstract)
}

func envelopeFixture(total int, cursor int, entries ...string) string {
	return fmt.Sprintf(`{"messages":[{"status":"ok","category":"all","interval":"2018-01-01:2024-12-31","cursor":%d,"count":%d,"total":"%d"}],"collection":[%s]}`,
		cursor, len(entries), total, strings.Join(entries, ","))
}

func TestTranslateRecordsLocalMatchingAndDateWindow(t *testing.T) {
	provider := New(Config{Enabled: true})
	translated, err := provider.Translate(queryFixture())
	if err != nil {
		t.Fatal(err)
	}
	params := paramsOf(translated)
	if params[paramFromDate] != "2018-01-01" || params[paramToDate] != "2024-12-31" {
		t.Fatalf("date window = %+v", params)
	}
	concepts := paramsList(translated, paramConcept)
	if len(concepts) != 2 || concepts[0] != "OR:weed segmentation|crop mapping" || concepts[1] != "AND:uav" {
		t.Fatalf("concept params = %v", concepts)
	}
	if excludes := paramsList(translated, paramExclude); len(excludes) != 1 || excludes[0] != "military" {
		t.Fatalf("exclude params = %v", excludes)
	}
	if translated.Query == "" || translated.Provider != Key {
		t.Fatalf("translation = %+v", translated)
	}
	for _, applied := range []string{"local_title_abstract_filter", "from_year", "to_year", "open_access"} {
		if !contains(translated.Applied, applied) {
			t.Fatalf("applied %q missing from %+v", applied, translated.Applied)
		}
	}
	for _, unapplied := range []string{"boolean_operators", "fielded_search", "languages"} {
		if !contains(translated.Unapplied, unapplied) {
			t.Fatalf("unapplied %q missing from %+v", unapplied, translated.Unapplied)
		}
	}
	for _, fragment := range []string{"matched locally", "no provider total", "open access", "language"} {
		if !hasNote(translated.Notes, fragment) {
			t.Fatalf("note %q missing from %+v", fragment, translated.Notes)
		}
	}
}

func TestTranslateMapsOpenYearBounds(t *testing.T) {
	provider := New(Config{Enabled: true})
	translated, err := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}})
	if err != nil {
		t.Fatal(err)
	}
	params := paramsOf(translated)
	if params[paramFromDate] != archiveStart || params[paramToDate] != archiveEnd {
		t.Fatalf("unbounded window = %+v", params)
	}
	if !hasNote(translated.Notes, "bounded number of pages") {
		t.Fatalf("unbounded scan was not disclosed: %+v", translated.Notes)
	}
	from := 2020
	translated, err = provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}, FromYear: &from})
	if err != nil {
		t.Fatal(err)
	}
	params = paramsOf(translated)
	if params[paramFromDate] != "2020-01-01" || params[paramToDate] != archiveEnd {
		t.Fatalf("one-sided window = %+v", params)
	}
	to := 2020
	translated, err = provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}, ToYear: &to})
	if err != nil {
		t.Fatal(err)
	}
	params = paramsOf(translated)
	if params[paramFromDate] != archiveStart || params[paramToDate] != "2020-12-31" {
		t.Fatalf("one-sided window = %+v", params)
	}
}

func TestTranslateRejectsQueriesWithoutPositiveTerms(t *testing.T) {
	provider := New(Config{Enabled: true})
	_, err := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"-military"}}}})
	var invalid *discovery.Invalid
	if !errors.As(err, &invalid) {
		t.Fatalf("an all-exclusion query mapped to %+v", err)
	}
}

func TestFetchSendsDateWindowAndCursorAndNormalizesRecords(t *testing.T) {
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = w.Write([]byte(envelopeFixture(500, 60,
			entryFixture("10.1101/2024.01.02.123456", "  Weed   segmentation from UAV imagery ", "2024-01-02", " Multispectral   mapping. "),
		)))
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, err := provider.Translate(queryFixture())
	if err != nil {
		t.Fatal(err)
	}
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{Offset: 60}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if path != "/details/biorxiv/2018-01-01/2024-12-31/60/json" {
		t.Fatalf("path = %q", path)
	}
	if batch.Total != nil {
		t.Fatalf("the window total was reported as a search total: %+v", batch)
	}
	if !batch.HasMore || batch.Next.Offset != 61 {
		t.Fatalf("unexpected paging: %+v", batch)
	}
	if len(batch.Records) != 1 {
		t.Fatalf("records = %d", len(batch.Records))
	}
	record := batch.Records[0]
	if record.Provider != Key || record.ProviderID != "10.1101/2024.01.02.123456" ||
		record.DOI != "10.1101/2024.01.02.123456" || record.Title != "Weed segmentation from UAV imagery" ||
		record.Abstract != "Multispectral mapping." || record.Year == nil || *record.Year != 2024 ||
		record.Venue != "bioRxiv plant biology" || record.Type != "preprint" || !record.OpenAccess ||
		len(record.Authors) != 2 || record.Authors[0] != "Ada Rossi" || record.Authors[1] != "Bo Chen" ||
		record.URL != "https://www.biorxiv.org/content/10.1101/2024.01.02.123456v2" {
		t.Fatalf("unexpected record: %+v", record)
	}
}

func TestFetchAppliesLocalAndOrNotMatching(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(envelopeFixture(4, 0,
			entryFixture("10.1/a", "Weed segmentation from UAV imagery", "2024-01-02", "multispectral"),
			entryFixture("10.1/b", "Crop mapping with drones", "2024-01-02", "no aerial vehicle acronym"),
			entryFixture("10.1/c", "UAV weed segmentation for military use", "2024-01-02", ""),
			entryFixture("10.1/d", "UAV crop mapping", "2024-01-02", ""),
		)))
	}))
	defer server.Close()

	from, to := 2018, 2024
	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, err := provider.Translate(discovery.Query{
		Concepts: []discovery.Concept{
			{Terms: []string{"WEED segmentation", "crop mapping"}, Operator: "OR"},
			{Terms: []string{"uav"}},
			{Terms: []string{"-military"}},
		},
		FromYear: &from, ToYear: &to,
	})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, record := range batch.Records {
		got = append(got, record.ProviderID)
	}
	want := []string{"10.1/a", "10.1/d"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("matched %v, want %v", got, want)
	}
	if batch.HasMore {
		t.Fatalf("the window ended but paging continued: %+v", batch)
	}
}

func TestFetchRequiresEveryTermOfAnAndConcept(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(envelopeFixture(3, 0,
			entryFixture("10.1/one", "Alpha only", "2024-01-02", ""),
			entryFixture("10.1/two", "Beta only", "2024-01-02", ""),
			entryFixture("10.1/both", "Alpha and beta", "2024-01-02", ""),
		)))
	}))
	defer server.Close()
	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, err := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"alpha", "beta"}, Operator: "AND"}}})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Records) != 1 || batch.Records[0].ProviderID != "10.1/both" {
		t.Fatalf("AND concept matched %+v", batch.Records)
	}
}

func TestFetchBoundsTheScanAndStaysHonest(t *testing.T) {
	requests := 0
	entries := make([]string, recordsPerPage)
	for index := range entries {
		entries[index] = entryFixture(fmt.Sprintf("10.1/background-%d", index), fmt.Sprintf("Unrelated background paper %d", index), "2024-01-02", "nothing relevant")
	}
	page := strings.Join(entries, ",")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = w.Write([]byte(fmt.Sprintf(`{"messages":[{"status":"ok","cursor":%d,"count":30,"total":"9000"}],"collection":[%s]}`, requests*recordsPerPage, page)))
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, err := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"rare term"}}}})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if requests != pageBudget {
		t.Fatalf("requests = %d, want the %d-page budget", requests, pageBudget)
	}
	if len(batch.Records) != 0 {
		t.Fatalf("background records survived the filter: %+v", batch.Records)
	}
	if !batch.HasMore {
		t.Fatalf("the scan claimed complete coverage after %d pages: %+v", pageBudget, batch)
	}
	if batch.Next.Offset != pageBudget*recordsPerPage {
		t.Fatalf("next cursor = %d", batch.Next.Offset)
	}
	if batch.Total != nil {
		t.Fatalf("the window total was reported as a search total: %+v", batch.Total)
	}
	if !hasWarning(batch.Warnings, "scanned 30 bioRxiv pages") || !hasWarning(batch.Warnings, "window count, not the number of query matches") {
		t.Fatalf("warnings = %+v", batch.Warnings)
	}
}

func TestFetchStopsAtTheWindowEnd(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = w.Write([]byte(envelopeFixture(2, 0,
			entryFixture("10.1/a", "Weed one", "2024-01-02", ""),
			entryFixture("10.1/b", "Weed two", "2024-01-02", ""),
		)))
	}))
	defer server.Close()
	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, err := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if requests != 1 || batch.HasMore || batch.Next.Offset != 2 || len(batch.Records) != 2 {
		t.Fatalf("unexpected window end: requests=%d batch=%+v", requests, batch)
	}
}

func TestFetchStopsOnAnEmptyPageAndWarnsWhenTotalDisagrees(t *testing.T) {
	pages := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		pages++
		if pages == 1 {
			_, _ = w.Write([]byte(envelopeFixture(100, 0,
				entryFixture("10.1/a", "Weed", "2024-01-02", ""),
			)))
			return
		}
		_, _ = w.Write([]byte(`{"messages":[{"status":"ok","cursor":1,"count":0,"total":"100"}],"collection":null}`))
	}))
	defer server.Close()
	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, err := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Records) != 1 || !batch.HasMore || batch.Next.Offset != 1 {
		t.Fatalf("unexpected batch: %+v", batch)
	}
	if !hasWarning(batch.Warnings, "returned 1 records at cursor 0") || !hasWarning(batch.Warnings, "empty page at cursor 1") {
		t.Fatalf("warnings = %+v", batch.Warnings)
	}
}

func TestFetchTreatsAShortPageAsTheEndWithoutATotal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"messages":[{"status":"ok","cursor":0,"count":1}],"collection":[` +
			entryFixture("10.1/a", "Weed", "2024-01-02", "") + `]}`))
	}))
	defer server.Close()
	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, _ := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}})
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if batch.HasMore || len(batch.Records) != 1 {
		t.Fatalf("short page = %+v", batch)
	}
}

func TestFetchDoesNotScanAWindowBeforeTheArchive(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
	}))
	defer server.Close()
	provider := New(Config{Enabled: true, BaseURL: server.URL})
	to := 2010
	translated, err := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}, ToYear: &to})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if requests != 0 || batch.HasMore || len(batch.Records) != 0 || !hasWarning(batch.Warnings, "before bioRxiv's archive") {
		t.Fatalf("requests=%d batch=%+v", requests, batch)
	}
}

func TestFetchRejectsMalformedEnvelopes(t *testing.T) {
	for _, fixture := range []string{
		`not json`,
		`{"collection":[]}`,
		`{"messages":[],"collection":[]}`,
		`{"messages":[{"status":"ok","total":"many"}],"collection":[]}`,
		`{"messages":[{"status":"ok","total":"-5"}],"collection":[]}`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(fixture))
		}))
		provider := New(Config{Enabled: true, BaseURL: server.URL})
		translated, _ := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}})
		_, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
		var failure *discovery.ProviderError
		if !errors.As(err, &failure) || failure.Code != discovery.CodeInvalidResponse {
			t.Fatalf("fixture %q mapped to %+v", fixture, err)
		}
		server.Close()
	}
}

func TestFetchMapsProviderErrorStatuses(t *testing.T) {
	for _, tc := range []struct {
		status    string
		code      string
		retryable bool
	}{
		{"error", discovery.CodeBadRequest, false},
		{"rate limit exceeded", discovery.CodeRateLimited, true},
		{"maintenance", discovery.CodeTemporary, true},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(fmt.Sprintf(`{"messages":[{"status":%q}],"collection":[]}`, tc.status)))
		}))
		provider := New(Config{Enabled: true, BaseURL: server.URL})
		translated, _ := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}})
		_, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
		var failure *discovery.ProviderError
		if !errors.As(err, &failure) || failure.Code != tc.code || failure.Retryable != tc.retryable {
			t.Fatalf("status %q mapped to %+v", tc.status, err)
		}
		server.Close()
	}
}

func TestFetchRejectsAMalformedStoredPlan(t *testing.T) {
	provider := New(Config{Enabled: true})
	for _, translated := range []discovery.TranslatedQuery{
		{Provider: Key},
		{Provider: Key, Params: []discovery.Param{{Name: paramFromDate, Value: "2018-01-01"}, {Name: paramToDate, Value: "2024-12-31"}}},
		{Provider: Key, Params: []discovery.Param{
			{Name: paramConcept, Value: "XOR:weed"},
			{Name: paramFromDate, Value: "2018-01-01"}, {Name: paramToDate, Value: "2024-12-31"},
		}},
		{Provider: Key, Params: []discovery.Param{
			{Name: paramConcept, Value: "OR:weed"}, {Name: paramFromDate, Value: "tomorrow"}, {Name: paramToDate, Value: "2024-12-31"},
		}},
	} {
		_, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
		var failure *discovery.ProviderError
		if !errors.As(err, &failure) || failure.Code != discovery.CodeInvalidResponse {
			t.Fatalf("stored plan %+v mapped to %+v", translated, err)
		}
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
		{http.StatusNotFound, discovery.CodeNotFound, false},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
		}))
		provider := New(Config{Enabled: true, BaseURL: server.URL})
		translated, _ := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}})
		_, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
		var failure *discovery.ProviderError
		if !errors.As(err, &failure) || failure.Code != tc.code || failure.Retryable != tc.retryable {
			t.Fatalf("status %d mapped to %+v", tc.status, err)
		}
		server.Close()
	}
}

func TestResolveByDOI(t *testing.T) {
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = w.Write([]byte(`{"messages":[{"status":"ok","count":2,"total":"2"}],"collection":[` +
			entryFixture("10.1101/2023.12.31.573551", "First version", "2023-12-31", "") + `,` +
			strings.Replace(entryFixture("10.1101/2023.12.31.573551", "Latest version", "2024-01-02", ""), `"version":"2"`, `"version":"3"`, 1) + `]}`))
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	record, err := provider.Resolve(context.Background(), discovery.Identifier{DOI: "https://doi.org/10.1101/2023.12.31.573551"})
	if err != nil {
		t.Fatal(err)
	}
	if path != "/details/biorxiv/10.1101/2023.12.31.573551/na/json" {
		t.Fatalf("path = %q", path)
	}
	if record.Title != "Latest version" || record.URL != "https://www.biorxiv.org/content/10.1101/2023.12.31.573551v3" ||
		record.ProviderID != "10.1101/2023.12.31.573551" || record.DOI != "10.1101/2023.12.31.573551" {
		t.Fatalf("resolved record = %+v", record)
	}
	record, err = provider.Resolve(context.Background(), discovery.Identifier{ProviderID: "https://www.biorxiv.org/content/10.1101/2023.12.31.573551v2"})
	if err != nil || record.Title != "Latest version" {
		t.Fatalf("provider-id resolve = %+v %v", record, err)
	}

	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"messages":[{"status":"ok","count":0,"total":"0"}],"collection":null}`))
	}))
	defer empty.Close()
	provider = New(Config{Enabled: true, BaseURL: empty.URL})
	var failure *discovery.ProviderError
	if _, err := provider.Resolve(context.Background(), discovery.Identifier{DOI: "10.1101/missing"}); !errors.As(err, &failure) || failure.Code != discovery.CodeNotFound {
		t.Fatalf("missing DOI mapped to %+v", err)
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
	if descriptor.Key != "biorxiv" || descriptor.Label != "bioRxiv" || !descriptor.OptIn {
		t.Fatalf("unexpected identity: %+v", descriptor)
	}
	caps := New(Config{Enabled: true}).Describe().Capabilities
	if !caps.Search || !caps.YearRange || !caps.OpenAccessFilter || !caps.CursorPaging || !caps.ResolveByDOI {
		t.Fatalf("declared capabilities are incomplete: %+v", caps)
	}
	if caps.BooleanOperators || caps.FieldedSearch || caps.LanguageFilter {
		t.Fatalf("capabilities overclaim the provider's index: %+v", caps)
	}
	if caps.MaxPageSize != maxRecords || caps.MaxRecords != maxRecords {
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

func paramsList(translated discovery.TranslatedQuery, name string) []string {
	values := []string{}
	for _, param := range translated.Params {
		if param.Name == name {
			values = append(values, param.Value)
		}
	}
	return values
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

func hasWarning(warnings []string, fragment string) bool {
	return hasNote(warnings, fragment)
}
