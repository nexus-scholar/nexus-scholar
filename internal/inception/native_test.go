package inception

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func nativeIntent(t *testing.T, name string) Intent {
	t.Helper()
	in, e := DecodeNative(read(t, name+".intent.json"))
	if e != nil {
		t.Fatal(e)
	}
	return in
}

func TestRawJSONPresence(t *testing.T) {
	legacy := string(read(t, "systematic.intent.json"))
	if _, err := Decode([]byte(legacy)); err != nil {
		t.Fatal(err)
	}
	for _, member := range []string{
		`"language_scope": null,`,
		`"language_scope": {},`,
		`"query_text": null,`,
		`"query_text": "",`,
	} {
		t.Run("legacy "+member, func(t *testing.T) {
			raw := strings.Replace(legacy, `"protocol_id":`, member+`"protocol_id":`, 1)
			if _, err := Decode([]byte(raw)); err == nil {
				t.Fatal("legacy decoder accepted native-only field")
			}
		})
	}
	for _, value := range []string{`""`, `null`, `"question-1"`} {
		t.Run("legacy row_id "+value, func(t *testing.T) {
			raw := strings.Replace(legacy, `"text":`, `"row_id": `+value+`, "text":`, 1)
			if _, err := Decode([]byte(raw)); err == nil {
				t.Fatal("legacy decoder accepted row_id")
			}
		})
	}

	template := string(read(t, "native-template-default.intent.json"))
	in, err := DecodeNative([]byte(template))
	if err != nil {
		t.Fatal(err)
	}
	preview, err := CompileNative(in)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Effective[0].Origin != "template" || preview.Effective[0].Label != "English only · Template default" {
		t.Fatalf("omitted scope did not inherit template: %+v", preview.Effective)
	}
	for _, member := range []string{
		`"language_scope": null,`,
		`"language_scope": {},`,
		`"language_scope": {"mode":"unrestricted","languages":null},`,
		`"language_scope": {"mode":"unrestricted","languages":[]},`,
		`"language_scope": {"mode":"unrestricted","languages":["en"]},`,
		`"query_text": null,`,
		`"query_text": "",`,
	} {
		t.Run("native "+member, func(t *testing.T) {
			raw := strings.Replace(template, `"protocol_id":`, member+`"protocol_id":`, 1)
			in, err := DecodeNative([]byte(raw))
			if err == nil {
				_, err = CompileNative(in)
			}
			if err == nil {
				t.Fatal("native input accepted invalid present member")
			}
		})
	}
}

func TestTemplateLanguageRuleIsIndependent(t *testing.T) {
	in := nativeIntent(t, "native-template-default")
	before, err := CompileNative(in)
	if err != nil {
		t.Fatal(err)
	}
	templates := Templates()
	templates[0].DefaultLanguageScope.Mode = "restricted"
	templates[0].DefaultLanguageScope.Languages[0] = "fr"
	if templates[1].DefaultLanguageScope.Languages[0] != "en" {
		t.Fatal("template language rules share mutable data")
	}
	after, err := CompileNative(in)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before.Protocol, after.Protocol) || before.Fingerprint != after.Fingerprint ||
		before.Effective[0].Origin != after.Effective[0].Origin ||
		before.Effective[0].Label != after.Effective[0].Label ||
		after.Effective[0].Value.Mode != "restricted" ||
		len(after.Effective[0].Value.Languages) != 1 || after.Effective[0].Value.Languages[0] != "en" {
		t.Fatalf("template mutation changed preview: before=%+v after=%+v", before.Effective, after.Effective)
	}
}

func TestNativeGoldens(t *testing.T) {
	for _, name := range []string{"native-unrestricted", "native-restricted", "native-template-default"} {
		t.Run(name, func(t *testing.T) {
			out, e := CompileNative(nativeIntent(t, name))
			if e != nil {
				t.Fatal(e)
			}
			if out.EncodingProfile != NativeEncodingProfile {
				t.Fatalf("profile = %q", out.EncodingProfile)
			}
			want := read(t, name+".protocol.json")
			if !bytes.Equal(out.Protocol, want) {
				t.Fatalf("canonical bytes changed\n  Go: %s\n  Py: %s", out.Protocol, want)
			}
			if out.Fingerprint != strings.TrimSpace(string(read(t, name+".sha256"))) {
				t.Fatal("fingerprint differs from pinned native golden")
			}
			if out.Status != "Planned, not run" {
				t.Fatalf("status = %q, want Planned, not run", out.Status)
			}
			if bytes.Contains(out.Protocol, []byte("Planned, not run")) {
				t.Fatal("execution status leaked into canonical protocol bytes")
			}
			if bytes.Contains(out.Protocol, []byte(`},"languages":`)) {
				t.Fatal("legacy languages field leaked into native protocol")
			}
			if !bytes.Contains(out.Protocol, []byte(`"language_scope":`)) {
				t.Fatal("native language_scope missing from protocol")
			}
		})
	}
}

