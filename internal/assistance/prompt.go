package assistance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"app/internal/inception"
)

// PromptVersion is the server-owned version of the assistance prompt. It is
// recorded on every run that renders this prompt, including pasted-response
// imports: the prompt the researcher copies and the prompt a configured
// provider receives are the same contract.
const PromptVersion = "assistance-prompt-v2"

// Prompt is one rendered prompt with the template version that produced it.
// Its JSON shape is the render-only HTTP response: {"prompt":...,"version":...}.
type Prompt struct {
	Text    string `json:"prompt"`
	Version string `json:"version"`
}

// DraftContext is the saved draft revision a prompt renders: the revision
// number and the native intent whose field values appear in the prompt.
type DraftContext struct {
	Revision int
	Intent   inception.Intent
}

// BuildPrompt renders the assistance prompt for one validated request and the
// saved draft it was built from. It is deterministic: the same request and
// draft always produce the same text. It carries no credentials - only the
// brief, requested fields, question rows, evidence IDs and draft values.
func BuildPrompt(request inception.AssistanceRequest, draft DraftContext) (Prompt, error) {
	if err := request.Validate(); err != nil {
		return Prompt{}, err
	}
	example, err := renderPromptExample(exampleConceptIndex(draft.Intent, request), request.EvidenceIDs)
	if err != nil {
		return Prompt{}, err
	}
	brief := strings.TrimSpace(request.Brief)
	if brief == "" {
		brief = "(no brief entered)"
	}
	lines := []string{
		fmt.Sprintf("You are helping draft a Systematic (PRISMA_SLR) review protocol. Prompt template: %s.", PromptVersion),
		"Use ONLY the brief and saved draft below. Output ONLY a JSON object matching the schema at the end — no prose outside the JSON.",
		"",
		"## Research brief",
		brief,
		"",
		fmt.Sprintf("## Current saved draft (revision %d)", draft.Revision),
		"Research questions:",
	}
	lines = append(lines, questionLines(request, draft.Intent.Questions)...)
	lines = append(lines, "Inclusion criteria:")
	lines = append(lines, criterionLines(draft.Intent.Includes)...)
	lines = append(lines, "Exclusion criteria:")
	lines = append(lines, criterionLines(draft.Intent.Excludes)...)
	lines = append(lines, "Search concepts:")
	lines = append(lines, conceptLines(draft.Intent.Concepts)...)
	lines = append(lines,
		"Language scope (current): "+languageText(draft.Intent.LanguageScope),
		"",
		"## Rules",
		evidenceRule(request.EvidenceIDs),
		"- Do not claim that any search was run, is complete, or returned any number of results or records. Nexus Scholar has not run a search.",
		lockedRule(request.LockedFields),
		"- Selected fields (the only fields you may propose changes to): "+fieldNames(request.SelectedFields)+".",
		"- Scope decisions stay with the researcher: for example whether registration-only papers count is a clarification to ask (as above), never a decision to make in a proposal.",
		"- Each proposal needs a concise rationale grounded in the brief. Put anything uncertain in assumptions or clarifications, not in the rationale as fact.",
		"- Criterion proposals must link maps_to_rqs to the question row_ids listed above. Question proposals must keep the target row_id.",
		"",
		"## Output schema (contract_version 1)",
		`Top level: {"contract_version":1,"clarifications":[string],"warnings":[string],"proposals":[proposal]}`,
		`proposal: {"id":string,"operation":string,"target":{"field":string,"row_id"?:string,"index"?:number},"value":object,"rationale":string,"assumptions"?:[string],"evidence_ids"?:[string]}`,
		"Allowed operations (operation -> target -> value shape, exactly one value field):",
		`- set_title -> target {"field":"title"} -> value {"title":string}`,
		fmt.Sprintf(`- set_question -> target {"field":"research_questions","row_id":"<existing row_id, e.g. %s>"} -> value {"question":{"row_id":"<same row_id>","text":string,"target_facet":string,"required_evidence_type":string,"synthesis_type":string|null}}`, firstRowID(request, draft.Intent.Questions)),
		`- add_question -> target {"field":"research_questions"} -> value {"question":{"row_id":"<new unique id>","text":string,"target_facet":string,"required_evidence_type":string,"synthesis_type":string|null}}`,
		`- set_inclusion_criterion -> target {"field":"inclusion_criteria","index":number} -> value {"criterion":{"criterion":string,"maps_to_rqs":[row_id],"reason_category":string|null}}`,
		`- add_inclusion_criterion -> target {"field":"inclusion_criteria"} -> value {"criterion":{"criterion":string,"maps_to_rqs":[row_id],"reason_category":string|null}}`,
		`- set_exclusion_criterion -> target {"field":"exclusion_criteria","index":number} -> value {"criterion":{"criterion":string,"maps_to_rqs":[row_id],"reason_category":string|null}}`,
		`- add_exclusion_criterion -> target {"field":"exclusion_criteria"} -> value {"criterion":{"criterion":string,"maps_to_rqs":[row_id],"reason_category":string|null}}`,
		`- add_concept -> target {"field":"core_concepts"} -> value {"concept":{"concept":string,"synonyms":[string],"boolean_operator":"AND"|"OR"}}`,
		`- replace_concept -> target {"field":"core_concepts","index":number} -> value {"concept":{"concept":string,"synonyms":[string],"boolean_operator":"AND"|"OR"}}`,
		fmt.Sprintf(`- add_concept_term -> target {"field":"core_concepts","index":%d} -> value {"term":string}`, exampleConceptIndex(draft.Intent, request)),
		`- set_language_scope -> target {"field":"language_scope"} -> value {"language_scope":{"mode":"unrestricted"}} or {"language_scope":{"mode":"restricted","languages":[string]}}`,
		"",
		"## Limits",
		fmt.Sprintf("- At most %d proposals, %d clarifications, %d warnings, %d assumptions per proposal and %d evidence IDs per proposal; at most %d characters per text value (%d per term) and %d KiB of JSON output.",
			inception.MaxAssistanceProposals, inception.MaxAssistanceClarifications, inception.MaxAssistanceWarnings,
			inception.MaxAssistanceAssumptions, inception.MaxProposalEvidenceIDs, inception.MaxAssistanceTextRunes,
			inception.MaxAssistanceTermRunes, inception.MaxAssistanceOutputBytes>>10),
		"",
		"## Minimal example (shape only — replace every value with suggestions grounded in the brief above)",
		"```json",
		example,
		"```",
	)
	return Prompt{Text: strings.Join(lines, "\n"), Version: PromptVersion}, nil
}

