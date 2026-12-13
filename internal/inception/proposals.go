package inception

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

// This file pins the M0 native assistance contract for the Systematic
// template only. There is no provider, persistence, route, or UI in M0;
// M1 builds the run/decision workflow inside a workspace transaction on
// top of these shapes. Providers propose typed operations against native
// draft fields; the server validates, determines materiality, and alone
// decides eligibility. Arbitrary JSON Patch is never accepted.
//
// Prototype-to-native mapping (the chat prototype is a visual baseline):
//
//	prototype question text      -> intent.research_questions[].text with a
//	                                stable row_id; target_facet and
//	                                required_evidence_type are native fields
//	                                the prototype does not carry.
//	prototype criteria text      -> intent inclusion/exclusion criteria.
//	                                The prototype's single text splits into
//	                                the two native lists; every criterion
//	                                links back via maps_to_rqs to question
//	                                row_ids. Unlinked or dangling links are
//	                                refused at apply/compile time.
//	concepts lines ("a OR b")    -> intent.core_concepts[]: one concept per
//	                                group, synonyms within the group.
//	prototype language           -> intent.language_scope. "Unrestricted"
//	                                means an explicit researcher choice of
//	                                {"mode":"unrestricted"}, never the
//	                                template default: PRISMA_SLR v1 defaults
//	                                to English-only restricted, so an unset
//	                                scope must show that inherited default
//	                                from the preview, not "no restriction".
//
// Server-owned provenance (planned M1 persistence, not M0 storage): the
// workspace database gains separate tables assistance_runs
// (run_id, draft_id, base_revision, provider, model, prompt_version,
// input digest, status) and assistance_proposals/proposal_decisions
// (proposal_id, run_id, provider-local id, operation, target, validated
// candidate value, rationale, assumptions, evidence ids, material flag,
// decision, edited value, applied_revision). Those rows are written only
// inside the server transaction that applies a decision command, so a
// client cannot forge an accepted-AI origin by submitting strings in the
// draft snapshot. The snapshot's field_origins stay exactly the existing
// researcher|template vocabulary and remain readable unchanged.
const AssistanceContractVersion = 1

const (
	MaxAssistanceBriefRunes     = 8000
	MaxAssistanceTextRunes      = 2000
	MaxAssistanceTermRunes      = 500
	MaxAssistanceProposals      = 20
	MaxAssistanceClarifications = 5
	MaxAssistanceWarnings       = 10
	MaxAssistanceAssumptions    = 5
	MaxAssistanceEvidenceIDs    = 50
	MaxProposalEvidenceIDs      = 10
	MaxQuestionRowIDs           = 64
	MaxConceptSynonyms          = 20
	// MaxAssistanceOutputBytes caps raw provider output at ingest,
	// before any decode, so an oversized body is never parsed.
	MaxAssistanceOutputBytes = 512 << 10
)

const (
	FieldTitle             = "title"
	FieldResearchQuestions = "research_questions"
	FieldInclusionCriteria = "inclusion_criteria"
	FieldExclusionCriteria = "exclusion_criteria"
	FieldCoreConcepts      = "core_concepts"
	FieldLanguageScope     = "language_scope"
)

const (
	OpSetTitle              = "set_title"
	OpSetQuestion           = "set_question"
	OpAddQuestion           = "add_question"
	OpSetInclusionCriterion = "set_inclusion_criterion"
	OpAddInclusionCriterion = "add_inclusion_criterion"
	OpSetExclusionCriterion = "set_exclusion_criterion"
	OpAddExclusionCriterion = "add_exclusion_criterion"
	OpAddConcept            = "add_concept"
	OpReplaceConcept        = "replace_concept"
	OpAddConceptTerm        = "add_concept_term"
	OpSetLanguageScope      = "set_language_scope"
)

const (
	ProposalEligible = "eligible"
	ProposalBlocked  = "blocked"

	DecisionAccept         = "accept"
	DecisionAcceptWithEdit = "accept_with_edit"
	DecisionDismiss        = "dismiss"
)

const (
	IssueUnknownOperation  = "unknown_operation"
	IssueInvalidTarget     = "invalid_target"
	IssueInvalidValue      = "invalid_value"
	IssueUnknownEvidence   = "unknown_evidence"
	IssueUnsupportedClaim  = "unsupported_claim"
	IssueUnselectedField   = "unselected_field"
	IssueDuplicateProposal = "duplicate_proposal"
	IssueMalformedProposal = "malformed_proposal"
)

var (
	ErrMalformedAssistanceOutput = errors.New("malformed assistance output")
	ErrStaleBaseRevision         = errors.New("stale base revision")
	ErrProposalBlocked           = errors.New("proposal blocked")
)

// FieldRef addresses a native draft field, optionally one stable question
// row or one positional criterion/concept within a pinned base revision.
// A ref without row/index addresses the whole collection. Locks use the
// same shape, so a parent-collection lock covers replacement, deletion,
// and reordering of every row it contains.
type FieldRef struct {
	Field string `json:"field"`
	RowID string `json:"row_id,omitempty"`
	Index *int   `json:"index,omitempty"`
}

func (r FieldRef) key() string {
	index := -1
	if r.Index != nil {
		index = *r.Index
	}
	return fmt.Sprintf("%s|%s|%d", r.Field, r.RowID, index)
}

