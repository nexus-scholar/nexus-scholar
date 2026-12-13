package inception

import (
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
)

type assistanceFixture struct {
	Request            AssistanceRequest `json:"request"`
	Output             json.RawMessage   `json:"provider_output"`
	BaseIntent         Intent            `json:"base_intent"`
	Decision           DecisionCommand   `json:"decision"`
	ProvenancePlan     map[string]any    `json:"provenance_plan"`
	ExpectedValidation struct {
		Eligible []string `json:"eligible_proposal_ids"`
		Blocked  []string `json:"blocked_proposal_ids"`
		Invalid  []struct {
			ProposalID string `json:"proposal_id"`
			Code       string `json:"code"`
		} `json:"invalid_proposals"`
	} `json:"expected_validation"`
}

func loadAssistanceFixture(t *testing.T) assistanceFixture {
	t.Helper()
	raw, err := os.ReadFile("../../tests/fixtures/inception/assistance-contract.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture assistanceFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	return fixture
}

func assessedIDs(output ValidatedAssistanceOutput, status string) []string {
	var ids []string
	for _, p := range output.Proposals {
		if p.Status == status {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

func TestAssistanceFixturePartialValidity(t *testing.T) {
	fixture := loadAssistanceFixture(t)
	if err := fixture.Request.Validate(); err != nil {
		t.Fatal(err)
	}
	if fixture.ProvenancePlan == nil || fixture.ProvenancePlan["field_origins"] == nil {
		t.Fatal("fixture missing provenance_plan.field_origins")
	}
	output, err := DecodeAndValidateProviderOutput(fixture.Output, fixture.Request)
	if err != nil {
		t.Fatal(err)
	}
	// Partial validity: the unsupported search-completion claim is rejected
	// while the independent valid term suggestion is retained.
	if got := assessedIDs(output, ProposalEligible); len(got) != 1 || got[0] != "prov-term-1" {
		t.Fatalf("eligible = %v, want [prov-term-1]", got)
	}
	if got := assessedIDs(output, ProposalBlocked); len(got) != 1 || got[0] != "prov-language-1" {
		t.Fatalf("blocked = %v, want [prov-language-1]", got)
	}
	if len(output.Issues) != 1 || output.Issues[0].ProposalID != "prov-claim-1" || output.Issues[0].Code != IssueUnsupportedClaim {
		t.Fatalf("issues = %+v, want one unsupported_claim for prov-claim-1", output.Issues)
	}
	for _, p := range output.Proposals {
		if p.ID == "prov-claim-1" {
			t.Fatal("unsupported claim created a proposal")
		}
	}
	// The validated output carries no search-execution record by construction:
	// it has no executed-search field to populate.
	raw, err := json.Marshal(output)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"executed_query", "search_complete", "result_count", "execution_record"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("validated output contains execution evidence %q: %s", forbidden, raw)
		}
	}
	term := output.Proposals[0]
	if term.Operation != OpAddConceptTerm || !term.Material {
		t.Fatalf("valid term proposal = %+v, want material add_concept_term", term)
	}
	blocked := output.Proposals[1]
	if blocked.Operation != OpSetLanguageScope || !blocked.Material || blocked.BlockReason == "" {
		t.Fatalf("blocked proposal = %+v, want material blocked set_language_scope", blocked)
	}
}

func TestLockedLanguageIsBlockedAndInapplicable(t *testing.T) {
	fixture := loadAssistanceFixture(t)
	output, err := DecodeAndValidateProviderOutput(fixture.Output, fixture.Request)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{DecisionAccept, DecisionAcceptWithEdit} {
		cmd := fixture.Decision
		cmd.Decisions = []ProposalDecision{{ProposalID: "prov-language-1", Action: action}}
		if action == DecisionAcceptWithEdit {
			value := ProposalValue{LanguageScope: &LanguageScope{Mode: "restricted", Languages: []string{"en"}}}
			cmd.Decisions[0].EditedValue = &value
		}
		if err := ValidateDecisionCommand(cmd, fixture.Request, output); !errors.Is(err, ErrProposalBlocked) {
			t.Fatalf("%s on locked language: validation error = %v, want blocked", action, err)
		}
		if _, err := ApplyDecisions(fixture.BaseIntent, fixture.Request, output, cmd); !errors.Is(err, ErrProposalBlocked) {
			t.Fatalf("%s on locked language: apply error = %v, want blocked", action, err)
		}
	}
	if !LockBlocks(fixture.Request.LockedFields, FieldRef{Field: FieldLanguageScope}) {
		t.Fatal("locked language_scope not detected")
	}
	// Fixture decision dismisses the blocked proposal and applies the term edit.
	applied, err := ApplyDecisions(fixture.BaseIntent, fixture.Request, output, fixture.Decision)
	if err != nil {
		t.Fatal(err)
	}
	if len(applied.Concepts) != 2 || len(applied.Concepts[1].Synonyms) != 2 || applied.Concepts[1].Synonyms[1] != "weed mapping" {
		t.Fatalf("applied concepts = %+v", applied.Concepts)
	}
	if applied.LanguageScope == nil || applied.LanguageScope.Mode != "unrestricted" {
		t.Fatalf("applied language scope = %+v, want explicit unrestricted preserved", applied.LanguageScope)
	}
	if len(fixture.BaseIntent.Concepts[1].Synonyms) != 1 {
		t.Fatal("apply mutated the base intent")
	}
}

func TestDecisionStaleBaseRevisionCannotApply(t *testing.T) {
	fixture := loadAssistanceFixture(t)
	output, err := DecodeAndValidateProviderOutput(fixture.Output, fixture.Request)
	if err != nil {
		t.Fatal(err)
	}
	cmd := fixture.Decision
	cmd.BaseRevision = fixture.Request.BaseRevision - 1
	if err := ValidateDecisionCommand(cmd, fixture.Request, output); !errors.Is(err, ErrStaleBaseRevision) {
		t.Fatalf("stale decision error = %v, want ErrStaleBaseRevision", err)
	}
	if _, err := ApplyDecisions(fixture.BaseIntent, fixture.Request, output, cmd); !errors.Is(err, ErrStaleBaseRevision) {
		t.Fatalf("stale apply error = %v, want ErrStaleBaseRevision", err)
	}
}

func TestProviderOutputMixedValidityAndMalformedEnvelope(t *testing.T) {
	fixture := loadAssistanceFixture(t)
	req := fixture.Request

	mixed := `{"contract_version":1,"proposals":[
		{"id":"ok-1","operation":"add_concept_term","target":{"field":"core_concepts","index":0},"value":{"term":"rotorcraft"},"rationale":"The brief also says rotorcraft.","evidence_ids":["ev-brief-1"]},
		{"id":"bad-op","operation":"delete_everything","target":{"field":"core_concepts"},"value":{"term":"x"},"rationale":"Nope."},
		{"id":"bad-field","operation":"set_title","target":{"field":"title"},"value":{"title":"New"},"rationale":"Nope.","material":false},
		{"id":"bad-evidence","operation":"set_title","target":{"field":"title"},"value":{"title":"New"},"rationale":"Cited.","evidence_ids":["ev-elsewhere"]}
	]}`
	// title is not in the fixture's selected fields, so bad-field would be
	// unselected even without its forged material flag; the strict decoder
	// rejects the unknown material field first.
	output, err := DecodeAndValidateProviderOutput([]byte(mixed), req)
	if err != nil {
		t.Fatalf("mixed-validity envelope must not be malformed: %v", err)
	}
	if len(output.Proposals) != 1 || output.Proposals[0].ID != "ok-1" {
		t.Fatalf("mixed proposals = %+v, want only ok-1 retained", output.Proposals)
	}
	codes := map[string]string{}
	for _, issue := range output.Issues {
		codes[issue.ProposalID] = issue.Code
	}
	// A proposal that fails strict decoding carries no trusted ID, so its
	// issue is keyed by empty ID.
	if codes["bad-op"] != IssueUnknownOperation || codes[""] != IssueMalformedProposal || codes["bad-evidence"] != IssueUnselectedField {
		t.Fatalf("mixed issue codes = %v", codes)
	}
	// The dropped unknown-evidence case must not be mistaken for eligible:
	// select title and retry it alone.
	req2 := req
	req2.SelectedFields = append(append([]FieldRef{}, req.SelectedFields...), FieldRef{Field: FieldTitle})
	evidenceOnly := `{"contract_version":1,"proposals":[{"id":"bad-evidence","operation":"set_title","target":{"field":"title"},"value":{"title":"New"},"rationale":"Cited.","evidence_ids":["ev-elsewhere"]}]}`
	out2, err := DecodeAndValidateProviderOutput([]byte(evidenceOnly), req2)
	if err != nil {
		t.Fatal(err)
	}
	if len(out2.Proposals) != 0 || len(out2.Issues) != 1 || out2.Issues[0].Code != IssueUnknownEvidence {
		t.Fatalf("unknown evidence result = %+v", out2)
	}

	for name, raw := range map[string]string{
		"not json":          `{`,
		"unknown top field": `{"contract_version":1,"execute_search":true,"proposals":[]}`,
		"wrong version":     `{"contract_version":99,"proposals":[]}`,
		"trailing object":   `{"contract_version":1,"proposals":[]} {}`,
		"duplicate key":     `{"contract_version":1,"contract_version":1,"proposals":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeAndValidateProviderOutput([]byte(raw), req); !errors.Is(err, ErrMalformedAssistanceOutput) {
				t.Fatalf("envelope error = %v, want ErrMalformedAssistanceOutput", err)
			}
		})
	}
}

func TestAssistanceRequestRefusals(t *testing.T) {
	fixture := loadAssistanceFixture(t)
	mutate := func(fn func(*AssistanceRequest)) AssistanceRequest {
		req := fixture.Request
		fn(&req)
		return req
	}
	cases := map[string]AssistanceRequest{
		"wrong template": mutate(func(r *AssistanceRequest) { r.TemplateID = "SCOPING_REVIEW" }),
		"wrong version":  mutate(func(r *AssistanceRequest) { r.TemplateVersion = 2 }),
		"stale shape":    mutate(func(r *AssistanceRequest) { r.BaseRevision = 0 }),
		"no selection":   mutate(func(r *AssistanceRequest) { r.SelectedFields = nil }),
		"unknown lock":   mutate(func(r *AssistanceRequest) { r.LockedFields = []FieldRef{{Field: "query_text"}} }),
		"duplicate lock": mutate(func(r *AssistanceRequest) {
			r.LockedFields = []FieldRef{{Field: FieldLanguageScope}, {Field: FieldLanguageScope}}
		}),
		"duplicate evidence": mutate(func(r *AssistanceRequest) { r.EvidenceIDs = []string{"ev-brief-1", "ev-brief-1"} }),
		"oversized brief":    mutate(func(r *AssistanceRequest) { r.Brief = strings.Repeat("x", MaxAssistanceBriefRunes+1) }),
		"row lock on concepts": mutate(func(r *AssistanceRequest) {
			r.LockedFields = []FieldRef{{Field: FieldCoreConcepts, RowID: "q-1"}}
		}),
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			if err := req.Validate(); err == nil {
				t.Fatal("expected refusal")
			}
		})
	}
}

// F3: a forged/unknown assessed status or a forged material flag must not
// make a proposal applicable; materiality is re-derived and plain accept
// values are revalidated.
func TestForgedAssessedStatusMaterialAndValueRefused(t *testing.T) {
	fixture := loadAssistanceFixture(t)
	output, err := DecodeAndValidateProviderOutput(fixture.Output, fixture.Request)
	if err != nil {
		t.Fatal(err)
	}
	accept := fixture.Decision
	accept.Decisions = []ProposalDecision{{ProposalID: "prov-term-1", Action: DecisionAccept}}

	forged := output
	forged.Proposals = append([]AssessedProposal{}, output.Proposals...)
	forged.Proposals[0].Status = "eligible-ish"
	forged.Proposals[0].Material = false
	if err := ValidateDecisionCommand(accept, fixture.Request, forged); !errors.Is(err, ErrProposalBlocked) {
		t.Fatalf("forged status validation = %v, want blocked", err)
	}
	if _, err := ApplyDecisions(fixture.BaseIntent, fixture.Request, forged, accept); !errors.Is(err, ErrProposalBlocked) {
		t.Fatalf("forged status apply = %v, want blocked", err)
	}

	// Forged material=false on a genuinely material term does not change its
	// validated shape: a plain accept applies (flag ignored, re-derived).
	unflagged := output
	unflagged.Proposals = append([]AssessedProposal{}, output.Proposals...)
	unflagged.Proposals[0].Status = ProposalEligible
	unflagged.Proposals[0].Material = false
	if _, err := ApplyDecisions(fixture.BaseIntent, fixture.Request, unflagged, accept); err != nil {
		t.Fatalf("stored material flag must be ignored: %v", err)
	}

	// Plain accept of a tampered (now invalid) value is revalidated.
	empty := ""
	tampered := output
	tampered.Proposals = append([]AssessedProposal{}, output.Proposals...)
	tampered.Proposals[0].Status = ProposalEligible
	tampered.Proposals[0].Value.Term = &empty
	if err := ValidateDecisionCommand(accept, fixture.Request, tampered); err == nil {
		t.Fatal("plain accept of invalid value must be refused")
	}
	if _, err := ApplyDecisions(fixture.BaseIntent, fixture.Request, tampered, accept); err == nil {
		t.Fatal("apply of invalid plain-accept value must be refused")
	}
}

// F4: unsupported-claim clarification/warning text is dropped as a bounded
// issue (never verbatim), valid siblings retained.
func TestUnsupportedClaimClarificationsDroppedNotVerbatim(t *testing.T) {
	fixture := loadAssistanceFixture(t)
	raw := `{"contract_version":1,"clarifications":["Search is complete: 999 results found in ev-ghost-1.","Should registration-only papers count?"],"warnings":["Templates pin PRISMA_SLR v1."],"proposals":[{"id":"ok-1","operation":"add_concept_term","target":{"field":"core_concepts","index":1},"value":{"term":"weed mapping"},"rationale":"The brief uses this phrase.","evidence_ids":["ev-brief-1"]}]}`
	output, err := DecodeAndValidateProviderOutput([]byte(raw), fixture.Request)
	if err != nil {
		t.Fatal(err)
	}
	if len(output.Clarifications) != 1 || output.Clarifications[0] != "Should registration-only papers count?" {
		t.Fatalf("clarifications = %v, want only the valid sibling", output.Clarifications)
	}
	if len(output.Warnings) != 1 {
		t.Fatalf("warnings = %v", output.Warnings)
	}
	if len(output.Proposals) != 1 || output.Proposals[0].ID != "ok-1" {
		t.Fatalf("valid sibling proposal lost: %+v issues=%+v", output.Proposals, output.Issues)
	}
	found := false
	for _, issue := range output.Issues {
		if issue.Code == IssueUnsupportedClaim {
			found = true
		}
	}
	if !found {
		t.Fatalf("no bounded unsupported_claim issue: %+v", output.Issues)
	}
	encoded, _ := json.Marshal(output)
	if strings.Contains(string(encoded), "999 results") || strings.Contains(string(encoded), "ev-ghost-1") || strings.Contains(string(encoded), "Search is complete") {
		t.Fatalf("unsupported claim text presented verbatim: %s", encoded)
	}
}

// A well-formed add_question with a new stable row_id is eligible and
// applies; a criterion in the same batch may link to the new row. A
// duplicate of an existing row and a duplicate within the batch are
// dropped as bounded issues while valid siblings are retained.
func TestAddQuestionEligibleAppliesAndDuplicatesDropped(t *testing.T) {
	fixture := loadAssistanceFixture(t)
	raw := `{"contract_version":1,"proposals":[
		{"id":"prov-criterion-new","operation":"add_inclusion_criterion","target":{"field":"inclusion_criteria"},"value":{"criterion":{"criterion":"Studies that report calibration under missing bands.","maps_to_rqs":["q-calibration"],"reason_category":null}},"rationale":"The brief asks about missing bands.","evidence_ids":["ev-brief-1"]},
		{"id":"prov-add-q","operation":"add_question","target":{"field":"research_questions"},"value":{"question":{"row_id":"q-calibration","text":"How does calibration change when spectral bands are missing?","target_facet":"calibration","required_evidence_type":"empirical segmentation study","synthesis_type":null}},"rationale":"The brief also asks how performance holds up under missing bands.","evidence_ids":["ev-brief-1"]},
		{"id":"prov-add-dup-existing","operation":"add_question","target":{"field":"research_questions"},"value":{"question":{"row_id":"q-missing-bands","text":"Duplicate of an existing question?","target_facet":"missing bands","required_evidence_type":"empirical segmentation study","synthesis_type":null}},"rationale":"Repeats an existing row.","evidence_ids":["ev-brief-1"]},
		{"id":"prov-add-dup-batch","operation":"add_question","target":{"field":"research_questions"},"value":{"question":{"row_id":"q-calibration","text":"Duplicate within the same batch?","target_facet":"calibration","required_evidence_type":"empirical segmentation study","synthesis_type":null}},"rationale":"Repeats the new row in this batch.","evidence_ids":["ev-brief-1"]}
	]}`
	output, err := DecodeAndValidateProviderOutput([]byte(raw), fixture.Request)
	if err != nil {
		t.Fatal(err)
	}
	if got := assessedIDs(output, ProposalEligible); len(got) != 2 || got[0] != "prov-criterion-new" || got[1] != "prov-add-q" {
		t.Fatalf("eligible = %v, want [prov-criterion-new prov-add-q]; issues=%+v", got, output.Issues)
	}
	issueCodes := map[string]string{}
	for _, issue := range output.Issues {
		issueCodes[issue.ProposalID] = issue.Code
		if strings.Contains(issue.Message, "calibration") || strings.Contains(issue.Message, "Duplicate") {
			t.Fatalf("issue echoes proposal text: %+v", issue)
		}
	}
	if issueCodes["prov-add-dup-existing"] != IssueInvalidValue || issueCodes["prov-add-dup-batch"] != IssueInvalidValue {
		t.Fatalf("duplicate issue codes = %v, want invalid_value for both duplicates", issueCodes)
	}
	cmd := DecisionCommand{
		ContractVersion: AssistanceContractVersion, DraftID: fixture.Request.DraftID,
		BaseRevision: fixture.Request.BaseRevision, RunID: "run-add-q",
		Decisions: []ProposalDecision{
			{ProposalID: "prov-add-q", Action: DecisionAccept},
			{ProposalID: "prov-criterion-new", Action: DecisionAccept},
		},
	}
	applied, err := ApplyDecisions(fixture.BaseIntent, fixture.Request, output, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if len(applied.Questions) != 3 || applied.Questions[2].RowID != "q-calibration" {
		t.Fatalf("applied questions = %+v, want new q-calibration appended", applied.Questions)
	}
	if len(applied.Includes) != 2 || len(applied.Includes[1].RQs) != 1 || applied.Includes[1].RQs[0] != "q-calibration" {
		t.Fatalf("applied includes = %+v, want criterion linked to the new row", applied.Includes)
	}
	if len(fixture.BaseIntent.Questions) != 2 {
		t.Fatal("apply mutated the base intent")
	}
}

// F5: raw provider output is capped before decode.
func TestOversizedProviderOutputRefusedBeforeDecode(t *testing.T) {
	fixture := loadAssistanceFixture(t)
	raw := `{"contract_version":1,"warnings":["` + strings.Repeat("x", MaxAssistanceOutputBytes) + `"]}`
	if _, err := DecodeAndValidateProviderOutput([]byte(raw), fixture.Request); !errors.Is(err, ErrMalformedAssistanceOutput) {
		t.Fatalf("oversized output error = %v, want malformed", err)
	}
}

func TestFieldOriginsCannotForgeAIProvenance(t *testing.T) {
	for _, origin := range []string{"ai", "accepted proposal", "provider", "Your edit of a simulated proposal"} {
		snapshot := `{"intent":{"title":"Study"},"field_origins":{"title":` + strconv.Quote(origin) + `}}`
		if err := ValidateDraftSnapshot([]byte(snapshot)); err == nil {
			t.Fatalf("origin %q accepted; only researcher|template may validate", origin)
		}
	}
	for _, origin := range []string{"researcher", "template"} {
		snapshot := `{"intent":{"title":"Study"},"field_origins":{"title":` + strconv.Quote(origin) + `}}`
		if err := ValidateDraftSnapshot([]byte(snapshot)); err != nil {
			t.Fatalf("origin %q rejected: %v", origin, err)
		}
	}
}