func firstRowID(request inception.AssistanceRequest, questions []inception.Question) string {
	if len(request.QuestionRowIDs) > 0 {
		return request.QuestionRowIDs[0]
	}
	for _, question := range questions {
		if strings.TrimSpace(question.RowID) != "" {
			return question.RowID
		}
	}
	return "q-example"
}

func exampleConceptIndex(draft inception.Intent, request inception.AssistanceRequest) int {
	concepts := len(draft.Concepts)
	if concepts == 0 {
		// The request can name concept targets even when the draft context was
		// not supplied; never point the example at a row that cannot exist.
		for _, ref := range request.SelectedFields {
			if ref.Field == inception.FieldCoreConcepts && ref.Index != nil && *ref.Index > 0 {
				return *ref.Index
			}
		}
	}
	if concepts > 1 {
		return 1
	}
	return 0
}

func questionLines(request inception.AssistanceRequest, questions []inception.Question) []string {
	byID := make(map[string]inception.Question, len(questions))
	for _, question := range questions {
		byID[question.RowID] = question
	}
	ids := request.QuestionRowIDs
	if len(ids) == 0 {
		ids = make([]string, 0, len(questions))
		for _, question := range questions {
			ids = append(ids, question.RowID)
		}
	}
	if len(ids) == 0 {
		return []string{"- (none saved yet)"}
	}
	lines := make([]string, 0, len(ids))
	for _, id := range ids {
		question, ok := byID[id]
		if !ok {
			lines = append(lines, fmt.Sprintf("- row_id %q: (no saved text)", id))
			continue
		}
		line := fmt.Sprintf("- row_id %q: %s", question.RowID, question.Text)
		if question.Facet != "" {
			line += " (target_facet: " + question.Facet + ")"
		}
		if question.Evidence != "" {
			line += " (required_evidence_type: " + question.Evidence + ")"
		}
		lines = append(lines, line)
	}
	return lines
}

func criterionLines(criteria []inception.Criterion) []string {
	if len(criteria) == 0 {
		return []string{"- (none saved yet)"}
	}
	lines := make([]string, 0, len(criteria))
	for i, criterion := range criteria {
		mapped := strings.Join(criterion.RQs, ", ")
		if mapped == "" {
			mapped = "none"
		}
		lines = append(lines, fmt.Sprintf("- index %d: %s (maps_to_rqs: %s)", i, criterion.Text, mapped))
	}
	return lines
}