// AssistanceRequest is the versioned, server-built request sent to a
// provider. SelectedFields bounds what may be proposed; LockedFields are
// researcher decisions the provider must not touch; EvidenceIDs are the
// only verified sources a proposal may cite; QuestionRowIDs are the stable
// question ids of the base revision, used to check criterion links.
type AssistanceRequest struct {
	ContractVersion int        `json:"contract_version"`
	DraftID         string     `json:"draft_id"`
	BaseRevision    int        `json:"base_revision"`
	TemplateID      string     `json:"template_id"`
	TemplateVersion int        `json:"template_version"`
	Brief           string     `json:"brief"`
	SelectedFields  []FieldRef `json:"selected_fields"`
	LockedFields    []FieldRef `json:"locked_fields,omitempty"`
	EvidenceIDs     []string   `json:"evidence_ids,omitempty"`
	QuestionRowIDs  []string   `json:"question_row_ids,omitempty"`
}

// ProposalValue is the typed candidate for an operation. Exactly the field
// matching the operation must be set; there is no arbitrary patch payload.
type ProposalValue struct {
	Title         *string        `json:"title,omitempty"`
	Question      *Question      `json:"question,omitempty"`
	Criterion     *Criterion     `json:"criterion,omitempty"`
	Concept       *Concept       `json:"concept,omitempty"`
	Term          *string        `json:"term,omitempty"`
	LanguageScope *LanguageScope `json:"language_scope,omitempty"`
}

// Proposal is the provider-facing proposal shape. Its ID is a
// provider-local label; the server assigns the authoritative proposal ID
// on ingest (M1). Materiality is never provider-supplied: the server
// derives it from the operation and affected fields.
type Proposal struct {
	ID          string        `json:"id"`
	Operation   string        `json:"operation"`
	Target      FieldRef      `json:"target"`
	Value       ProposalValue `json:"value"`
	Rationale   string        `json:"rationale"`
	Assumptions []string      `json:"assumptions,omitempty"`
	EvidenceIDs []string      `json:"evidence_ids,omitempty"`
}

// ProviderOutput is the versioned provider envelope.
type ProviderOutput struct {
	ContractVersion int        `json:"contract_version"`
	Clarifications  []string   `json:"clarifications,omitempty"`
	Warnings        []string   `json:"warnings,omitempty"`
	Proposals       []Proposal `json:"proposals,omitempty"`
}

// AssessedProposal is a Proposal after server validation: Material is
// server-determined, and Status is eligible or blocked (locked). Invalid
// proposals never appear here; they are reported as ProposalIssues.
type AssessedProposal struct {
	Proposal
	Material    bool   `json:"material"`
	Status      string `json:"status"`
	BlockReason string `json:"block_reason,omitempty"`
}

type ProposalIssue struct {
	Index      int    `json:"index"`
	ProposalID string `json:"proposal_id,omitempty"`
	Code       string `json:"code"`
	Field      string `json:"field,omitempty"`
	Message    string `json:"message"`
}

type ValidatedAssistanceOutput struct {
	ContractVersion int                `json:"contract_version"`
	Clarifications  []string           `json:"clarifications,omitempty"`
	Warnings        []string           `json:"warnings,omitempty"`
	Proposals       []AssessedProposal `json:"proposals"`
	Issues          []ProposalIssue    `json:"issues,omitempty"`
}

type ProposalDecision struct {
	ProposalID string `json:"proposal_id"`
	Action     string `json:"action"`
	// EditedValue is required exactly for accept_with_edit and must match
	// the original proposal's typed value shape. The decision stays linked
	// to the original proposal ID.
	EditedValue *ProposalValue `json:"edited_value,omitempty"`
}

// DecisionCommand records one decision per proposal against an expected
// base revision. In M1 an accepted command applies atomically and creates
// exactly one new draft revision together with its provenance rows.
type DecisionCommand struct {
	ContractVersion  int                `json:"contract_version"`
	DraftID          string             `json:"draft_id"`
	BaseRevision     int                `json:"base_revision"`
	RunID            string             `json:"run_id"`
	Decisions        []ProposalDecision `json:"decisions"`
	DismissRemaining bool               `json:"dismiss_remaining,omitempty"`
}

// ProposalProvenance is the server-owned record shape planned for M1. It
// is written by the server transaction only; clients never submit it.
type ProposalProvenance struct {
	ProposalID      string `json:"proposal_id"`
	RunID           string `json:"run_id"`
	Provider        string `json:"provider"`
	Model           string `json:"model"`
	PromptVersion   string `json:"prompt_version"`
	BaseRevision    int    `json:"base_revision"`
	Decision        string `json:"decision"`
	AppliedRevision int    `json:"applied_revision,omitempty"`
}

type operationSpec struct {
	field    string
	value    string // which ProposalValue field the operation carries
	material bool
	locator  string // none, row, index
}

var operationSpecs = map[string]operationSpec{
	OpSetTitle:              {FieldTitle, "title", false, "none"},
	OpSetQuestion:           {FieldResearchQuestions, "question", true, "row"},
	OpAddQuestion:           {FieldResearchQuestions, "question", true, "none"},
	OpSetInclusionCriterion: {FieldInclusionCriteria, "criterion", true, "index"},
	OpAddInclusionCriterion: {FieldInclusionCriteria, "criterion", true, "none"},
	OpSetExclusionCriterion: {FieldExclusionCriteria, "criterion", true, "index"},
	OpAddExclusionCriterion: {FieldExclusionCriteria, "criterion", true, "none"},
	OpAddConcept:            {FieldCoreConcepts, "concept", true, "none"},
	OpReplaceConcept:        {FieldCoreConcepts, "concept", true, "index"},
	OpAddConceptTerm:        {FieldCoreConcepts, "term", true, "index"},
	OpSetLanguageScope:      {FieldLanguageScope, "language_scope", true, "none"},
}

