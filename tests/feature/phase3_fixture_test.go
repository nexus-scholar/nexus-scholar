package feature_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The Phase 3 acceptance fixture is the shared contract between the Python
// oracle (pinned harness revision) and the future Go corpus/screening engine.
// The engine does not exist yet, so this test pins the fixture's internal
// consistency: every count, reference and line number must reconcile. When
// the engine lands, its acceptance test consumes the same file and asserts
// behavior instead.
type phase3Fixture struct {
	Sources []struct {
		Key     string `json:"key"`
		Label   string `json:"label"`
		Format  string `json:"format"`
		Content string `json:"content"`
	} `json:"sources"`
	ExpectedImport struct {
		RecordsPerSource  map[string]int `json:"records_per_source"`
		TotalRecords      int            `json:"total_records"`
		PerDatabaseCounts map[string]int `json:"per_database_counts"`
		Diagnostics       []struct {
			Source string `json:"source"`
			Line   int    `json:"line"`
			Code   string `json:"code"`
		} `json:"diagnostics"`
	} `json:"expected_import"`
	Records []struct {
		Key     string  `json:"record_key"`
		Source  string  `json:"source"`
		Pos     int     `json:"position"`
		DOIOrig *string `json:"doi_original"`
		DOINorm *string `json:"doi_normalized"`
		Year    *int    `json:"year"`
	} `json:"expected_records"`
	ExpectedDedup struct {
		Studies []struct {
			Key            string   `json:"study_key"`
			Records        []string `json:"records"`
			Representative *string  `json:"representative_record"`
		} `json:"studies"`
	} `json:"expected_dedup"`
	ExpectedAcceptance struct {
		Studies                 int `json:"studies"`
		Records                 int `json:"records"`
		SnapshotCountAfterRetry int `json:"snapshot_count_after_retry"`
	} `json:"expected_acceptance"`
	ScreeningSteps []struct {
		Step     int    `json:"step"`
		StudyKey string `json:"study_key"`
		Expected string `json:"expected"`
	} `json:"screening_steps"`
	FinalExpected struct {
		StoredEvents int   `json:"stored_screening_events"`
		StoredSteps  []int `json:"stored_events_are_steps"`
	} `json:"final_expected"`
}

func TestPhase3AcceptanceFixtureReconciles(t *testing.T) {
	raw, err := os.ReadFile("../fixtures/screening/phase3-acceptance.json")
	if err != nil {
		t.Fatal(err)
	}
	var f phase3Fixture
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if err := dec.Decode(&f); err != nil {
		t.Fatal(err)
	}
	if len(f.Sources) != 2 {
		t.Fatalf("sources: %d", len(f.Sources))
	}
	sourceKeys := map[string]bool{}
	contentLines := map[string]int{}
	for _, s := range f.Sources {
		sourceKeys[s.Key] = true
		contentLines[s.Key] = strings.Count(strings.TrimSuffix(s.Content, "\n"), "\n") + 1
		perSource := 0
		for _, r := range f.Records {
			if r.Source == s.Key {
				perSource++
			}
		}
		if perSource != f.ExpectedImport.RecordsPerSource[s.Key] {
			t.Fatalf("%s records: fixture %d, per-source %d", s.Key, perSource, f.ExpectedImport.RecordsPerSource[s.Key])
		}
		if f.ExpectedImport.PerDatabaseCounts[s.Label] != perSource {
			t.Fatalf("%s per-database count: fixture %d, records %d", s.Label, f.ExpectedImport.PerDatabaseCounts[s.Label], perSource)
		}
	}
	if f.ExpectedImport.TotalRecords != len(f.Records) || f.ExpectedAcceptance.Records != len(f.Records) {
		t.Fatalf("total records: import %d acceptance %d records %d", f.ExpectedImport.TotalRecords, f.ExpectedAcceptance.Records, len(f.Records))
	}
	for _, d := range f.ExpectedImport.Diagnostics {
		if !sourceKeys[d.Source] || d.Line < 1 || d.Line > contentLines[d.Source] {
			t.Fatalf("diagnostic %+v outside source %q (%d lines)", d, d.Source, contentLines[d.Source])
		}
	}
	recordKeys := map[string]bool{}
	for _, r := range f.Records {
		if recordKeys[r.Key] || r.Pos < 1 {
			t.Fatalf("record %q duplicate or bad position %d", r.Key, r.Pos)
		}
		recordKeys[r.Key] = true
		if (r.DOIOrig == nil) != (r.DOINorm == nil) {
			t.Fatalf("record %s DOI original/normalized mismatch", r.Key)
		}
		if r.DOIOrig != nil && strings.ToLower(*r.DOIOrig) != *r.DOINorm {
			t.Fatalf("record %s normalized DOI %q is not lowercase of %q", r.Key, *r.DOINorm, *r.DOIOrig)
		}
	}
	if len(f.ExpectedDedup.Studies) != f.ExpectedAcceptance.Studies {
		t.Fatalf("studies: dedup %d acceptance %d", len(f.ExpectedDedup.Studies), f.ExpectedAcceptance.Studies)
	}
	seenStudy := map[string]bool{}
	seenRecord := map[string]bool{}
	for _, study := range f.ExpectedDedup.Studies {
		if seenStudy[study.Key] {
			t.Fatalf("duplicate study %q", study.Key)
		}
		seenStudy[study.Key] = true
		if len(study.Records) == 0 {
			t.Fatalf("study %q has no records", study.Key)
		}
		for _, key := range study.Records {
			if !recordKeys[key] || seenRecord[key] {
				t.Fatalf("record %q missing or in two studies", key)
			}
			seenRecord[key] = true
		}
		if study.Representative != nil && !seenRecord[*study.Representative] {
			t.Fatalf("study %q representative %q not a member", study.Key, *study.Representative)
		}
	}
	if len(seenRecord) != len(f.Records) {
		t.Fatalf("clustered records %d of %d", len(seenRecord), len(f.Records))
	}
	storedAccepted := 0
	for _, step := range f.ScreeningSteps {
		if !seenStudy[step.StudyKey] {
			t.Fatalf("step %d references unknown study %q", step.Step, step.StudyKey)
		}
		if step.Expected == "accepted" {
			storedAccepted++
		}
	}
	if storedAccepted != f.FinalExpected.StoredEvents || len(f.FinalExpected.StoredSteps) != f.FinalExpected.StoredEvents {
		t.Fatalf("stored events: steps-accepted %d fixture %d listed %d", storedAccepted, f.FinalExpected.StoredEvents, len(f.FinalExpected.StoredSteps))
	}
	if f.ExpectedAcceptance.SnapshotCountAfterRetry != 1 {
		t.Fatalf("retry snapshot count: %d", f.ExpectedAcceptance.SnapshotCountAfterRetry)
	}
}
