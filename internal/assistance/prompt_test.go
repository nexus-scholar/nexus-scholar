package assistance

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"app/internal/inception"
)

func fixturePromptRequest() inception.AssistanceRequest {
	return inception.AssistanceRequest{
		ContractVersion: inception.AssistanceContractVersion,
		DraftID:         "DRAFT-fixture",
		BaseRevision:    3,
		TemplateID:      "PRISMA_SLR",
		TemplateVersion: 1,
		Brief:           "How do missing spectral bands and sensor changes affect UAV weed segmentation?",
		SelectedFields: []inception.FieldRef{
			{Field: inception.FieldTitle},
			{Field: inception.FieldResearchQuestions},
			{Field: inception.FieldInclusionCriteria},
			{Field: inception.FieldCoreConcepts},
			{Field: inception.FieldLanguageScope},
		},
		LockedFields:   []inception.FieldRef{{Field: inception.FieldLanguageScope}},
		EvidenceIDs:    []string{"ev-brief-1"},
		QuestionRowIDs: []string{"q-bands", "q-sensor"},
	}
}

func fixturePromptDraft() DraftContext {
	operator := "OR"
	return DraftContext{Revision: 3, Intent: inception.Intent{
		Title: "UAV weed segmentation under sensor faults",
		Questions: []inception.Question{
			{RowID: "q-bands", Text: "How do missing spectral bands affect segmentation?", Facet: "missing bands", Evidence: "empirical segmentation study"},
			{RowID: "q-sensor", Text: "How does a sensor change affect segmentation?", Facet: "sensor change", Evidence: "empirical segmentation study"},
		},
		Includes: []inception.Criterion{
			{Text: "Empirical UAV studies reporting a segmentation metric", RQs: []string{"q-bands", "q-sensor"}},
		},
		Excludes: []inception.Criterion{
			{Text: "Studies without a measured outcome", RQs: []string{"q-bands"}},
		},
		Concepts: []inception.Concept{
			{Text: "UAV", Synonyms: []string{"drone"}, Operator: &operator},
			{Text: "weed segmentation", Synonyms: []string{"weed detection", "weed mapping"}},
		},
		LanguageScope: &inception.LanguageScope{Mode: "unrestricted"},
	}}
}

func promptDigest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// goldenPromptDigest pins the whole rendered prompt: any wording change is a
// deliberate prompt-version change, never an accident.
const goldenPromptDigest = "afce4291643db350f8aa953497735767a44369c01054b277bb4565e63f2a9d7a"

func TestBuildPromptGolden(t *testing.T) {
	prompt, err := BuildPrompt(fixturePromptRequest(), fixturePromptDraft())
	if err != nil {
		t.Fatal(err)
	}
	if prompt.Version != PromptVersion {
		t.Fatalf("version = %q, want %q", prompt.Version, PromptVersion)
	}
	if got := promptDigest(prompt.Text); got != goldenPromptDigest {
		t.Fatalf("prompt digest = %s, want %s; prompt:\n%s", got, goldenPromptDigest, prompt.Text)
	}
	for name, want := range map[string]string{
		"header":           "You are helping draft a Systematic (PRISMA_SLR) review protocol. Prompt template: " + PromptVersion + ".",
		"brief":            "## Research brief\nHow do missing spectral bands and sensor changes affect UAV weed segmentation?",
		"revision":         "## Current saved draft (revision 3)",
		"question":         `- row_id "q-bands": How do missing spectral bands affect segmentation? (target_facet: missing bands) (required_evidence_type: empirical segmentation study)`,
		"criterion":        "- index 0: Empirical UAV studies reporting a segmentation metric (maps_to_rqs: q-bands, q-sensor)",
		"concept":          "- index 0: UAV (synonyms: drone) (operator: OR)",
		"language":         "Language scope (current): No language restriction (unrestricted)",
		"evidence rule":    `- Evidence: the only evidence ID you may cite is "ev-brief-1"`,
		"locked rule":      "- Locked fields: language_scope is LOCKED by the researcher. Do NOT propose any change to language_scope.",
		"selected fields":  "- Selected fields (the only fields you may propose changes to): title, research_questions, inclusion_criteria, core_concepts, language_scope.",
		"schema":           "## Output schema (contract_version 1)",
		"operation":        `- add_concept_term -> target {"field":"core_concepts","index":1} -> value {"term":string}`,
		"set question":     `- set_question -> target {"field":"research_questions","row_id":"<existing row_id, e.g. q-bands>"}`,
		"example":          `"index": 1`,
		"example evidence": `"ev-brief-1"`,
	} {
		if !strings.Contains(prompt.Text, want) {
			t.Errorf("%s: prompt does not contain %q", name, want)
		}
	}
	for _, forbidden := range []string{"api_key", "api key", "Authorization", "Bearer", "secret", "credential"} {
		if strings.Contains(strings.ToLower(prompt.Text), strings.ToLower(forbidden)) {
			t.Errorf("prompt contains credential material %q", forbidden)
		}
	}
}

func TestBuildPromptWithoutLocksOrEvidence(t *testing.T) {
	request := fixturePromptRequest()
	request.LockedFields = nil
	request.EvidenceIDs = nil
	draft := fixturePromptDraft()
	draft.Intent.LanguageScope = nil
	prompt, err := BuildPrompt(request, draft)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(prompt.Text, "- No fields are locked.") {
		t.Fatalf("missing no-locks rule:\n%s", prompt.Text)
	}
	if !strings.Contains(prompt.Text, "- Evidence: no evidence IDs are available for this request.") {
		t.Fatalf("missing no-evidence rule:\n%s", prompt.Text)
	}
	if !strings.Contains(prompt.Text, `"evidence_ids": []`) {
		t.Fatalf("example should carry an empty evidence list:\n%s", prompt.Text)
	}
}

func TestBuildPromptRejectsInvalidRequest(t *testing.T) {
	request := fixturePromptRequest()
	request.DraftID = ""
	if _, err := BuildPrompt(request, fixturePromptDraft()); err == nil {
		t.Fatal("invalid request rendered a prompt")
	}
}
