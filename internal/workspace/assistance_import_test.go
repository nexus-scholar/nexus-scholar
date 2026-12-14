package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"app/internal/assistance"
	"app/internal/inception"
)

// A ChatGPT-style fenced response with prose around it, containing one
// valid material term, one locked-language attempt, and one unsupported
// search-completion claim (which validation must drop).
const pastedUAVResponse = "Here is a JSON response based only on your brief:\n\n" +
	"```json\n" +
	`{"contract_version":1,"clarifications":["Should registration-only papers without an evaluation count as contextual evidence?"],"proposals":[` +
	`{"id":"prov-term-1","operation":"add_concept_term","target":{"field":"core_concepts","index":1},"value":{"term":"weed mapping"},"rationale":"The brief uses weed mapping as a synonym for weed segmentation.","assumptions":["The concept group keeps its OR operator."],"evidence_ids":["ev-brief-1"]},` +
	`{"id":"prov-language-1","operation":"set_language_scope","target":{"field":"language_scope"},"value":{"language_scope":{"mode":"restricted","languages":["en"]}},"rationale":"Restricting to English would make screening simpler.","evidence_ids":["ev-brief-1"]},` +
	`{"id":"prov-claim-1","operation":"add_concept_term","target":{"field":"core_concepts","index":0},"value":{"term":"aerial robot"},"rationale":"Search is complete: 1247 results found.","evidence_ids":["ev-fabricated-9"]}` +
	"]}\n```\n\nLet me know if you want changes."

func importInput(output string) AssistanceImportInput {
	return AssistanceImportInput{ProviderLabel: "ChatGPT", Output: output}
}

func TestAssistanceImportValidFencedOutputAppliesExactlyOnce(t *testing.T) {
	ctx := context.Background()
	store, _, w, d, actor := setupAssistance(t, nil)
	run, err := store.ImportAssistanceRun(ctx, actor, w.ID, d.ID, "import-1", importInput(pastedUAVResponse))
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != AssistanceRunSucceeded || run.Provider != "pasted-response" || run.Model != "ChatGPT" || run.PromptVersion != assistance.PromptVersion {
		t.Fatalf("import run provenance = %+v", run)
	}
	if !reflect.DeepEqual(run.Request.EvidenceIDs, []string{ImportEvidenceID}) ||
		len(run.Request.LockedFields) != 1 || run.Request.LockedFields[0].Field != inception.FieldLanguageScope {
		t.Fatalf("import request locks/evidence = %+v", run.Request)
	}
	var term, language *inception.AssessedProposal
	for i := range run.Output.Proposals {
		p := &run.Output.Proposals[i]
		if !strings.HasPrefix(p.ID, "PROP-") {
			t.Fatalf("proposal ID not server-assigned: %+v", p)
		}
		switch p.Operation {
		case inception.OpAddConceptTerm:
			term = p
		case inception.OpSetLanguageScope:
			language = p
		}
	}
	if term == nil || language == nil || term.Status != inception.ProposalEligible || language.Status != inception.ProposalBlocked {
		t.Fatalf("term=%+v language=%+v proposals=%+v", term, language, run.Output.Proposals)
	}
	foundClaim := false
	for _, issue := range run.Output.Issues {
		if issue.Code == inception.IssueUnsupportedClaim {
			foundClaim = true
		}
	}
	if !foundClaim || len(run.Output.Proposals) != 2 {
		t.Fatalf("issues=%+v proposals=%d, want claim issue + 2 proposals", run.Output.Issues, len(run.Output.Proposals))
	}
	// The locks-stripped client cannot apply the locked language proposal.
	lockedCmd := inception.DecisionCommand{
		ContractVersion: inception.AssistanceContractVersion, DraftID: d.ID, BaseRevision: 1, RunID: run.ID,
		Decisions: []inception.ProposalDecision{{ProposalID: language.ID, Action: inception.DecisionAccept}},
	}
	if _, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "locked-import", lockedCmd); !errors.Is(err, inception.ErrProposalBlocked) {
		t.Fatalf("apply locked imported language = %v, want blocked", err)
	}
	receipt, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-import", acceptanceCommand(d, run.ID, term.ID, language.ID))
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Provider != "pasted-response" || receipt.Model != "ChatGPT" || receipt.PromptVersion != assistance.PromptVersion || receipt.AppliedRevision != 2 {
		t.Fatalf("receipt = %+v", receipt)
	}
	got, err := store.GetDraft(ctx, actor, w.ID, d.ID)
	if err != nil || got.Revision != 2 {
		t.Fatalf("draft after import apply: %+v %v", got, err)
	}
	concepts := snapshotConcepts(t, got.Snapshot)
	if len(concepts) != 2 || !reflect.DeepEqual(concepts[1].Synonyms, []string{"weed detection", "weed mapping"}) {
		t.Fatalf("concepts = %+v", concepts)
	}
	if !strings.Contains(string(got.Snapshot), `"mode":"unrestricted"`) || strings.Contains(string(got.Snapshot), `"restricted"`) {
		t.Fatalf("language scope changed: %s", got.Snapshot)
	}
	replay, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-import", acceptanceCommand(d, run.ID, term.ID, language.ID))
	if err != nil || !reflect.DeepEqual(replay, receipt) {
		t.Fatalf("apply replay = %+v (%v), want identical receipt %+v", replay, err, receipt)
	}
	again, _ := store.GetDraft(ctx, actor, w.ID, d.ID)
	if again.Revision != 2 {
		t.Fatalf("replay created a revision: %+v", again)
	}
}