var assistanceFields = map[string]bool{
	FieldTitle: true, FieldResearchQuestions: true, FieldInclusionCriteria: true,
	FieldExclusionCriteria: true, FieldCoreConcepts: true, FieldLanguageScope: true,
}

// MaterialForOperation reports the server-determined materiality of an
// operation. Term/operator, question, criterion, and language changes can
// alter which literature is retrieved or included, so they are material
// and need individual decisions; title wording alone is not.
func MaterialForOperation(op string) bool {
	spec, ok := operationSpecs[op]
	return ok && spec.material
}

func decodeStrict[T any](raw []byte, target *T) error {
	if !utf8.Valid(raw) {
		return invalid("assistance", "must be UTF-8 JSON")
	}
	if err := uniqueJSON(json.NewDecoder(bytes.NewReader(raw))); err != nil {
		return invalid("assistance", err.Error())
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return invalid("assistance", err.Error())
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return invalid("assistance", "expected one JSON object")
	}
	return nil
}

func boundedText(s string, max int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= max
}

func validateFieldRef(ref FieldRef) error {
	if !assistanceFields[ref.Field] {
		return invalid("field", "unknown assistance field "+ref.Field)
	}
	if ref.RowID != "" && ref.Field != FieldResearchQuestions {
		return invalid("row_id", "row_id targets research questions only")
	}
	if utf8.RuneCountInString(ref.RowID) > 200 {
		return invalid("row_id", "row_id is too long")
	}
	// Only question rows have stable ids in the native snapshot; criteria
	// and concepts are addressed positionally within the base revision,
	// which the stale-revision check pins.
	if ref.Index != nil {
		switch ref.Field {
		case FieldInclusionCriteria, FieldExclusionCriteria, FieldCoreConcepts:
		default:
			return invalid("index", "index is not valid for field "+ref.Field)
		}
		if *ref.Index < 0 {
			return invalid("index", "index must not be negative")
		}
	}
	return nil
}

func validateFieldRefs(refs []FieldRef, name string) error {
	seen := map[string]bool{}
	for _, ref := range refs {
		if err := validateFieldRef(ref); err != nil {
			return invalid(name, err.(*Invalid).Message)
		}
		if seen[ref.key()] {
			return invalid(name, "duplicate field reference "+ref.key())
		}
		seen[ref.key()] = true
	}
	return nil
}

func (r AssistanceRequest) Validate() error {
	if r.ContractVersion != AssistanceContractVersion {
		return invalid("contract_version", "unsupported assistance contract version")
	}
	if strings.TrimSpace(r.DraftID) == "" || utf8.RuneCountInString(r.DraftID) > 200 {
		return invalid("draft_id", "draft ID is required")
	}
	if r.BaseRevision < 1 {
		return invalid("base_revision", "positive base revision required")
	}
	// Native drafts are pinned to Systematic PRISMA_SLR v1; Scoping and
	// Rapid have no native approval contract yet.
	if r.TemplateID != "PRISMA_SLR" || r.TemplateVersion != 1 {
		return invalid("template_id", "assistance requires the pinned Systematic template PRISMA_SLR version 1")
	}
	if utf8.RuneCountInString(r.Brief) > MaxAssistanceBriefRunes {
		return invalid("brief", "brief exceeds the assistance size bound")
	}
	if len(r.SelectedFields) == 0 {
		return invalid("selected_fields", "at least one selected field is required")
	}
	if err := validateFieldRefs(r.SelectedFields, "selected_fields"); err != nil {
		return err
	}
	if err := validateFieldRefs(r.LockedFields, "locked_fields"); err != nil {
		return err
	}
	if len(r.EvidenceIDs) > MaxAssistanceEvidenceIDs {
		return invalid("evidence_ids", "too many evidence IDs")
	}
	seenEvidence := map[string]bool{}
	for _, id := range r.EvidenceIDs {
		if !boundedText(id, 200) || seenEvidence[id] {
			return invalid("evidence_ids", "evidence IDs must be nonempty and unique")
		}
		seenEvidence[id] = true
	}
	if len(r.QuestionRowIDs) > MaxQuestionRowIDs {
		return invalid("question_row_ids", "too many question row IDs")
	}
	seenQuestions := map[string]bool{}
	for _, id := range r.QuestionRowIDs {
		if !boundedText(id, 200) || seenQuestions[id] {
			return invalid("question_row_ids", "question row IDs must be nonempty and unique")
		}
		seenQuestions[id] = true
	}
	return nil
}

func DecodeAssistanceRequest(raw []byte) (AssistanceRequest, error) {
	var req AssistanceRequest
	if err := decodeStrict(raw, &req); err != nil {
		return req, err
	}
	return req, req.Validate()
}

func (r AssistanceRequest) questionIDSet() map[string]bool {
	ids := make(map[string]bool, len(r.QuestionRowIDs))
	for _, id := range r.QuestionRowIDs {
		ids[id] = true
	}
	return ids
}

func (r AssistanceRequest) evidenceIDSet() map[string]bool {
	ids := make(map[string]bool, len(r.EvidenceIDs))
	for _, id := range r.EvidenceIDs {
		ids[id] = true
	}
	return ids
}

func (r AssistanceRequest) selects(field string) bool {
	for _, ref := range r.SelectedFields {
		if ref.Field == field {
			return true
		}
	}
	return false
}

// LockBlocks reports whether any lock covers the target. A collection lock
// (no row/index) blocks every operation on the field, including parent
// replacement; a row/index lock blocks operations addressing that row,
// while appending a new row does not touch it.
func LockBlocks(locks []FieldRef, target FieldRef) bool {
	for _, lock := range locks {
		if lock.Field != target.Field {
			continue
		}
		if lock.RowID != "" && lock.RowID != target.RowID {
			continue
		}
		if lock.Index != nil && (target.Index == nil || *lock.Index != *target.Index) {
			continue
		}
		return true
	}
	return false
}

var unsupportedClaimPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bsearch (is )?(complete|completed|finished)\b`),
	regexp.MustCompile(`(?i)\bsearch (has been )?(run|executed|performed)\b`),
	regexp.MustCompile(`(?i)\b\d[\d,]*\s+(results|records|hits)\b`),
	regexp.MustCompile(`(?i)\b(results|records) found\b`),
}

var evidenceTokenPattern = regexp.MustCompile(`\bev-[A-Za-z0-9][A-Za-z0-9-]*\b`)

// hasUnsupportedClaim detects execution claims that no input evidence can
// support. A claim that a search ran or returned N results is invalid in
// its own right: inception proposals never create search evidence.
func hasUnsupportedClaim(texts []string, evidence map[string]bool) bool {
	for _, text := range texts {
		for _, pattern := range unsupportedClaimPatterns {
			if pattern.MatchString(text) {
				return true
			}
		}
		for _, token := range evidenceTokenPattern.FindAllString(text, -1) {
			if !evidence[token] {
				return true
			}
		}
	}
	return false
}

func validateQuestion(q Question, known map[string]bool, adding bool) *Invalid {
	if !boundedText(q.Text, MaxAssistanceTextRunes) || !boundedText(q.Facet, MaxAssistanceTextRunes) || !boundedText(q.Evidence, MaxAssistanceTextRunes) {
		return &Invalid{"value.question", "question requires text, target facet, and evidence type within bounds"}
	}
	if q.Synthesis != nil && !boundedText(*q.Synthesis, MaxAssistanceTextRunes) {
		return &Invalid{"value.question", "synthesis type exceeds bounds"}
	}
	if adding {
		if strings.TrimSpace(q.RowID) == "" {
			return &Invalid{"value.question.row_id", "an added question requires a stable row_id"}
		}
		if known[q.RowID] {
			return &Invalid{"value.question.row_id", "added question row_id already exists"}
		}
	}
	return nil
}

func validateCriterion(c Criterion, known map[string]bool) *Invalid {
	if !boundedText(c.Text, MaxAssistanceTextRunes) {
		return &Invalid{"value.criterion", "criterion text is required within bounds"}
	}
	if c.Reason != nil && !boundedText(*c.Reason, MaxAssistanceTextRunes) {
		return &Invalid{"value.criterion", "reason category exceeds bounds"}
	}
	seen := map[string]bool{}
	for _, id := range c.RQs {
		if !known[id] || seen[id] {
			return &Invalid{"value.criterion.maps_to_rqs", "criterion links must reference known question row IDs exactly once"}
		}
		seen[id] = true
	}
	return nil
}

func validateConcept(c Concept) *Invalid {
	if !boundedText(c.Text, MaxAssistanceTermRunes) {
		return &Invalid{"value.concept", "concept text is required within bounds"}
	}
	if c.Operator != nil && !allowed(*c.Operator, "AND", "OR") {
		return &Invalid{"value.concept", "concept operator must be AND or OR"}
	}
	if len(c.Synonyms) > MaxConceptSynonyms {
		return &Invalid{"value.concept", "too many synonyms"}
	}
	for _, s := range c.Synonyms {
		if !boundedText(s, MaxAssistanceTermRunes) {
			return &Invalid{"value.concept", "synonyms must be nonempty within bounds"}
		}
	}
	return nil
}

// validateProposalValue checks the typed candidate for an operation.
// Criterion links resolve against known (the base revision's question row
// IDs plus questions validly added by the same batch), while an added
// question is checked against existingQuestions (the base row IDs plus
// additions already accepted earlier in the batch) — never against a set
// that already contains its own row_id.
func validateProposalValue(op string, target FieldRef, value ProposalValue, known, existingQuestions map[string]bool) *Invalid {
	spec := operationSpecs[op]
	setCount := 0
	for _, present := range []bool{
		value.Title != nil, value.Question != nil, value.Criterion != nil,
		value.Concept != nil, value.Term != nil, value.LanguageScope != nil,
	} {
		if present {
			setCount++
		}
	}
	if setCount != 1 {
		return &Invalid{"value", "exactly one typed candidate value is required"}
	}
	switch spec.value {
	case "title":
		if value.Title == nil || !boundedText(*value.Title, MaxAssistanceTextRunes) {
			return &Invalid{"value.title", "title is required within bounds"}
		}
	case "question":
		if value.Question == nil {
			return &Invalid{"value.question", "question value is required"}
		}
		if inv := validateQuestion(*value.Question, existingQuestions, op == OpAddQuestion); inv != nil {
			return inv
		}
		if op == OpSetQuestion && value.Question.RowID != "" && value.Question.RowID != target.RowID {
			return &Invalid{"value.question.row_id", "candidate row_id must match the target row"}
		}
	case "criterion":
		if value.Criterion == nil {
			return &Invalid{"value.criterion", "criterion value is required"}
		}
		if inv := validateCriterion(*value.Criterion, known); inv != nil {
			return inv
		}
	case "concept":
		if value.Concept == nil {
			return &Invalid{"value.concept", "concept value is required"}
		}
		if inv := validateConcept(*value.Concept); inv != nil {
			return inv
		}
	case "term":
		if value.Term == nil || !boundedText(*value.Term, MaxAssistanceTermRunes) {
			return &Invalid{"value.term", "term is required within bounds"}
		}
	case "language_scope":
		if value.LanguageScope == nil {
			return &Invalid{"value.language_scope", "language scope value is required"}
		}
		if _, err := validateLanguageScope(*value.LanguageScope, "researcher"); err != nil {
			return &Invalid{"value.language_scope", "invalid language scope"}
		}
	}
	return nil
}

func validateTarget(op string, target FieldRef) *Invalid {
	spec := operationSpecs[op]
	if target.Field != spec.field {
		return &Invalid{"target.field", "target field does not match the operation"}
	}
	if err := validateFieldRef(target); err != nil {
		return &Invalid{"target", err.(*Invalid).Message}
	}
	switch spec.locator {
	case "row":
		if target.RowID == "" {
			return &Invalid{"target.row_id", "operation requires a target question row_id"}
		}
	case "index":
		if target.Index == nil {
			return &Invalid{"target.index", "operation requires a target index"}
		}
	case "none":
		if target.RowID != "" || target.Index != nil {
			return &Invalid{"target", "operation does not address an existing row"}
		}
	}
	return nil
}

// DecodeAndValidateProviderOutput strictly decodes the provider envelope.
// Envelope failures (bad JSON, unknown top-level fields, wrong contract
// version, oversized lists) are malformed and return
// ErrMalformedAssistanceOutput. Individual proposals are validated
// separately: an invalid proposal becomes a ProposalIssue and creates no
// proposal, while valid siblings in the same batch are retained. Locked
// proposals are retained as blocked and can never be applied.
func DecodeAndValidateProviderOutput(raw []byte, req AssistanceRequest) (ValidatedAssistanceOutput, error) {
	var out ValidatedAssistanceOutput
	// F5: cap raw provider output bytes before decode at this ingest boundary.
	if len(raw) > MaxAssistanceOutputBytes {
		return out, fmt.Errorf("%w: provider output exceeds %d bytes", ErrMalformedAssistanceOutput, MaxAssistanceOutputBytes)
	}
	if err := req.Validate(); err != nil {
		return out, err
	}
	var envelope struct {
		ContractVersion *int              `json:"contract_version"`
		Clarifications  []string          `json:"clarifications,omitempty"`
		Warnings        []string          `json:"warnings,omitempty"`
		Proposals       []json.RawMessage `json:"proposals,omitempty"`
	}
	if err := decodeStrict(raw, &envelope); err != nil {
		return out, fmt.Errorf("%w: %v", ErrMalformedAssistanceOutput, err)
	}
	if envelope.ContractVersion == nil || *envelope.ContractVersion != AssistanceContractVersion {
		return out, fmt.Errorf("%w: unsupported or missing contract_version", ErrMalformedAssistanceOutput)
	}
	if len(envelope.Clarifications) > MaxAssistanceClarifications || len(envelope.Warnings) > MaxAssistanceWarnings || len(envelope.Proposals) > MaxAssistanceProposals {
		return out, fmt.Errorf("%w: provider output exceeds size bounds", ErrMalformedAssistanceOutput)
	}
	for _, text := range append(append([]string{}, envelope.Clarifications...), envelope.Warnings...) {
		if !boundedText(text, MaxAssistanceTextRunes) {
			return out, fmt.Errorf("%w: clarification or warning exceeds bounds", ErrMalformedAssistanceOutput)
		}
	}
	out.ContractVersion = AssistanceContractVersion
	out.Proposals = []AssessedProposal{}
	out.Issues = []ProposalIssue{}
	// F4: claim-scan clarification/warning text. Unsupported claim text is
	// dropped (never presented verbatim as evidence) and becomes a bounded
	// issue; valid siblings are retained.
	evidenceSet := req.evidenceIDSet()
	keepClean := func(texts []string, field string) []string {
		kept := []string{}
		for _, text := range texts {
			if hasUnsupportedClaim([]string{text}, evidenceSet) {
				out.Issues = append(out.Issues, ProposalIssue{Index: -1, Code: IssueUnsupportedClaim, Field: field, Message: "provider text makes a claim no input evidence supports"})
				continue
			}
			kept = append(kept, text)
		}
		return kept
	}
	out.Clarifications = keepClean(envelope.Clarifications, "clarifications")
	out.Warnings = keepClean(envelope.Warnings, "warnings")

	// First pass: decode and structurally validate each proposal, then
	// collect question rows validly added by the batch so criterion links
	// to them resolve regardless of proposal order.
	type candidate struct {
		proposal Proposal
		index    int
		issue    *ProposalIssue
	}
	candidates := make([]candidate, 0, len(envelope.Proposals))
	seenIDs := map[string]bool{}
	for i, rawProposal := range envelope.Proposals {
		var p Proposal
		if err := decodeStrict(rawProposal, &p); err != nil {
			candidates = append(candidates, candidate{index: i, issue: &ProposalIssue{Index: i, Code: IssueMalformedProposal, Message: "proposal is not a valid typed proposal"}})
			continue
		}
		issue := &ProposalIssue{Index: i, ProposalID: p.ID}
		switch {
		case !boundedText(p.ID, 200):
			issue.Code, issue.Message = IssueMalformedProposal, "proposal id is required within bounds"
		case seenIDs[p.ID]:
			issue.Code, issue.Message = IssueDuplicateProposal, "duplicate proposal id"
		default:
			seenIDs[p.ID] = true
			_, known := operationSpecs[p.Operation]
			switch {
			case !known:
				issue.Code, issue.Message = IssueUnknownOperation, "unknown proposal operation"
			default:
				if inv := validateTarget(p.Operation, p.Target); inv != nil {
					issue.Code, issue.Field, issue.Message = IssueInvalidTarget, inv.Field, inv.Message
				} else if !req.selects(p.Target.Field) {
					issue.Code, issue.Message = IssueUnselectedField, "field was not selected for assistance"
				} else if !boundedText(p.Rationale, MaxAssistanceTextRunes) {
					issue.Code, issue.Message = IssueInvalidValue, "rationale is required within bounds"
				} else if len(p.Assumptions) > MaxAssistanceAssumptions {
					issue.Code, issue.Message = IssueInvalidValue, "too many assumptions"
				} else {
					assumptionsOK := true
					for _, a := range p.Assumptions {
						if !boundedText(a, MaxAssistanceTextRunes) {
							assumptionsOK = false
						}
					}
					if !assumptionsOK {
						issue.Code, issue.Message = IssueInvalidValue, "assumptions must be nonempty within bounds"
					}
				}
			}
		}
		candidates = append(candidates, candidate{proposal: p, index: i, issue: issueOrNil(issue)})
	}
	baseQuestions := req.questionIDSet()
	known := req.questionIDSet()
	for _, c := range candidates {
		// Link checks run in the second pass with added rows known, so a
		// criterion may link to a question added by the same batch. The
		// first valid occurrence of a new row_id joins the set; a later
		// duplicate does not (it is rejected in the second pass below).
		if c.issue == nil && c.proposal.Operation == OpAddQuestion && c.proposal.Value.Question != nil && validateQuestion(*c.proposal.Value.Question, known, true) == nil {
			known[c.proposal.Value.Question.RowID] = true
		}
	}
	// existingQuestions tracks base rows plus additions accepted earlier
	// in this second pass, so duplicate-within-batch still rejects while
	// a first well-formed addition validates against a set that does not
	// yet contain its own row_id.
	existingQuestions := make(map[string]bool, len(baseQuestions))
	for id := range baseQuestions {
		existingQuestions[id] = true
	}

	evidence := req.evidenceIDSet()
	for _, c := range candidates {
		if c.issue != nil {
			out.Issues = append(out.Issues, *c.issue)
			continue
		}
		p := c.proposal
		issue := &ProposalIssue{Index: c.index, ProposalID: p.ID}
		if inv := validateProposalValue(p.Operation, p.Target, p.Value, known, existingQuestions); inv != nil {
			issue.Code, issue.Field, issue.Message = IssueInvalidValue, inv.Field, inv.Message
			out.Issues = append(out.Issues, *issue)
			continue
		}
		texts := append([]string{p.Rationale}, p.Assumptions...)
		if hasUnsupportedClaim(texts, evidence) {
			issue.Code, issue.Message = IssueUnsupportedClaim, "proposal makes a claim no input evidence supports"
			out.Issues = append(out.Issues, *issue)
			continue
		}
		if len(p.EvidenceIDs) > MaxProposalEvidenceIDs {
			issue.Code, issue.Message = IssueUnknownEvidence, "too many evidence IDs"
			out.Issues = append(out.Issues, *issue)
			continue
		}
		seenEvidence := map[string]bool{}
		evidenceOK := true
		for _, id := range p.EvidenceIDs {
			if !evidence[id] || seenEvidence[id] {
				evidenceOK = false
			}
			seenEvidence[id] = true
		}
		if !evidenceOK {
			issue.Code, issue.Message = IssueUnknownEvidence, "evidence IDs must be a subset of the request evidence"
			out.Issues = append(out.Issues, *issue)
			continue
		}
		if p.Operation == OpAddQuestion && p.Value.Question != nil {
			existingQuestions[p.Value.Question.RowID] = true
		}
		assessed := AssessedProposal{Proposal: p, Material: MaterialForOperation(p.Operation), Status: ProposalEligible}
		if LockBlocks(req.LockedFields, p.Target) {
			assessed.Status = ProposalBlocked
			assessed.BlockReason = "target field is locked by the researcher"
		}
		out.Proposals = append(out.Proposals, assessed)
	}
	return out, nil
}

func issueOrNil(issue *ProposalIssue) *ProposalIssue {
	if issue.Code == "" {
		return nil
	}
	return issue
}

func DecodeDecisionCommand(raw []byte) (DecisionCommand, error) {
	var cmd DecisionCommand
	if err := decodeStrict(raw, &cmd); err != nil {
		return cmd, err
	}
	return cmd, nil
}

func assessedByID(output ValidatedAssistanceOutput) map[string]AssessedProposal {
	byID := make(map[string]AssessedProposal, len(output.Proposals))
	for _, p := range output.Proposals {
		byID[p.ID] = p
	}
	return byID
}

// recheckedProposal is the F3 fail-open hardening: only a proposal whose
// assessed status is exactly eligible may be applied -- an unknown or
// forged status is refused. Materiality is always re-derived from the
// operation; a stored flag is never trusted.
func recheckedProposal(p AssessedProposal) AssessedProposal {
	p.Material = MaterialForOperation(p.Operation)
	return p
}

func requireEligible(p AssessedProposal) error {
	if p.Status != ProposalEligible {
		return fmt.Errorf("%w: proposal %s is not eligible (status %q)", ErrProposalBlocked, p.ID, p.Status)
	}
	return nil
}

func decisionTargetKey(p AssessedProposal, value ProposalValue) string {
	target := p.Target
	switch p.Operation {
	case OpAddQuestion:
		if value.Question != nil {
			return fmt.Sprintf("%s|%s|%s", p.Operation, target.Field, value.Question.RowID)
		}
	case OpAddConceptTerm:
		term := ""
		if value.Term != nil {
			term = *value.Term
		}
		return fmt.Sprintf("%s|%s|%d|%s", p.Operation, target.Field, indexOf(target), term)
	case OpAddInclusionCriterion, OpAddExclusionCriterion:
		text := ""
		if value.Criterion != nil {
			text = value.Criterion.Text
		}
		return fmt.Sprintf("%s|%s|%s", p.Operation, target.Field, text)
	case OpAddConcept:
		text := ""
		if value.Concept != nil {
			text = value.Concept.Text
		}
		return fmt.Sprintf("%s|%s|%s", p.Operation, target.Field, text)
	}
	return fmt.Sprintf("%s|%s", p.Operation, target.key())
}

func indexOf(ref FieldRef) int {
	if ref.Index == nil {
		return -1
	}
	return *ref.Index
}

func batchQuestionIDSet(req AssistanceRequest, output ValidatedAssistanceOutput) map[string]bool {
	known := req.questionIDSet()
	for _, p := range output.Proposals {
		if p.Operation == OpAddQuestion && p.Value.Question != nil {
			known[p.Value.Question.RowID] = true
		}
	}
	return known
}

// ValidateDecisionCommand checks a decision command against the request
// and assessed batch. A base-revision mismatch is stale and can never be
// applied; accepting a blocked (locked) proposal is refused here and
// again at apply time. Material proposals are decided individually by
// proposal ID; DismissRemaining dismisses undecided proposals and never
// applies them.
func ValidateDecisionCommand(cmd DecisionCommand, req AssistanceRequest, output ValidatedAssistanceOutput) error {
	if cmd.ContractVersion != AssistanceContractVersion {
		return invalid("contract_version", "unsupported assistance contract version")
	}
	if strings.TrimSpace(cmd.RunID) == "" || utf8.RuneCountInString(cmd.RunID) > 200 {
		return invalid("run_id", "run ID is required")
	}
	if cmd.DraftID != req.DraftID {
		return invalid("draft_id", "decision draft does not match the assistance request")
	}
	if cmd.BaseRevision < 1 {
		return invalid("base_revision", "positive base revision required")
	}
	if cmd.BaseRevision != req.BaseRevision {
		return fmt.Errorf("%w: decision base revision %d does not match request base revision %d", ErrStaleBaseRevision, cmd.BaseRevision, req.BaseRevision)
	}
	if len(cmd.Decisions) > MaxAssistanceProposals {
		return invalid("decisions", "too many decisions")
	}
	if len(cmd.Decisions) == 0 && !cmd.DismissRemaining {
		return invalid("decisions", "at least one decision or dismiss-remaining is required")
	}
	byID := assessedByID(output)
	known := batchQuestionIDSet(req, output)
	baseQuestions := req.questionIDSet()
	seen := map[string]bool{}
	appliedTargets := map[string]bool{}
	for _, decision := range cmd.Decisions {
		if strings.TrimSpace(decision.ProposalID) == "" || seen[decision.ProposalID] {
			return invalid("decisions", "proposal decisions must be nonempty and unique")
		}
		seen[decision.ProposalID] = true
		proposal, ok := byID[decision.ProposalID]
		if !ok {
			return invalid("proposal_id", "unknown proposal "+decision.ProposalID)
		}
		proposal = recheckedProposal(proposal)
		switch decision.Action {
		case DecisionAccept:
			if decision.EditedValue != nil {
				return invalid("edited_value", "edited value is only valid with accept_with_edit")
			}
			// F3: revalidate plain accept values, not only edited ones.
			if inv := validateProposalValue(proposal.Operation, proposal.Target, proposal.Value, known, baseQuestions); inv != nil {
				return invalid("value", inv.Message)
			}
		case DecisionAcceptWithEdit:
			if decision.EditedValue == nil {
				return invalid("edited_value", "accept_with_edit requires the exact edited value")
			}
			if inv := validateProposalValue(proposal.Operation, proposal.Target, *decision.EditedValue, known, baseQuestions); inv != nil {
				return invalid("edited_value", inv.Message)
			}
		case DecisionDismiss:
			if decision.EditedValue != nil {
				return invalid("edited_value", "edited value is only valid with accept_with_edit")
			}
		default:
			return invalid("action", "unknown decision action")
		}
		if decision.Action != DecisionDismiss {
			if err := requireEligible(proposal); err != nil {
				return err
			}
			if LockBlocks(req.LockedFields, proposal.Target) {
				return fmt.Errorf("%w: proposal %s targets a locked field", ErrProposalBlocked, decision.ProposalID)
			}
			value := proposal.Value
			if decision.Action == DecisionAcceptWithEdit {
				value = *decision.EditedValue
			}
			key := decisionTargetKey(proposal, value)
			if appliedTargets[key] {
				return invalid("decisions", "contradictory decisions target the same value")
			}
			appliedTargets[key] = true
		}
	}
	return nil
}

func cloneIntent(in Intent) Intent {
	out := in
	out.Questions = append([]Question{}, in.Questions...)
	out.Concepts = append([]Concept{}, in.Concepts...)
	for i := range out.Concepts {
		out.Concepts[i].Synonyms = append([]string{}, in.Concepts[i].Synonyms...)
	}
	out.Includes = append([]Criterion{}, in.Includes...)
	for i := range out.Includes {
		out.Includes[i].RQs = append([]string{}, in.Includes[i].RQs...)
	}
	out.Excludes = append([]Criterion{}, in.Excludes...)
	for i := range out.Excludes {
		out.Excludes[i].RQs = append([]string{}, in.Excludes[i].RQs...)
	}
	out.Databases = append([]string{}, in.Databases...)
	out.Languages = append([]string{}, in.Languages...)
	out.Seeds = append([]string{}, in.Seeds...)
	out.Dimensions = append([]Dimension{}, in.Dimensions...)
	if in.LanguageScope != nil {
		scope := *in.LanguageScope
		scope.Languages = append([]string{}, in.LanguageScope.Languages...)
		out.LanguageScope = &scope
	}
	return out
}

func applyValue(in *Intent, p AssessedProposal, value ProposalValue) error {
	switch p.Operation {
	case OpSetTitle:
		in.Title = *value.Title
	case OpSetQuestion:
		for i := range in.Questions {
			if in.Questions[i].RowID == p.Target.RowID {
				question := *value.Question
				question.RowID = p.Target.RowID
				in.Questions[i] = question
				return nil
			}
		}
		return invalid("target.row_id", "target question row does not exist in the base revision")
	case OpAddQuestion:
		for _, q := range in.Questions {
			if q.RowID == value.Question.RowID {
				return invalid("value.question.row_id", "added question row_id already exists")
			}
		}
		in.Questions = append(in.Questions, *value.Question)
	case OpSetInclusionCriterion:
		if *p.Target.Index >= len(in.Includes) {
			return invalid("target.index", "target criterion does not exist in the base revision")
		}
		in.Includes[*p.Target.Index] = *value.Criterion
	case OpAddInclusionCriterion:
		in.Includes = append(in.Includes, *value.Criterion)
	case OpSetExclusionCriterion:
		if *p.Target.Index >= len(in.Excludes) {
			return invalid("target.index", "target criterion does not exist in the base revision")
		}
		in.Excludes[*p.Target.Index] = *value.Criterion
	case OpAddExclusionCriterion:
		in.Excludes = append(in.Excludes, *value.Criterion)
	case OpAddConcept:
		in.Concepts = append(in.Concepts, *value.Concept)
	case OpReplaceConcept:
		if *p.Target.Index >= len(in.Concepts) {
			return invalid("target.index", "target concept does not exist in the base revision")
		}
		in.Concepts[*p.Target.Index] = *value.Concept
	case OpAddConceptTerm:
		if *p.Target.Index >= len(in.Concepts) {
			return invalid("target.index", "target concept does not exist in the base revision")
		}
		concept := &in.Concepts[*p.Target.Index]
		for _, term := range append([]string{concept.Text}, concept.Synonyms...) {
			if strings.EqualFold(strings.TrimSpace(term), strings.TrimSpace(*value.Term)) {
				return invalid("value.term", "term already belongs to the concept")
			}
		}
		concept.Synonyms = append(concept.Synonyms, *value.Term)
	case OpSetLanguageScope:
		resolved, err := validateLanguageScope(*value.LanguageScope, "researcher")
		if err != nil {
			return err
		}
		scope := resolved.LanguageScope
		in.LanguageScope = &scope
		in.Languages = nil
	}
	return nil
}

func validateAppliedIntent(in Intent) error {
	ids := map[string]bool{}
	for _, q := range in.Questions {
		if strings.TrimSpace(q.RowID) == "" || ids[q.RowID] {
			return invalid("research_questions", "each question requires a unique row_id after applying proposals")
		}
		ids[q.RowID] = true
		if !boundedText(q.Text, MaxAssistanceTextRunes) {
			return invalid("research_questions", "question text is required after applying proposals")
		}
	}
	for _, group := range []struct {
		field string
		items []Criterion
	}{{"inclusion_criteria", in.Includes}, {"exclusion_criteria", in.Excludes}} {
		for _, c := range group.items {
			if strings.TrimSpace(c.Text) == "" {
				return invalid(group.field, "criterion text is required after applying proposals")
			}
			for _, id := range c.RQs {
				if !ids[id] {
					return invalid(group.field, "criterion links to an unknown question after applying proposals")
				}
			}
		}
	}
	for _, c := range in.Concepts {
		if strings.TrimSpace(c.Text) == "" {
			return invalid("core_concepts", "concept text is required after applying proposals")
		}
	}
	return nil
}

// ApplyDecisions applies a validated decision command to a copy of the
// base intent. It is the pure core of the M1 transaction: the caller
// persists the returned intent as exactly one new draft revision together
// with the provenance rows, or persists no revision when the command
// accepts nothing. A stale base revision or a blocked/locked proposal is
// refused, so a blocked proposal stays inapplicable even if resubmitted
// directly.
func ApplyDecisions(base Intent, req AssistanceRequest, output ValidatedAssistanceOutput, cmd DecisionCommand) (Intent, error) {
	if err := ValidateDecisionCommand(cmd, req, output); err != nil {
		return Intent{}, err
	}
	byID := assessedByID(output)
	known := batchQuestionIDSet(req, output)
	baseQuestions := req.questionIDSet()
	out := cloneIntent(base)
	for _, decision := range cmd.Decisions {
		if decision.Action == DecisionDismiss {
			continue
		}
		proposal := recheckedProposal(byID[decision.ProposalID])
		if err := requireEligible(proposal); err != nil {
			return Intent{}, err
		}
		if LockBlocks(req.LockedFields, proposal.Target) {
			return Intent{}, fmt.Errorf("%w: proposal %s is blocked", ErrProposalBlocked, decision.ProposalID)
		}
		value := proposal.Value
		if decision.Action == DecisionAcceptWithEdit {
			value = *decision.EditedValue
		}
		// F3: revalidate every applied value (plain accept included).
		if inv := validateProposalValue(proposal.Operation, proposal.Target, value, known, baseQuestions); inv != nil {
			return Intent{}, invalid("value", inv.Message)
		}
		if err := applyValue(&out, proposal, value); err != nil {
			return Intent{}, err
		}
	}
	if err := validateAppliedIntent(out); err != nil {
		return Intent{}, err
	}
	return out, nil
}
