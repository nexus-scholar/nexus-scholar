package corpus

import (
	"errors"
	"testing"
)

func TestParseRISFixtureDiagnosticsAndFields(t *testing.T) {
	content := "Exported from IEEE Xplore on 2026-11-10\n" +
		"TY  - CONF\nAU  - Rossi, M.\nTI  - Deep Learning Weed Detection\nPY  - 2024\nDO  - 10.1000/M5C-1\nER  - \n" +
		"TY  - JOUR\nAU  - Okafor, N.\nTI  - Field notes\nPY  - in press\nER  - \n"
	parsed, err := Parse("ieee.ris", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Records) != 2 {
		t.Fatalf("records: %+v", parsed.Records)
	}
	if len(parsed.Diagnostics) != 2 || parsed.Diagnostics[0].Code != DiagBadTag || parsed.Diagnostics[0].Line != 1 ||
		parsed.Diagnostics[1].Code != DiagBadYear || parsed.Diagnostics[1].Line != 11 {
		t.Fatalf("diagnostics: %+v", parsed.Diagnostics)
	}
	if parsed.Records[1].Year != nil {
		t.Fatalf("bad-year record must keep a null year: %+v", parsed.Records[1])
	}
	if parsed.Records[0].DOIOriginal == nil || *parsed.Records[0].DOIOriginal != "10.1000/M5C-1" ||
		parsed.Records[0].DOINormalized == nil || *parsed.Records[0].DOINormalized != "10.1000/m5c-1" {
		t.Fatalf("doi casing: %+v", parsed.Records[0])
	}
}

func TestParseNBIBWrappedTitleAndDOI(t *testing.T) {
	content := "PMID- 40000001\nDP  - 2024 Mar 15\nTI  - Deep learning weed detection from UAV imagery in maize: a comparison of\n      convolutional architectures.\nFAU - Rossi, Marco\nAID - 10.1000/m5c-1 [doi]\n"
	parsed, err := Parse("pubmed-set.nbib", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Records) != 1 || parsed.Records[0].Title == nil ||
		*parsed.Records[0].Title != "Deep learning weed detection from UAV imagery in maize: a comparison of convolutional architectures." {
		t.Fatalf("wrapped title: %+v", parsed.Records)
	}
	record := parsed.Records[0]
	if record.Year == nil || *record.Year != 2024 || record.PubmedID == nil || *record.PubmedID != "40000001" ||
		record.FirstAuthorSurname == nil || *record.FirstAuthorSurname != "Rossi" {
		t.Fatalf("nbib record: %+v", record)
	}
}

func TestParseBOMAndContradictions(t *testing.T) {
	ris := append([]byte{0xEF, 0xBB, 0xBF}, []byte("TY  - CONF\nTI  - Title\nER  - \n")...)
	parsed, err := Parse("ieee.ris", ris)
	if err != nil || len(parsed.Records) != 1 {
		t.Fatalf("BOM parse: %+v %v", parsed, err)
	}
	if _, err := Parse("wrong.nbib", []byte("TY  - CONF\nTI  - Title\nER  - \n")); !errors.Is(err, ErrFormatMismatch) {
		t.Fatalf("contradiction: %v", err)
	}
	if _, err := Parse("bad.ris", []byte{0xff, 0x41}); !errors.Is(err, ErrInvalidUTF8) {
		t.Fatalf("invalid utf8: %v", err)
	}
	noExt, err := Parse("export", []byte("PMID- 1\nTI  - Title\n"))
	if err != nil || noExt.Format != FormatNBIB {
		t.Fatalf("sniffed format: %+v %v", noExt, err)
	}
}

func TestParseMissingTitleKeepsNull(t *testing.T) {
	parsed, err := Parse("x.ris", []byte("TY  - CONF\nAU  - Solo, A.\nER  - \n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Records) != 1 || parsed.Records[0].Title != nil {
		t.Fatalf("missing title record: %+v", parsed.Records)
	}
	if len(parsed.Diagnostics) != 1 || parsed.Diagnostics[0].Code != DiagNoTitle {
		t.Fatalf("diagnostics: %+v", parsed.Diagnostics)
	}
}

func TestDedupRulesAndRepresentativeAbstract(t *testing.T) {
	str := func(s string) *string { return &s }
	intp := func(i int) *int { return &i }
	records := []DedupRecord{
		{Record: Record{Position: 1, Title: str("Deep learning weed detection."), FirstAuthorSurname: str("Rossi"), Year: intp(2024), DOINormalized: str("10.1000/m5c-1"), Abstract: str("PubMed abstract one.")}, SourceSHA256: "a"},
		{Record: Record{Position: 1, Title: str("Deep Learning Weed Detection"), FirstAuthorSurname: str("Rossi"), Year: intp(2024), DOINormalized: str("10.1000/m5c-1")}, SourceSHA256: "b"},
		{Record: Record{Position: 2, Title: str("Hyperspectral weed discrimination."), FirstAuthorSurname: str("Diaz"), Year: intp(2021), Abstract: str("PubMed abstract two.")}, SourceSHA256: "a"},
		{Record: Record{Position: 2, Title: str("Hyperspectral weed discrimination"), FirstAuthorSurname: str("Diaz"), Year: intp(2022)}, SourceSHA256: "b"},
		{Record: Record{Position: 3, Title: str("Alone"), FirstAuthorSurname: str("Solo"), Year: intp(2020)}, SourceSHA256: "a"},
	}
	clusters := Dedup(records)
	if len(clusters) != 3 {
		t.Fatalf("clusters: %+v", clusters)
	}
	if clusters[0].Rule != RuleDOI || clusters[0].RepresentativeIndex != 0 ||
		clusters[0].DisplayAbstract == nil || *clusters[0].DisplayAbstract != "PubMed abstract one." {
		t.Fatalf("doi cluster: %+v", clusters[0])
	}
	if clusters[1].Rule != RuleFuzzy {
		t.Fatalf("fuzzy cluster: %+v", clusters[1])
	}
	if clusters[2].Rule != RuleSingleton {
		t.Fatalf("singleton cluster: %+v", clusters[2])
	}
	fingerprint := SnapshotFingerprint("sha256:proto", records, clusters)
	if fingerprint == "" || SnapshotFingerprint("sha256:proto", records, clusters) != fingerprint {
		t.Fatalf("fingerprint not stable: %q", fingerprint)
	}
	if SnapshotFingerprint("sha256:other", records, clusters) == fingerprint {
		t.Fatal("fingerprint must bind the protocol fingerprint")
	}
}
