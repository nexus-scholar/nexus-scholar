package inception

import "testing"

func TestDraftSnapshotValidation(t *testing.T) {
	valid := `{"intent":{"title":"Study","research_questions":[{"row_id":"q-1","text":"Question"}],"inclusion_criteria":[{"criterion":"Evidence","maps_to_rqs":["q-1"]}]},"field_origins":{"title":"researcher"}}`
	cases := []struct {
		name string
		body string
		ok   bool
	}{
		{"incomplete", `{"intent":{},"field_origins":{}}`, true},
		{"linked", valid, true},
		{"unknown field", `{"intent":{"bogus":1},"field_origins":{}}`, false},
		{"server protocol id", `{"intent":{"protocol_id":"x"},"field_origins":{}}`, false},
		{"server timestamp", `{"intent":{"genesis_timestamp":"2026-01-01T00:00:00Z"},"field_origins":{}}`, false},
		{"duplicate", `{"intent":{"title":"a","title":"b"},"field_origins":{}}`, false},
		{"missing id", `{"intent":{"research_questions":[{"text":"q"}]},"field_origins":{}}`, false},
		{"duplicate id", `{"intent":{"research_questions":[{"row_id":"q"},{"row_id":"q"}]},"field_origins":{}}`, false},
		{"dangling", `{"intent":{"inclusion_criteria":[{"maps_to_rqs":["q"]}]},"field_origins":{}}`, false},
		{"bad origin", `{"intent":{},"field_origins":{"title":"provider"}}`, false},
		{"bad mode", `{"intent":{"language_scope":{"mode":"unknown"}},"field_origins":{}}`, false},
		{"empty languages", `{"intent":{"language_scope":{"mode":"restricted","languages":[]}},"field_origins":{}}`, false},
		{"conflicting languages", `{"intent":{"language_scope":{"mode":"unrestricted"},"languages":[]},"field_origins":{}}`, false},
		{"legacy languages", `{"intent":{"languages":["en"]},"field_origins":{}}`, false},
		{"case conflict", `{"intent":{"Language_Scope":{"mode":"unrestricted"},"languages":["en"]},"field_origins":{}}`, false},
		{"normalized at preview", `{"intent":{"language_scope":{"mode":"restricted","languages":["EN","en"]}},"field_origins":{}}`, true},
		{"unknown envelope", `{"intent":{},"field_origins":{},"extra":1}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateDraftSnapshot([]byte(tc.body))
			if (err == nil) != tc.ok {
				t.Fatalf("validation error = %v", err)
			}
		})
	}
}
