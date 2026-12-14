package pubmed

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
  "header": {"type": "esearch", "version": "0.3"},
  "esearchresult": {
    "count": "42",
    "retmax": "2",
    "retstart": "0",
    "idlist": ["111", "222"],
    "querytranslation": "\"weed\"[Title/Abstract] AND 2018:2024[dp]",
    "errorlist": {"phrasesnotfound": [], "fieldsnotfound": []}
  }
}`

const detailsFixture = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE PubmedArticleSet PUBLIC "-//NLM//DTD PubMedArticle, 1st January 2025//EN" "https://dtd.nlm.nih.gov/ncbi/pubmed/out/pubmed_250101.dtd">
<PubmedArticleSet>
  <PubmedArticle>
    <MedlineCitation Status="MEDLINE" Owner="NLM">
      <PMID Version="1">111</PMID>
      <Article PubModel="Print">
        <Journal>
          <JournalIssue CitedMedium="Print">
            <PubDate><Year>2023</Year><Month>Mar</Month><Day>15</Day></PubDate>
          </JournalIssue>
          <Title>Journal of Weed Science</Title>
          <ISOAbbreviation>J Weed Sci</ISOAbbreviation>
        </Journal>
        <ArticleTitle>Multispectral <i>weed</i> segmentation</ArticleTitle>
        <Abstract>
          <AbstractText Label="BACKGROUND">Weeds are <b>hard</b> to segment.</AbstractText>
          <AbstractText Label="RESULTS">UAV imagery improved accuracy.</AbstractText>
          <CopyrightInformation>© 2023 Example Press.</CopyrightInformation>
        </Abstract>
        <AuthorList CompleteYN="Y">
          <Author ValidYN="Y"><LastName>Rossi</LastName><ForeName>Ada</ForeName><Initials>A</Initials></Author>
          <Author ValidYN="Y"><LastName>Chen</LastName><Initials>B</Initials></Author>
          <Author ValidYN="Y"><CollectiveName>Weed Consortium</CollectiveName></Author>
        </AuthorList>
        <Language>eng</Language>
        <PublicationTypeList>
          <PublicationType>Journal Article</PublicationType>
        </PublicationTypeList>
        <ELocationID EIdType="doi" ValidYN="Y">10.1000/FALLBACK</ELocationID>
      </Article>
      <MedlineJournalInfo><MedlineTA>J Weed Sci</MedlineTA></MedlineJournalInfo>
    </MedlineCitation>
    <PubmedData>
      <ArticleIdList>
        <ArticleId IdType="pubmed">111</ArticleId>
        <ArticleId IdType="doi">10.1000/ABC</ArticleId>
      </ArticleIdList>
    </PubmedData>
  </PubmedArticle>
  <PubmedArticle>
    <MedlineCitation Status="MEDLINE" Owner="NLM">
      <PMID Version="1">222</PMID>
      <Article PubModel="Print">
        <Journal>
          <JournalIssue CitedMedium="Print">
            <PubDate><MedlineDate>2019 Jan-Feb</MedlineDate></PubDate>
          </JournalIssue>
          <Title>Old Journal</Title>
        </Journal>
        <ArticleTitle>Old style record</ArticleTitle>
        <AuthorList CompleteYN="Y">
          <Author ValidYN="Y"><LastName>Solo</LastName><ForeName>Sam</ForeName></Author>
        </AuthorList>
        <PublicationTypeList><PublicationType>Review</PublicationType></PublicationTypeList>
        <ELocationID EIdType="doi" ValidYN="Y">10.2000/OLD</ELocationID>
      </Article>
    </MedlineCitation>
    <PubmedData>
      <ArticleIdList><ArticleId IdType="pubmed">222</ArticleId></ArticleIdList>
    </PubmedData>
  </PubmedArticle>
</PubmedArticleSet>`

const bookFixture = `<PubmedArticleSet>
  <PubmedBookArticle>
    <BookDocument>
      <PMID Version="1">333</PMID>
      <Book>
        <Publisher>Example Press</Publisher>
        <BookTitle>Handbook of Weeds</BookTitle>
        <PubDate><Year>2015</Year></PubDate>
      </Book>
      <ArticleTitle>Weed identification</ArticleTitle>
      <Abstract><AbstractText>Book chapter abstract.</AbstractText></Abstract>
      <AuthorList><Author><LastName>Lee</LastName><ForeName>Min</ForeName></Author></AuthorList>
      <PublicationType>Book Chapter</PublicationType>
    </BookDocument>
    <PubmedBookData>
      <ArticleIdList>
        <ArticleId IdType="pubmed">333</ArticleId>
        <ArticleId IdType="doi">10.3000/BOOK</ArticleId>
      </ArticleIdList>
    </PubmedBookData>
  </PubmedBookArticle>
</PubmedArticleSet>`