func TestNativeLanguageScopeProvenance(t *testing.T) {
	cases := []struct {
		name      string
		origin    string
		label     string
		mode      string
		languages []string
	}{
		{"native-unrestricted", "researcher", "No language restriction", "unrestricted", nil},
		{"native-restricted", "researcher", "en, fr", "restricted", []string{"en", "fr"}},
		{"native-template-default", "template", "English only · Template default", "restricted", []string{"en"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, e := CompileNative(nativeIntent(t, tc.name))
			if e != nil {
				t.Fatal(e)
			}
			if len(out.Effective) != 1 {
				t.Fatalf("effective entries = %d", len(out.Effective))
			}
			eff := out.Effective[0]
			if eff.Path != "/search_strategy/language_scope" || eff.Origin != tc.origin || eff.Label != tc.label || eff.Value.Mode != tc.mode {
				t.Fatalf("effective = %+v", eff)
			}
			if len(eff.Value.Languages) != len(tc.languages) {
				t.Fatalf("languages = %v, want %v", eff.Value.Languages, tc.languages)
			}
			for i := range tc.languages {
				if eff.Value.Languages[i] != tc.languages[i] {
					t.Fatalf("languages = %v, want %v", eff.Value.Languages, tc.languages)
				}
			}
		})
	}
}

func TestNativeLanguageNormalization(t *testing.T) {
	resolved, e := validateLanguageScope(LanguageScope{Mode: "restricted", Languages: []string{"FR", " en ", "fr", "EN_us"}}, "researcher")
	if e != nil {
		t.Fatal(e)
	}
	want := []string{"en", "en-US", "fr"}
	if strings.Join(resolved.Languages, ",") != strings.Join(want, ",") {
		t.Fatalf("languages = %v, want %v", resolved.Languages, want)
	}
}

func TestNativeLanguageScopeRefusals(t *testing.T) {
	str := func(s string) *string { return &s }
	cases := []struct {
		name   string
		field  string
		mutate func(*Intent)
	}{
		{"unknown mode", "language_scope", func(in *Intent) { in.LanguageScope = &LanguageScope{Mode: "sometimes"} }},
		{"unrestricted with languages", "language_scope", func(in *Intent) {
			in.LanguageScope = &LanguageScope{Mode: "unrestricted", Languages: []string{"en"}}
		}},
		{"unrestricted with explicit empty list", "language_scope", func(in *Intent) {
			in.LanguageScope = &LanguageScope{Mode: "unrestricted", Languages: []string{}}
		}},
		{"restricted without languages", "language_scope", func(in *Intent) { in.LanguageScope = &LanguageScope{Mode: "restricted"} }},
		{"restricted with empty list", "language_scope", func(in *Intent) {
			in.LanguageScope = &LanguageScope{Mode: "restricted", Languages: []string{}}
		}},
		{"restricted with invalid code", "language_scope", func(in *Intent) {
			in.LanguageScope = &LanguageScope{Mode: "restricted", Languages: []string{"not a code"}}
		}},
		{"restricted with empty code", "language_scope", func(in *Intent) {
			in.LanguageScope = &LanguageScope{Mode: "restricted", Languages: []string{""}}
		}},
		{"both scope representations", "language_scope", func(in *Intent) { in.Languages = []string{"en"} }},
		{"opaque query text", "query_text", func(in *Intent) { in.QueryText = str("UAV AND multispectral") }},
		{"duplicate row id", "research_questions", func(in *Intent) { in.Questions[1].RowID = in.Questions[0].RowID }},
		{"missing row id", "research_questions", func(in *Intent) { in.Questions[0].RowID = "" }},
		{"dangling criterion link", "maps_to_rqs", func(in *Intent) { in.Includes[0].RQs = []string{"q-deleted"} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := nativeIntent(t, "native-unrestricted")
			tc.mutate(&in)
			_, e := CompileNative(in)
			if e == nil {
				t.Fatal("expected refusal")
			}
			var inv *Invalid
			if !errors.As(e, &inv) || inv.Field != tc.field {
				t.Fatalf("error = %v, want field %q", e, tc.field)
			}
		})
	}
}

func TestTemplateWithoutLanguageRuleFailsReadiness(t *testing.T) {
	_, e := resolveLanguageScope(Template{ID: "PRISMA_SLR"}, Intent{})
	if e == nil {
		t.Fatal("expected refusal when pinned template has no language rule")
	}
	var inv *Invalid
	if !errors.As(e, &inv) || inv.Field != "language_scope" {
		t.Fatalf("error = %v, want field language_scope", e)
	}
}

type projectedProtocol struct {
	Questions []struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	} `json:"research_questions"`
	Screening struct {
		Inclusion []struct {
			Maps []string `json:"maps_to_rqs"`
		} `json:"inclusion"`
	} `json:"screening_criteria"`
}