func conceptLines(concepts []inception.Concept) []string {
	if len(concepts) == 0 {
		return []string{"- (none saved yet)"}
	}
	lines := make([]string, 0, len(concepts))
	for i, concept := range concepts {
		line := fmt.Sprintf("- index %d: %s", i, concept.Text)
		if synonyms := joinedLines(concept.Synonyms); synonyms != "" {
			line += fmt.Sprintf(" (synonyms: %s)", strings.Join(strings.Split(synonyms, "\n"), ", "))
		}
		if concept.Operator != nil && strings.TrimSpace(*concept.Operator) != "" {
			line += " (operator: " + *concept.Operator + ")"
		}
		lines = append(lines, line)
	}
	return lines
}

func languageText(scope *inception.LanguageScope) string {
	if scope == nil {
		return "Not set (template default)"
	}
	if scope.Mode == "unrestricted" {
		return "No language restriction (unrestricted)"
	}
	languages := strings.Join(scope.Languages, ", ")
	if languages == "" {
		languages = "(no languages listed)"
	}
	return "Restricted: " + languages
}

// joinedLines mirrors the panel's lines(): drop blank entries, join with a
// newline.
func joinedLines(values []string) string {
	kept := make([]string, 0, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			kept = append(kept, value)
		}
	}
	return strings.Join(kept, "\n")
}

func fieldNameList(refs []inception.FieldRef) []string {
	seen := make(map[string]bool, len(refs))
	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		if seen[ref.Field] {
			continue
		}
		seen[ref.Field] = true
		names = append(names, ref.Field)
	}
	return names
}

func fieldNames(refs []inception.FieldRef) string {
	return strings.Join(fieldNameList(refs), ", ")
}

func lockedRule(locks []inception.FieldRef) string {
	if len(locks) == 0 {
		return "- No fields are locked. language_scope currently has no explicit researcher choice; you may propose set_language_scope, but the researcher decides."
	}
	names := fieldNameList(locks)
	if len(names) == 1 {
		return fmt.Sprintf("- Locked fields: %s is LOCKED by the researcher. Do NOT propose any change to %s.", names[0], names[0])
	}
	return fmt.Sprintf("- Locked fields: %s are LOCKED by the researcher. Do NOT propose any change to a locked field.", strings.Join(names, ", "))
}

func evidenceRule(ids []string) string {
	switch len(ids) {
	case 0:
		return "- Evidence: no evidence IDs are available for this request. Omit evidence_ids and do not invent evidence IDs, citations, or results."
	case 1:
		return fmt.Sprintf("- Evidence: the only evidence ID you may cite is %q, which stands for the brief above. Use it in evidence_ids only as shown in the example. Do not invent other evidence IDs, citations, or results.", ids[0])
	default:
		quoted := make([]string, 0, len(ids))
		for _, id := range ids {
			quoted = append(quoted, fmt.Sprintf("%q", id))
		}
		return fmt.Sprintf("- Evidence: the only evidence IDs you may cite are %s, which stand for the brief above. Use them in evidence_ids only as shown in the example. Do not invent other evidence IDs, citations, or results.", strings.Join(quoted, ", "))
	}
}

type promptExampleEnvelope struct {
	ContractVersion int                     `json:"contract_version"`
	Clarifications  []string                `json:"clarifications"`
	Warnings        []string                `json:"warnings"`
	Proposals       []promptExampleProposal `json:"proposals"`
}

type promptExampleProposal struct {
	ID          string              `json:"id"`
	Operation   string              `json:"operation"`
	Target      promptExampleTarget `json:"target"`
	Value       promptExampleValue  `json:"value"`
	Rationale   string              `json:"rationale"`
	Assumptions []string            `json:"assumptions"`
	EvidenceIDs []string            `json:"evidence_ids"`
}

type promptExampleTarget struct {
	Field string `json:"field"`
	Index int    `json:"index"`
}

type promptExampleValue struct {
	Term string `json:"term"`
}

func renderPromptExample(conceptIndex int, evidenceIDs []string) (string, error) {
	evidence := []string{}
	if len(evidenceIDs) > 0 {
		evidence = []string{evidenceIDs[0]}
	}
	example := promptExampleEnvelope{
		ContractVersion: inception.AssistanceContractVersion,
		Clarifications:  []string{"Should registration-only papers without an evaluation count as contextual evidence, or only as background?"},
		Warnings:        []string{},
		Proposals: []promptExampleProposal{{
			ID:        "prov-1",
			Operation: inception.OpAddConceptTerm,
			Target:    promptExampleTarget{Field: inception.FieldCoreConcepts, Index: conceptIndex},
			Value:     promptExampleValue{Term: "example synonym (replace with your suggestion)"},
			Rationale: "One sentence explaining why this change helps, based only on the brief above.",
			Assumptions: []string{
				"An explicit assumption, if any.",
			},
			EvidenceIDs: evidence,
		}},
	}
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(example); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buffer.String(), "\n"), nil
}