const partialDetailsFixture = `<PubmedArticleSet>
  <PubmedArticle>
    <MedlineCitation><PMID>111</PMID><Article><ArticleTitle>Only record</ArticleTitle></Article></MedlineCitation>
  </PubmedArticle>
  <DeleteCitation><PMID>222</PMID></DeleteCitation>
</PubmedArticleSet>`

func TestTranslateScopesTermsAndDisclosesFilters(t *testing.T) {
	provider := New(Config{Enabled: true})
	translated, err := provider.Translate(queryFixture())
	if err != nil {
		t.Fatal(err)
	}
	want := `(("weed segmentation"[tiab] OR "weed mapping"[tiab]) AND uav[tiab]) AND 2018:2024[dp]`
	if translated.Query != want {
		t.Fatalf("executed query = %q, want %q", translated.Query, want)
	}
	for _, applied := range []string{"boolean_operators", "fielded_search", "title_and_abstract_search", "from_year", "to_year"} {
		if !contains(translated.Applied, applied) {
			t.Fatalf("applied %q missing from %+v", applied, translated.Applied)
		}
	}
	for _, unapplied := range []string{"languages", "open_access"} {
		if !contains(translated.Unapplied, unapplied) {
			t.Fatalf("unapplied %q missing from %+v", unapplied, translated.Unapplied)
		}
	}
	for _, fragment := range []string{"[tiab]", "publication-date", "retstart", "language", "open-access"} {
		if !hasNote(translated.Notes, fragment) {
			t.Fatalf("expected a %q note: %+v", fragment, translated.Notes)
		}
	}
	params := paramsOf(translated)
	if len(params) != 1 || params["term"] != want {
		t.Fatalf("unexpected params: %+v", params)
	}
}