func TestNativeStableReferencesSurviveReorder(t *testing.T) {
	in := nativeIntent(t, "native-unrestricted")
	before, e := CompileNative(in)
	if e != nil {
		t.Fatal(e)
	}
	var beforeProto projectedProtocol
	if e := json.Unmarshal(before.Protocol, &beforeProto); e != nil {
		t.Fatal(e)
	}

	in.Questions[0], in.Questions[1] = in.Questions[1], in.Questions[0]
	after, e := CompileNative(in)
	if e != nil {
		t.Fatal(e)
	}
	var afterProto projectedProtocol
	if e := json.Unmarshal(after.Protocol, &afterProto); e != nil {
		t.Fatal(e)
	}

	if len(before.QuestionRefs) != 2 || len(after.QuestionRefs) != 2 {
		t.Fatalf("refs before=%v after=%v", before.QuestionRefs, after.QuestionRefs)
	}
	if after.QuestionRefs[0].SourceRowID != "q-band-misregistration" || after.QuestionRefs[0].CanonicalID != "RQ1" ||
		after.QuestionRefs[1].SourceRowID != "q-missing-bands" || after.QuestionRefs[1].CanonicalID != "RQ2" {
		t.Fatalf("reordered refs = %v", after.QuestionRefs)
	}
	linked := func(p projectedProtocol) string {
		if len(p.Screening.Inclusion) != 1 || len(p.Screening.Inclusion[0].Maps) != 1 {
			t.Fatalf("inclusion = %+v", p.Screening.Inclusion)
		}
		id := p.Screening.Inclusion[0].Maps[0]
		for _, q := range p.Questions {
			if q.ID == id {
				return q.Text
			}
		}
		t.Fatalf("linked question %s not found", id)
		return ""
	}
	if linked(beforeProto) != linked(afterProto) {
		t.Fatalf("criterion moved to a different question: %q vs %q", linked(beforeProto), linked(afterProto))
	}
	if !strings.Contains(linked(afterProto), "missing spectral bands") {
		t.Fatalf("criterion no longer refers to missing-bands question: %q", linked(afterProto))
	}
	if beforeProto.Screening.Inclusion[0].Maps[0] == afterProto.Screening.Inclusion[0].Maps[0] {
		t.Fatal("canonical reference should have been re-projected after reorder")
	}
}

func TestLegacyCompilerRefusesNativeOnlyFields(t *testing.T) {
	in := nativeIntent(t, "native-unrestricted")
	if _, e := Compile(in); e == nil {
		t.Fatal("legacy compiler silently accepted language_scope/row_id intent")
	}
}

func TestNativePreviewAcceptanceFixture(t *testing.T) {
	var fixture struct {
		Input    string `json:"input"`
		Expected struct {
			EncodingProfile string        `json:"encoding_profile"`
			Fingerprint     string        `json:"fingerprint"`
			Status          string        `json:"status"`
			LanguageLabel   string        `json:"language_label"`
			LanguageScope   LanguageScope `json:"language_scope"`
			LanguageOrigin  string        `json:"language_origin"`
			EffectivePath   string        `json:"effective_path"`
			QuerySummary    string        `json:"query_summary"`
			QuestionRefs    []QuestionRef `json:"question_references"`
		} `json:"expected"`
	}
	if e := json.Unmarshal(read(t, "native-preview-acceptance.json"), &fixture); e != nil {
		t.Fatal(e)
	}
	out, e := CompileNative(nativeIntent(t, strings.TrimSuffix(fixture.Input, ".intent.json")))
	if e != nil {
		t.Fatal(e)
	}
	exp := fixture.Expected
	if out.EncodingProfile != exp.EncodingProfile || out.Fingerprint != exp.Fingerprint || out.Status != exp.Status {
		t.Fatalf("preview header = %+v", out)
	}
	if len(out.Effective) != 1 {
		t.Fatalf("effective entries = %d", len(out.Effective))
	}
	eff := out.Effective[0]
	if eff.Path != exp.EffectivePath || eff.Label != exp.LanguageLabel || eff.Origin != exp.LanguageOrigin || eff.Value.Mode != exp.LanguageScope.Mode || len(eff.Value.Languages) != 0 {
		t.Fatalf("effective = %+v", eff)
	}
	if out.SearchPlan.QuerySummary != exp.QuerySummary {
		t.Fatalf("query summary = %q, want %q", out.SearchPlan.QuerySummary, exp.QuerySummary)
	}
	if len(out.QuestionRefs) != len(exp.QuestionRefs) {
		t.Fatalf("question refs = %v, want %v", out.QuestionRefs, exp.QuestionRefs)
	}
	for i := range exp.QuestionRefs {
		if out.QuestionRefs[i] != exp.QuestionRefs[i] {
			t.Fatalf("question refs = %v, want %v", out.QuestionRefs, exp.QuestionRefs)
		}
	}
	raw, e := json.Marshal(out)
	if e != nil {
		t.Fatal(e)
	}
	for _, needle := range []string{`"No language restriction"`, `"Planned, not run"`, `"crop row segmentation"`, `"executed_query"`} {
		contains := bytes.Contains(raw, []byte(needle))
		if needle == `"executed_query"` && contains {
			t.Fatal("preview contains executed search evidence")
		}
		if needle != `"executed_query"` && !contains {
			t.Fatalf("preview missing %s", needle)
		}
	}
}