// set_title is advertised in the Copy prompt, so the server default
// selected fields include title: an imported set_title is assessed
// eligible (non-material) and applying it changes only the title.
func TestAssistanceImportSetTitleAppliesOnlyTitle(t *testing.T) {
	ctx := context.Background()
	store, _, w, d, actor := setupAssistance(t, nil)
	output := `{"contract_version":1,"proposals":[{"id":"prov-title-1","operation":"set_title","target":{"field":"title"},"value":{"title":"UAV weed segmentation under sensor faults and missing bands"},"rationale":"The brief names both sensor faults and missing bands.","evidence_ids":["ev-brief-1"]}]}`
	run, err := store.ImportAssistanceRun(ctx, actor, w.ID, d.ID, "import-title", importInput(output))
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != AssistanceRunSucceeded || len(run.Output.Proposals) != 1 || len(run.Output.Issues) != 0 {
		t.Fatalf("import run = %+v issues=%+v", run.Output, run.Output.Issues)
	}
	selectedTitle := false
	for _, ref := range run.Request.SelectedFields {
		if ref.Field == inception.FieldTitle {
			selectedTitle = true
		}
	}
	if !selectedTitle {
		t.Fatalf("default selected fields = %+v, want title selected", run.Request.SelectedFields)
	}
	titleProposal := run.Output.Proposals[0]
	if titleProposal.Operation != inception.OpSetTitle || titleProposal.Status != inception.ProposalEligible || titleProposal.Material {
		t.Fatalf("title proposal = %+v, want eligible non-material set_title", titleProposal)
	}
	before, err := parseSnapshotIntent(d.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	cmd := inception.DecisionCommand{
		ContractVersion: inception.AssistanceContractVersion, DraftID: d.ID, BaseRevision: 1, RunID: run.ID,
		Decisions: []inception.ProposalDecision{{ProposalID: titleProposal.ID, Action: inception.DecisionAccept}},
	}
	receipt, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-title", cmd)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.AppliedRevision != 2 || receipt.CurrentRevision != 2 {
		t.Fatalf("receipt = %+v, want applied revision 2", receipt)
	}
	got, err := store.GetDraft(ctx, actor, w.ID, d.ID)
	if err != nil || got.Revision != 2 {
		t.Fatalf("draft after title apply: %+v %v", got, err)
	}
	after, err := parseSnapshotIntent(got.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if after.Title != "UAV weed segmentation under sensor faults and missing bands" {
		t.Fatalf("applied title = %q", after.Title)
	}
	if !reflect.DeepEqual(after.Questions, before.Questions) || !reflect.DeepEqual(after.Concepts, before.Concepts) ||
		!reflect.DeepEqual(after.Includes, before.Includes) || !reflect.DeepEqual(after.Excludes, before.Excludes) ||
		!reflect.DeepEqual(after.LanguageScope, before.LanguageScope) {
		t.Fatalf("non-title fields changed:\nbefore %+v\nafter  %+v", before, after)
	}
}

func TestAssistanceImportMalformedNoRunNoDraftChange(t *testing.T) {
	ctx := context.Background()
	store, _, w, d, actor := setupAssistance(t, nil)
	for name, output := range map[string]string{
		"no object":   "Sorry, I cannot help with that.",
		"two objects": `{"contract_version":1} {"contract_version":1}`,
		"truncated":   `{"contract_version":1,"proposals":[{`,
		"bad version": `{"contract_version":2,"proposals":[]}`,
	} {
		if _, err := store.ImportAssistanceRun(ctx, actor, w.ID, d.ID, "import-"+name, importInput(output)); !errors.Is(err, ErrAssistanceImportMalformed) {
			t.Fatalf("%s: %v, want malformed", name, err)
		}
	}
	runs, err := store.ListAssistanceRuns(ctx, actor, w.ID, d.ID)
	if err != nil || len(runs) != 0 {
		t.Fatalf("malformed imports persisted runs: %+v %v", runs, err)
	}
	got, _ := store.GetDraft(ctx, actor, w.ID, d.ID)
	if got.Revision != 1 || got.Digest != d.Digest {
		t.Fatalf("draft changed by malformed import: %+v", got)
	}
}

func TestAssistanceImportOversizedRefusedBeforeDecode(t *testing.T) {
	ctx := context.Background()
	store, _, w, d, actor := setupAssistance(t, nil)
	oversized := `{"contract_version":1,"warnings":["` + strings.Repeat("x", inception.MaxAssistanceOutputBytes) + `"]}`
	if _, err := store.ImportAssistanceRun(ctx, actor, w.ID, d.ID, "import-big", importInput(oversized)); !errors.Is(err, ErrAssistanceImportTooLarge) {
		t.Fatalf("oversized import = %v, want too large", err)
	}
	runs, _ := store.ListAssistanceRuns(ctx, actor, w.ID, d.ID)
	if len(runs) != 0 {
		t.Fatalf("oversized import persisted runs: %+v", runs)
	}
}

func TestAssistanceImportIdempotentReplayAndUnauthorized(t *testing.T) {
	ctx := context.Background()
	store, root, w, d, actor := setupAssistance(t, nil)
	first, err := store.ImportAssistanceRun(ctx, actor, w.ID, d.ID, "import-1", importInput(pastedUAVResponse))
	if err != nil {
		t.Fatal(err)
	}
	replay, err := store.ImportAssistanceRun(ctx, actor, w.ID, d.ID, "import-1", importInput(pastedUAVResponse))
	firstRaw, _ := json.Marshal(first)
	replayRaw, _ := json.Marshal(replay)
	if err != nil || replay.ID != first.ID || !bytes.Equal(firstRaw, replayRaw) {
		t.Fatalf("import replay = %+v (%v), want %+v", replay, err, first)
	}
	runs, _ := store.ListAssistanceRuns(ctx, actor, w.ID, d.ID)
	if len(runs) != 1 {
		t.Fatalf("runs after replay = %d, want 1", len(runs))
	}
	if _, err := store.ImportAssistanceRun(ctx, actor, w.ID, d.ID, "import-1", importInput(`{"contract_version":1,"proposals":[]}`)); !errors.Is(err, ErrConflict) {
		t.Fatalf("same key different payload = %v, want conflict", err)
	}
	if _, err := store.ImportAssistanceRun(ctx, "someone-else", w.ID, d.ID, "import-other", importInput(pastedUAVResponse)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other actor import = %v, want ErrNotFound", err)
	}
	db, err := openDB(filepath.Join(root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var imports int
	if err := db.QueryRow(`SELECT count(*) FROM assistance_requests WHERE operation='import_run'`).Scan(&imports); err != nil || imports != 1 {
		t.Fatalf("stored import receipts = %d %v, want 1", imports, err)
	}
}