func TestTranslateQuotesPhrasesAndReportsReinterpretation(t *testing.T) {
	provider := New(Config{Enabled: true})
	translated, err := provider.Translate(discovery.Query{Concepts: []discovery.Concept{
		{Terms: []string{"the", "AND", "cancer[ti]", "intensive care"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := `(the[tiab] OR "AND"[tiab] OR cancer[tiab] OR "intensive care"[tiab])`
	if translated.Query != want {
		t.Fatalf("executed query = %q, want %q", translated.Query, want)
	}
	for _, fragment := range []string{"stop words", "field-tag", "quoted phrases"} {
		if !hasNote(translated.Notes, fragment) {
			t.Fatalf("expected a %q note: %+v", fragment, translated.Notes)
		}
	}
	if hasNote(translated.Notes, "AND") && hasNote(translated.Notes, "stop words in: AND") {
		t.Fatalf("a quoted boolean word was reported as a bare stop word: %+v", translated.Notes)
	}
}

func TestTranslateExcludesNegatedTerms(t *testing.T) {
	provider := New(Config{Enabled: true})
	translated, err := provider.Translate(discovery.Query{Concepts: []discovery.Concept{
		{Terms: []string{"drones"}},
		{Terms: []string{"-military", "-surveillance"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := `drones[tiab] NOT (military[tiab] OR surveillance[tiab])`
	if translated.Query != want {
		t.Fatalf("executed query = %q, want %q", translated.Query, want)
	}
	if !hasNote(translated.Notes, "NOT") {
		t.Fatalf("expected a negation note: %+v", translated.Notes)
	}
	_, err = provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"-military"}}}})
	var invalid *discovery.Invalid
	if !errors.As(err, &invalid) {
		t.Fatalf("an all-exclusion query mapped to %+v", err)
	}
}

func TestTranslateYearRangeSyntax(t *testing.T) {
	provider := New(Config{Enabled: true})
	from, to := 2018, 2024
	for _, tc := range []struct {
		from, to *int
		want     string
	}{
		{&from, nil, `) AND 2018:3000[dp]`},
		{nil, &to, `) AND 1000:2024[dp]`},
		{&from, &to, `) AND 2018:2024[dp]`},
	} {
		translated, err := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}, FromYear: tc.from, ToYear: tc.to})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(translated.Query, tc.want) {
			t.Fatalf("query %q does not end with %q", translated.Query, tc.want)
		}
	}
}

func TestFetchSendsBothCallsAndNormalizesRecords(t *testing.T) {
	var searchSeen, fetchSeen url.Values
	accept := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/esearch.fcgi":
			searchSeen = r.URL.Query()
			_, _ = w.Write([]byte(searchFixture))
		case "/efetch.fcgi":
			fetchSeen = r.URL.Query()
			accept = r.Header.Get("Accept")
			_, _ = w.Write([]byte(detailsFixture))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL, ContactEmail: func() string { return "lab@example.org" }})
	translated, err := provider.Translate(queryFixture())
	if err != nil {
		t.Fatal(err)
	}
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{Offset: 20}, 50)
	if err != nil {
		t.Fatal(err)
	}
	if searchSeen.Get("db") != "pubmed" || searchSeen.Get("term") != translated.Query ||
		searchSeen.Get("retstart") != "20" || searchSeen.Get("retmax") != "50" || searchSeen.Get("retmode") != "json" ||
		searchSeen.Get("tool") != "NexusScholar" || searchSeen.Get("email") != "lab@example.org" {
		t.Fatalf("unexpected search params: %v", searchSeen)
	}
	if fetchSeen.Get("db") != "pubmed" || fetchSeen.Get("id") != "111,222" || fetchSeen.Get("retmode") != "xml" ||
		fetchSeen.Get("tool") != "NexusScholar" || fetchSeen.Get("email") != "lab@example.org" {
		t.Fatalf("unexpected details params: %v", fetchSeen)
	}
	if accept != "application/xml" {
		t.Fatalf("details accept = %q", accept)
	}
	if batch.Total == nil || *batch.Total != 42 || !batch.HasMore || batch.Next.Offset != 22 {
		t.Fatalf("unexpected batch envelope: %+v", batch)
	}
	if len(batch.Records) != 2 {
		t.Fatalf("records = %d", len(batch.Records))
	}
	first := batch.Records[0]
	if first.Provider != Key || first.ProviderID != "111" || first.DOI != "10.1000/abc" ||
		first.Title != "Multispectral weed segmentation" || first.Year == nil || *first.Year != 2023 ||
		first.Abstract != "BACKGROUND: Weeds are hard to segment. RESULTS: UAV imagery improved accuracy." ||
		first.Venue != "Journal of Weed Science" || first.Type != "Journal Article" || first.OpenAccess ||
		len(first.Authors) != 3 || first.Authors[0] != "Ada Rossi" || first.Authors[1] != "B Chen" || first.Authors[2] != "Weed Consortium" ||
		first.URL != "https://pubmed.ncbi.nlm.nih.gov/111/" {
		t.Fatalf("unexpected record: %+v", first)
	}
	second := batch.Records[1]
	if second.ProviderID != "222" || second.DOI != "10.2000/old" || second.Year == nil || *second.Year != 2019 ||
		second.Venue != "Old Journal" || second.Abstract != "" || second.Type != "Review" ||
		len(second.Authors) != 1 || second.Authors[0] != "Sam Solo" {
		t.Fatalf("unexpected record: %+v", second)
	}
}

func TestFetchPagesByRetstartOffset(t *testing.T) {
	starts := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/esearch.fcgi":
			starts = append(starts, r.URL.Query().Get("retstart"))
			_, _ = w.Write([]byte(searchFixture))
		case "/efetch.fcgi":
			_, _ = w.Write([]byte(detailsFixture))
		}
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, _ := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}})
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !batch.HasMore || batch.Next.Offset != 2 {
		t.Fatalf("first page: %+v", batch)
	}
	batch, err = provider.Fetch(context.Background(), translated, discovery.Cursor{Offset: 40}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if batch.HasMore || batch.Next.Offset != 42 {
		t.Fatalf("last page: %+v", batch)
	}
	if len(starts) != 2 || starts[0] != "0" || starts[1] != "40" {
		t.Fatalf("retstart values = %v", starts)
	}
}

func TestFetchStopsAtTheProviderWindow(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, _ := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}})
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{Offset: maxRecords}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if requests != 0 {
		t.Fatalf("a cursor past the window made %d requests", requests)
	}
	if batch.HasMore || len(batch.Records) != 0 || !hasNote(batch.Warnings, "provider cap") {
		t.Fatalf("unexpected batch: %+v", batch)
	}
}

