package assistance

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"app/internal/inception"
)

// Provider is the seam the deterministic fake implements in M1 and the
// loopback adapter implements in M3. Generate returns the raw provider
// envelope; the workspace store is the ingest boundary that caps its size
// and validates it through the M0 contract before anything is presented.
type Provider interface {
	Name() string
	Model() string
	PromptVersion() string
	Generate(ctx context.Context, req inception.AssistanceRequest) ([]byte, error)
}

const (
	ModeNormal    = "normal"
	ModeMalformed = "malformed"
	ModeMixed     = "mixed"
	ModeOversized = "oversized"
	ModeError     = "error"
)

// Fake is a deterministic provider: its output is a pure function of the
// request (no network, randomness, or clock). Tests can force malformed,
// mixed-validity, oversized, or failing output, or gate completion to
// exercise cancellation with a late result.
type Fake struct {
	Mode   string
	Output []byte // verbatim override when set (after any gate)
	Gate   <-chan struct{}
	Err    error
}

func NewFake() *Fake { return &Fake{Mode: ModeNormal} }

func (f *Fake) Name() string          { return "fake" }
func (f *Fake) Model() string         { return "fake-deterministic-v1" }
func (f *Fake) PromptVersion() string { return "fake-prompt-v1" }

func (f *Fake) Generate(ctx context.Context, req inception.AssistanceRequest) ([]byte, error) {
	if f.Gate != nil {
		select {
		case <-f.Gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if f.Mode == ModeError || f.Err != nil {
		if f.Err != nil {
			return nil, f.Err
		}
		return nil, errors.New("fake provider failure")
	}
	if f.Output != nil {
		return append([]byte(nil), f.Output...), nil
	}
	switch f.Mode {
	case ModeMalformed:
		return []byte(`{"contract_version":1,"proposals":[{`), nil
	case ModeOversized:
		return []byte(`{"contract_version":1,"warnings":["` + strings.Repeat("x", inception.MaxAssistanceOutputBytes+1) + `"]}`), nil
	case ModeMixed:
		return marshal(mixedOutput(req))
	default:
		return marshal(normalOutput(req))
	}
}

func marshal(v inception.ProviderOutput) ([]byte, error) { return json.Marshal(v) }

func evidence(req inception.AssistanceRequest) []string {
	if len(req.EvidenceIDs) == 0 {
		return nil
	}
	return []string{req.EvidenceIDs[0]}
}

// normalOutput reproduces the reviewed M0 fixture batch for the UAV
// multispectral weed-segmentation brief: a valid material term suggestion,
// a language-scope proposal (blocked when the researcher locked it), and
// an unsupported search-completion claim that validation must drop.
func normalOutput(req inception.AssistanceRequest) inception.ProviderOutput {
	brief := strings.ToLower(req.Brief)
	if strings.Contains(brief, "weed") && (strings.Contains(brief, "uav") || strings.Contains(brief, "multispectral")) {
		ev := evidence(req)
		return inception.ProviderOutput{
			ContractVersion: inception.AssistanceContractVersion,
			Clarifications:  []string{"Should registration-only papers without an evaluation count as contextual evidence?"},
			Warnings:        []string{"Language scope is a material researcher decision and must stay explicit."},
			Proposals: []inception.Proposal{
				{
					ID:          "prov-term-1",
					Operation:   inception.OpAddConceptTerm,
					Target:      inception.FieldRef{Field: inception.FieldCoreConcepts, Index: intp(1)},
					Value:       inception.ProposalValue{Term: strp("weed mapping")},
					Rationale:   "The brief uses weed mapping as a synonym for weed segmentation; adding it broadens retrieval without changing the concept.",
					Assumptions: []string{"The concept group keeps its OR operator."},
					EvidenceIDs: ev,
				},
				{
					ID:          "prov-language-1",
					Operation:   inception.OpSetLanguageScope,
					Target:      inception.FieldRef{Field: inception.FieldLanguageScope},
					Value:       inception.ProposalValue{LanguageScope: &inception.LanguageScope{Mode: "restricted", Languages: []string{"en"}}},
					Rationale:   "Restricting to English would make screening simpler.",
					Assumptions: []string{"English-only sources are sufficient for this review."},
					EvidenceIDs: ev,
				},
				{
					ID:          "prov-claim-1",
					Operation:   inception.OpAddConceptTerm,
					Target:      inception.FieldRef{Field: inception.FieldCoreConcepts, Index: intp(0)},
					Value:       inception.ProposalValue{Term: strp("aerial robot")},
					Rationale:   "Search is complete: 1247 results found, consistent with the cited corpus in ev-fabricated-9.",
					Assumptions: []string{"The executed search already covers the topic."},
					EvidenceIDs: []string{"ev-fabricated-9"},
				},
			},
		}
	}
	return inception.ProviderOutput{
		ContractVersion: inception.AssistanceContractVersion,
		Clarifications:  []string{"Which databases and date limits should the search plan use?"},
	}
}

// mixedOutput is one valid proposal, one unsupported claim (dropped), and
// one unknown operation (dropped) in a single envelope.
func mixedOutput(req inception.AssistanceRequest) inception.ProviderOutput {
	return inception.ProviderOutput{
		ContractVersion: inception.AssistanceContractVersion,
		Proposals: []inception.Proposal{
			{
				ID:          "mix-ok-1",
				Operation:   inception.OpAddConceptTerm,
				Target:      inception.FieldRef{Field: inception.FieldCoreConcepts, Index: intp(0)},
				Value:       inception.ProposalValue{Term: strp("rotorcraft")},
				Rationale:   "The brief also mentions rotorcraft as a synonym.",
				EvidenceIDs: evidence(req),
			},
			{
				ID:        "mix-claim-1",
				Operation: inception.OpAddConceptTerm,
				Target:    inception.FieldRef{Field: inception.FieldCoreConcepts, Index: intp(0)},
				Value:     inception.ProposalValue{Term: strp("aerial robot")},
				Rationale: "Search has been executed and 42 results found.",
			},
			{
				ID:        "mix-bad-1",
				Operation: "delete_everything",
				Target:    inception.FieldRef{Field: inception.FieldCoreConcepts},
				Value:     inception.ProposalValue{Term: strp("x")},
				Rationale: "Nope.",
			},
		},
	}
}

func intp(v int) *int       { return &v }
func strp(v string) *string { return &v }
