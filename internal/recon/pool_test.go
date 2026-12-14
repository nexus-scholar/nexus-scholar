package recon

import (
	"testing"

	"app/internal/discovery"
)

func testRecord(doi, title, abstract string) discovery.Record {
	return discovery.Record{
		Provider: "openalex", ProviderID: "W" + doi, DOI: doi,
		Title: title, Abstract: abstract, Authors: []string{},
	}
}

func testPool(records ...discovery.Record) Pool {
	return NewPool(Scope{Topic: "test topic", LineageID: "lin_test"}, records)
}

func TestPoolCanonicalJSONAndFingerprint(t *testing.T) {
	year := 2022
	yearMin, yearMax := 2000, 2026
	pool := NewPool(
		Scope{Topic: "grape disease detection", YearMin: &yearMin, YearMax: &yearMax, Languages: []string{"en"}, LineageID: "lin_recon_test"},
		[]discovery.Record{{
			Provider: "openalex", ProviderID: "W1", Title: "Grape disease detection",
			DOI: "10.1000/a", Year: &year, Authors: []string{"Ada Lovelace"},
			Abstract: "We detect disease.", OpenAccess: true,
		}},
	)
	const wantJSON = `{"languages":["en"],"lineage_id":"lin_recon_test","records":[{"abstract":"We detect disease.","authors":["Ada Lovelace"],"doi":"10.1000/a","open_access":true,"provider":"openalex","provider_id":"W1","title":"Grape disease detection","year":2022}],"topic":"grape disease detection","year_max":2026,"year_min":2000}`
	canonical, err := pool.CanonicalJSON()
	if err != nil {
		t.Fatalf("CanonicalJSON: %v", err)
	}
	if string(canonical) != wantJSON {
		t.Fatalf("pool JSON mismatch\n got: %s\nwant: %s", canonical, wantJSON)
	}
	fingerprint, err := pool.Fingerprint()
	if err != nil {
		t.Fatalf("Fingerprint: %v", err)
	}
	const wantFingerprint = "sha256:77313abafe47a22b4b4019823beb46936bf97b3e74e07b19f785dfefcec9599c"
	if fingerprint != wantFingerprint {
		t.Fatalf("fingerprint = %s, want %s", fingerprint, wantFingerprint)
	}
}

func TestPoolFingerprintIsStableAndOrderSensitive(t *testing.T) {
	first := testPool(testRecord("10.1/a", "A", ""), testRecord("10.1/b", "B", ""))
	same := testPool(testRecord("10.1/a", "A", ""), testRecord("10.1/b", "B", ""))
	reordered := testPool(testRecord("10.1/b", "B", ""), testRecord("10.1/a", "A", ""))

	firstFingerprint, err := first.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	sameFingerprint, err := same.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	reorderedFingerprint, err := reordered.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	if firstFingerprint != sameFingerprint {
		t.Fatalf("equal pools have different fingerprints: %s != %s", firstFingerprint, sameFingerprint)
	}
	if firstFingerprint == reorderedFingerprint {
		t.Fatal("record order is part of the pool and must change the fingerprint")
	}
	if len(firstFingerprint) != len("sha256:")+64 {
		t.Fatalf("unexpected fingerprint format: %s", firstFingerprint)
	}
}

func TestPoolSubsetPreservesOrder(t *testing.T) {
	pool := testPool(
		testRecord("10.1/a", "A", ""),
		testRecord("10.1/b", "B", ""),
		testRecord("10.1/c", "C", ""),
	)
	subset := pool.Subset(func(record discovery.Record) bool { return record.DOI != "10.1/b" })
	got := subset.Records()
	if len(got) != 2 || got[0].DOI != "10.1/a" || got[1].DOI != "10.1/c" {
		t.Fatalf("subset order = %v, want [10.1/a 10.1/c]", doisOf(got))
	}
	if pool.Len() != 3 {
		t.Fatalf("subset mutated the original pool: len = %d", pool.Len())
	}
	all := pool.Subset(nil)
	if len(all.Records()) != 3 {
		t.Fatalf("nil keep should keep every record, got %d", len(all.Records()))
	}
}

func TestPoolIsFrozen(t *testing.T) {
	year := 2022
	records := []discovery.Record{{
		DOI: "10.1/a", Title: "A", Year: &year, Authors: []string{"Ada"},
	}}
	pool := NewPool(Scope{Topic: "t", Languages: []string{"en"}}, records)

	records[0].Title = "mutated"
	records[0].Authors[0] = "mutated"
	*records[0].Year = 1999
	scope := pool.Scope()
	scope.Languages[0] = "fr"

	got := pool.Records()[0]
	if got.Title != "A" || got.Authors[0] != "Ada" || *got.Year != 2022 {
		t.Fatalf("pool changed through its input: %+v", got)
	}
	if pool.Scope().Languages[0] != "en" {
		t.Fatal("pool scope changed through the returned copy")
	}

	exposed := pool.Records()
	exposed[0].Title = "mutated again"
	if pool.Records()[0].Title != "A" {
		t.Fatal("pool changed through Records()")
	}

	pool.Subset(func(record discovery.Record) bool {
		record.Title = "mutated by keep"
		record.Authors[0] = "mutated by keep"
		return true
	})
	if got := pool.Records()[0]; got.Title != "A" || got.Authors[0] != "Ada" {
		t.Fatalf("pool changed through the Subset callback: %+v", got)
	}
}

func doisOf(records []discovery.Record) []string {
	dois := make([]string, len(records))
	for i, record := range records {
		dois[i] = record.DOI
	}
	return dois
}