func TestFetchMapsProviderErrorBodies(t *testing.T) {
	for _, tc := range []struct {
		name      string
		search    string
		details   string
		code      string
		retryable bool
	}{
		{"invalid db", `{"esearchresult":{"ERROR":"Invalid db name specified: pubmedd"}}`, "", discovery.CodeBadRequest, false},
		{"temporary", `{"esearchresult":{"ERROR":"Search Backend failed: Search is temporarily unavailable. Please try again later."}}`, "", discovery.CodeTemporary, true},
		{"rate", `{"esearchresult":{"ERROR":"API rate limit exceeded"}}`, "", discovery.CodeRateLimited, true},
		{"top level", `{"error":"Too many UIDs in request. Maximum number of UIDs is 500 for JSON format output."}`, "", discovery.CodeBadRequest, false},
		{"details error", searchFixture, `<?xml version="1.0"?><eFetchResult><ERROR>Invalid uid</ERROR></eFetchResult>`, discovery.CodeBadRequest, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/esearch.fcgi":
					_, _ = w.Write([]byte(tc.search))
				case "/efetch.fcgi":
					_, _ = w.Write([]byte(tc.details))
				}
			}))
			defer server.Close()
			provider := New(Config{Enabled: true, BaseURL: server.URL})
			translated, _ := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}})
			_, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
			var failure *discovery.ProviderError
			if !errors.As(err, &failure) || failure.Code != tc.code || failure.Retryable != tc.retryable {
				t.Fatalf("mapped to %+v", err)
			}
		})
	}
}

func TestFetchMapsHTTPFailures(t *testing.T) {
	for _, tc := range []struct {
		status    int
		code      string
		retryable bool
	}{
		{http.StatusUnauthorized, discovery.CodeAuth, false},
		{http.StatusTooManyRequests, discovery.CodeRateLimited, true},
		{http.StatusBadGateway, discovery.CodeTemporary, true},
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

func TestFetchRejectsMalformedEnvelopes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		search  string
		details string
	}{
		{"search not json", `not json`, ""},
		{"search without count", `{"esearchresult":{"idlist":[]}}`, ""},
		{"search count not numeric", `{"esearchresult":{"count":"n/a","idlist":[]}}`, ""},
		{"details not xml", searchFixture, `not xml`},
		{"details without articles", searchFixture, `<PubmedArticleSet></PubmedArticleSet>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/esearch.fcgi":
					_, _ = w.Write([]byte(tc.search))
				case "/efetch.fcgi":
					_, _ = w.Write([]byte(tc.details))
				}
			}))
			defer server.Close()
			provider := New(Config{Enabled: true, BaseURL: server.URL})
			translated, _ := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}})
			_, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
			var failure *discovery.ProviderError
			if !errors.As(err, &failure) || failure.Code != discovery.CodeInvalidResponse {
				t.Fatalf("mapped to %+v", err)
			}
		})
	}
}

func TestFetchSurfacesSearchWarnings(t *testing.T) {
	search := `{"esearchresult":{"count":"0","idlist":[],
		"warninglist":{"quotedphraseerror":["weed segmentation"],"stopwordsignored":["the"]},
		"errorlist":{"phrasesnotfound":["zzz"]}}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(search))
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, _ := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}})
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{"quotedphraseerror", "stopwordsignored", "phrasesnotfound"} {
		if !hasNote(batch.Warnings, fragment) {
			t.Fatalf("warning %q missing from %+v", fragment, batch.Warnings)
		}
	}
}

func TestFetchWarnsWhenDetailsAreMissing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/esearch.fcgi":
			_, _ = w.Write([]byte(`{"esearchresult":{"count":"10","idlist":["111","222"]}}`))
		case "/efetch.fcgi":
			_, _ = w.Write([]byte(partialDetailsFixture))
		}
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, _ := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}})
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Records) != 1 || batch.Records[0].ProviderID != "111" {
		t.Fatalf("unexpected records: %+v", batch.Records)
	}
	if !batch.HasMore || batch.Next.Offset != 2 {
		t.Fatalf("consumed identifiers were not advanced: %+v", batch)
	}
	if !hasNote(batch.Warnings, "1 of 2") || !hasNote(batch.Warnings, "deleted") {
		t.Fatalf("missing details were not reported: %+v", batch.Warnings)
	}
}

func TestFetchNormalizesBookArticles(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/esearch.fcgi":
			_, _ = w.Write([]byte(`{"esearchresult":{"count":"1","idlist":["333"]}}`))
		case "/efetch.fcgi":
			_, _ = w.Write([]byte(bookFixture))
		}
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	translated, _ := provider.Translate(discovery.Query{Concepts: []discovery.Concept{{Terms: []string{"weed"}}}})
	batch, err := provider.Fetch(context.Background(), translated, discovery.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Records) != 1 {
		t.Fatalf("records = %d", len(batch.Records))
	}
	record := batch.Records[0]
	if record.ProviderID != "333" || record.DOI != "10.3000/book" || record.Title != "Weed identification" ||
		record.Abstract != "Book chapter abstract." || record.Venue != "Handbook of Weeds" ||
		record.Year == nil || *record.Year != 2015 || record.Type != "Book Chapter" ||
		len(record.Authors) != 1 || record.Authors[0] != "Min Lee" {
		t.Fatalf("unexpected book record: %+v", record)
	}
}

func TestResolveByDOIAndPMID(t *testing.T) {
	var searchSeen, fetchSeen url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/esearch.fcgi":
			searchSeen = r.URL.Query()
			_, _ = w.Write([]byte(`{"esearchresult":{"count":"1","idlist":["111"]}}`))
		case "/efetch.fcgi":
			fetchSeen = r.URL.Query()
			if fetchSeen.Get("id") == "111" {
				_, _ = w.Write([]byte(detailsFixture))
				return
			}
			_, _ = w.Write([]byte(`<PubmedArticleSet><PubmedArticle><MedlineCitation><PMID>222</PMID><Article><ArticleTitle>Resolved by PMID</ArticleTitle></Article></MedlineCitation></PubmedArticle></PubmedArticleSet>`))
		}
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	record, err := provider.Resolve(context.Background(), discovery.Identifier{DOI: "https://doi.org/10.1000/ABC"})
	if err != nil {
		t.Fatal(err)
	}
	if searchSeen.Get("term") != `"10.1000/abc"[doi]` || searchSeen.Get("retmax") != "5" {
		t.Fatalf("unexpected DOI search params: %v", searchSeen)
	}
	if fetchSeen.Get("id") != "111" {
		t.Fatalf("unexpected DOI details params: %v", fetchSeen)
	}
	if record.ProviderID != "111" || record.DOI != "10.1000/abc" || record.Title != "Multispectral weed segmentation" {
		t.Fatalf("unexpected resolved record: %+v", record)
	}

	searchSeen, fetchSeen = nil, nil
	record, err = provider.Resolve(context.Background(), discovery.Identifier{ProviderID: "PMID:222"})
	if err != nil {
		t.Fatal(err)
	}
	if searchSeen != nil {
		t.Fatalf("a PMID lookup searched first: %v", searchSeen)
	}
	if fetchSeen.Get("id") != "222" {
		t.Fatalf("unexpected PMID details params: %v", fetchSeen)
	}
	if record.ProviderID != "222" {
		t.Fatalf("unexpected resolved record: %+v", record)
	}
}

func TestResolveReportsMissingRecordsAndInvalidIdentifiers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/esearch.fcgi" {
			_, _ = w.Write([]byte(`{"esearchresult":{"count":"0","idlist":[]}}`))
			return
		}
		_, _ = w.Write([]byte(`<PubmedArticleSet></PubmedArticleSet>`))
	}))
	defer server.Close()

	provider := New(Config{Enabled: true, BaseURL: server.URL})
	var failure *discovery.ProviderError
	if _, err := provider.Resolve(context.Background(), discovery.Identifier{DOI: "10.1/missing"}); !errors.As(err, &failure) || failure.Code != discovery.CodeNotFound {
		t.Fatalf("missing DOI mapped to %+v", err)
	}
	if _, err := provider.Resolve(context.Background(), discovery.Identifier{ProviderID: "999"}); !errors.As(err, &failure) || failure.Code != discovery.CodeNotFound {
		t.Fatalf("missing PMID mapped to %+v", err)
	}
	if _, err := provider.Resolve(context.Background(), discovery.Identifier{}); !errors.As(err, &failure) || failure.Code != discovery.CodeBadRequest {
		t.Fatalf("empty identifier mapped to %+v", err)
	}
	if _, err := provider.Resolve(context.Background(), discovery.Identifier{ProviderID: "not-a-pmid"}); !errors.As(err, &failure) || failure.Code != discovery.CodeBadRequest {
		t.Fatalf("non-numeric PMID mapped to %+v", err)
	}
}

func TestDescriptorDeclaresHonestCapabilities(t *testing.T) {
	descriptor := New(Config{}).Describe()
	if descriptor.Available || descriptor.DisabledReason == "" || descriptor.Credential != "not_required" {
		t.Fatalf("unexpected descriptor: %+v", descriptor)
	}
	if descriptor.Key != "pubmed" || descriptor.Label != "PubMed" {
		t.Fatalf("unexpected identity: %+v", descriptor)
	}
	caps := New(Config{Enabled: true}).Describe().Capabilities
	if !caps.Search || !caps.BooleanOperators || !caps.FieldedSearch || !caps.YearRange || !caps.CursorPaging || !caps.ResolveByDOI {
		t.Fatalf("unexpected capabilities: %+v", caps)
	}
	if caps.LanguageFilter || caps.OpenAccessFilter {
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
