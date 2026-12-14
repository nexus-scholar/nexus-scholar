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
	"time"

	"app/internal/assistance"
	"app/internal/inception"
)

const assistanceTestSnapshot = `{"intent":{"project_slug":"uav-weed-segmentation","title":"UAV multispectral weed segmentation under sensor faults","lead_researcher":"Researcher","unit_of_analysis":"Empirical study reporting a weed segmentation metric","epistemological_rationale":"Comparative synthesis of empirical segmentation studies under sensor faults.","research_questions":[{"row_id":"q-missing-bands","text":"How do missing spectral bands affect UAV weed segmentation performance?","target_facet":"missing bands","required_evidence_type":"empirical segmentation study"},{"row_id":"q-sensor-change","text":"How does a sensor change affect UAV weed segmentation performance?","target_facet":"sensor change","required_evidence_type":"empirical segmentation study"}],"inclusion_criteria":[{"criterion":"Empirical UAV studies that report a segmentation metric under a sensor change or spectral fault.","maps_to_rqs":["q-missing-bands","q-sensor-change"]}],"exclusion_criteria":[{"criterion":"Studies without a measured segmentation outcome.","maps_to_rqs":["q-missing-bands"]}],"core_concepts":[{"concept":"UAV","synonyms":["drone"],"boolean_operator":"OR"},{"concept":"weed segmentation","synonyms":["weed detection"],"boolean_operator":"OR"}],"target_databases":["openalex","crossref"],"language_scope":{"mode":"unrestricted"}},"field_origins":{"language_scope":"researcher"}}`

const assistanceUAVBrief = "I want to review how UAV multispectral weed segmentation holds up when spectral bands are missing or misaligned, or when the sensor changes. No language restriction: include non-English studies."

func setupAssistance(t *testing.T, provider assistance.Provider) (*Store, string, Workspace, Draft, string) {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if provider != nil {
		store.SetAssistanceProvider(provider)
	}
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w, err := store.Create(ctx, actor, "workspace", "Assistance")
	if err != nil {
		t.Fatal(err)
	}
	d, err := store.CreateDraft(ctx, actor, w.ID, "draft", "PRISMA_SLR", "1", json.RawMessage(assistanceTestSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	return store, root, w, d, actor
}

func waitAssistanceRun(t *testing.T, store *Store, actor, workspaceID, draftID, runID string) AssistanceRun {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(10 * time.Second)
	for {
		run, err := store.GetAssistanceRun(ctx, actor, workspaceID, draftID, runID)
		if err != nil {
			t.Fatal(err)
		}
		if run.Status == AssistanceRunSucceeded || run.Status == AssistanceRunFailed || run.Status == AssistanceRunCancelled {
			return run
		}
		if time.Now().After(deadline) {
			t.Fatalf("run %s stuck in %s", runID, run.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func pollRunStatus(t *testing.T, store *Store, actor, workspaceID, draftID, runID, want string) AssistanceRun {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(10 * time.Second)
	for {
		run, err := store.GetAssistanceRun(ctx, actor, workspaceID, draftID, runID)
		if err != nil {
			t.Fatal(err)
		}
		if run.Status == want {
			return run
		}
		if time.Now().After(deadline) {
			t.Fatalf("run status = %s, want %s", run.Status, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func succeededUAVRun(t *testing.T, store *Store, actor string, w Workspace, d Draft) (AssistanceRun, inception.AssessedProposal, inception.AssessedProposal) {
	t.Helper()
	run, err := store.CreateAssistanceRun(context.Background(), actor, w.ID, d.ID, "run-1", AssistanceRunInput{
		Brief:        assistanceUAVBrief,
		LockedFields: []inception.FieldRef{{Field: inception.FieldLanguageScope}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run = waitAssistanceRun(t, store, actor, w.ID, d.ID, run.ID)
	if run.Status != AssistanceRunSucceeded {
		t.Fatalf("run status = %s failure=%s", run.Status, run.Failure)
	}
	var term, language *inception.AssessedProposal
	for i := range run.Output.Proposals {
		p := &run.Output.Proposals[i]
		switch p.Operation {
		case inception.OpAddConceptTerm:
			term = p
		case inception.OpSetLanguageScope:
			language = p
		}
	}
	if term == nil || language == nil {
		t.Fatalf("proposals = %+v", run.Output.Proposals)
	}
	if term.Status != inception.ProposalEligible || language.Status != inception.ProposalBlocked {
		t.Fatalf("term=%+v language=%+v", term, language)
	}
	// The unsupported search-completion claim is dropped with a bounded
	// issue and creates no proposal.
	foundClaim := false
	for _, issue := range run.Output.Issues {
		if issue.Code == inception.IssueUnsupportedClaim {
			foundClaim = true
		}
	}
	if !foundClaim || len(run.Output.Proposals) != 2 {
		t.Fatalf("issues=%+v proposals=%d, want claim issue + 2 proposals", run.Output.Issues, len(run.Output.Proposals))
	}
	return run, *term, *language
}

func acceptanceCommand(d Draft, runID string, termID, languageID string) inception.DecisionCommand {
	term := "weed mapping"
	return inception.DecisionCommand{
		ContractVersion: inception.AssistanceContractVersion,
		DraftID:         d.ID,
		BaseRevision:    d.Revision,
		RunID:           runID,
		Decisions: []inception.ProposalDecision{
			{ProposalID: termID, Action: inception.DecisionAcceptWithEdit, EditedValue: &inception.ProposalValue{Term: &term}},
			{ProposalID: languageID, Action: inception.DecisionDismiss},
		},
	}
}

func snapshotConcepts(t *testing.T, snapshot []byte) []struct {
	Concept  string   `json:"concept"`
	Synonyms []string `json:"synonyms"`
} {
	t.Helper()
	var envelope struct {
		Intent struct {
			Concepts []struct {
				Concept  string   `json:"concept"`
				Synonyms []string `json:"synonyms"`
			} `json:"core_concepts"`
			LanguageScope *inception.LanguageScope `json:"language_scope"`
		} `json:"intent"`
	}
	if err := json.Unmarshal(snapshot, &envelope); err != nil {
		t.Fatal(err)
	}
	var out []struct {
		Concept  string   `json:"concept"`
		Synonyms []string `json:"synonyms"`
	}
	return append(out, envelope.Intent.Concepts...)
}

func TestAssistanceApplyAcceptanceAndIdempotentRetry(t *testing.T) {
	ctx := context.Background()
	store, _, w, d, actor := setupAssistance(t, nil)
	run, term, language := succeededUAVRun(t, store, actor, w, d)
	cmd := acceptanceCommand(d, run.ID, term.ID, language.ID)

	receipt, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-1", cmd)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.AppliedRevision != 2 || receipt.CurrentRevision != 2 || receipt.BaseRevision != 1 || len(receipt.Decisions) != 2 {
		t.Fatalf("receipt = %+v", receipt)
	}
	got, err := store.GetDraft(ctx, actor, w.ID, d.ID)
	if err != nil || got.Revision != 2 {
		t.Fatalf("draft after apply: %+v %v", got, err)
	}
	concepts := snapshotConcepts(t, got.Snapshot)
	if len(concepts) != 2 || !reflect.DeepEqual(concepts[1].Synonyms, []string{"weed detection", "weed mapping"}) {
		t.Fatalf("concepts = %+v", concepts)
	}
	if !strings.Contains(string(got.Snapshot), `"mode":"unrestricted"`) || strings.Contains(string(got.Snapshot), `"restricted"`) {
		t.Fatalf("language scope changed: %s", got.Snapshot)
	}
	replay, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-1", cmd)
	if err != nil || !reflect.DeepEqual(replay, receipt) {
		t.Fatalf("replay = %+v (%v), want identical receipt %+v", replay, err, receipt)
	}
	again, _ := store.GetDraft(ctx, actor, w.ID, d.ID)
	if again.Revision != 2 {
		t.Fatalf("replay created a revision: %+v", again)
	}
}

func TestAssistanceApplyReopenShowsDecisionsAndProvenance(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w, err := store.Create(ctx, actor, "workspace", "Assistance")
	if err != nil {
		t.Fatal(err)
	}
	d, err := store.CreateDraft(ctx, actor, w.ID, "draft", "PRISMA_SLR", "1", json.RawMessage(assistanceTestSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	run, term, language := succeededUAVRun(t, store, actor, w, d)
	cmd := acceptanceCommand(d, run.ID, term.ID, language.ID)
	receipt, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-1", cmd)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	got, err := store.GetDraft(ctx, actor, w.ID, d.ID)
	if err != nil || got.Revision != 2 {
		t.Fatalf("reopened draft: %+v %v", got, err)
	}
	reopenedRun, err := store.GetAssistanceRun(ctx, actor, w.ID, d.ID, run.ID)
	if err != nil || len(reopenedRun.Decisions) != 2 {
		t.Fatalf("reopened run decisions: %+v %v", reopenedRun.Decisions, err)
	}
	for _, dec := range reopenedRun.Decisions {
		if dec.Provider != "fake" || dec.RunID != run.ID {
			t.Fatalf("provenance lost: %+v", dec)
		}
		if dec.Action == inception.DecisionAcceptWithEdit && dec.AppliedRevision != 2 {
			t.Fatalf("applied revision linkage lost: %+v", dec)
		}
	}
	replay, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-1", cmd)
	if err != nil || !reflect.DeepEqual(replay, receipt) {
		t.Fatalf("replay after reopen differs: %+v %v", replay, err)
	}
}

func TestAssistanceTwoTabConflictStale(t *testing.T) {
	ctx := context.Background()
	store, _, w, d, actor := setupAssistance(t, nil)
	run, term, language := succeededUAVRun(t, store, actor, w, d)
	manual := json.RawMessage(strings.Replace(assistanceTestSnapshot, `"title":"UAV`, `"title":"Manual tab edit of UAV`, 1))
	if _, err := store.SaveDraft(ctx, actor, w.ID, d.ID, "tab2-save", 1, "PRISMA_SLR", "1", manual); err != nil {
		t.Fatal(err)
	}
	cmd := acceptanceCommand(d, run.ID, term.ID, language.ID)
	_, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-stale", cmd)
	var stale *StaleDraftError
	if !errors.As(err, &stale) || stale.CurrentRevision != 2 {
		t.Fatalf("stale apply error = %v, want StaleDraftError(2)", err)
	}
	got, _ := store.GetDraft(ctx, actor, w.ID, d.ID)
	if got.Revision != 2 || !strings.Contains(string(got.Snapshot), "Manual tab edit") {
		t.Fatalf("draft changed by stale apply: %s", got.Snapshot)
	}
}

func TestAssistancePreviewInvalidatedByApply(t *testing.T) {
	ctx := context.Background()
	store, _, w, d, actor := setupAssistance(t, nil)
	preview, err := store.CreatePreview(ctx, actor, w.ID, d.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	run, term, language := succeededUAVRun(t, store, actor, w, d)
	if _, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-1", acceptanceCommand(d, run.ID, term.ID, language.ID)); err != nil {
		t.Fatal(err)
	}
	_, err = store.ConfirmDraft(ctx, actor, w.ID, d.ID, "confirm-old", preview.ID, preview.Fingerprint, preview.RequiredAcknowledgments)
	var stale *StaleDraftError
	if !errors.As(err, &stale) {
		t.Fatalf("old preview confirm = %v, want stale", err)
	}
	fresh, err := store.CreatePreview(ctx, actor, w.ID, d.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Status != "Planned, not run" {
		t.Fatalf("preview status = %q, want Planned, not run", fresh.Status)
	}
}

func TestAssistanceLockedLanguageBlockedAtApply(t *testing.T) {
	ctx := context.Background()
	store, _, w, d, actor := setupAssistance(t, nil)
	run, _, language := succeededUAVRun(t, store, actor, w, d)
	for _, action := range []string{inception.DecisionAccept, inception.DecisionAcceptWithEdit} {
		cmd := inception.DecisionCommand{
			ContractVersion: inception.AssistanceContractVersion, DraftID: d.ID, BaseRevision: 1, RunID: run.ID,
			Decisions: []inception.ProposalDecision{{ProposalID: language.ID, Action: action}},
		}
		if action == inception.DecisionAcceptWithEdit {
			value := inception.ProposalValue{LanguageScope: &inception.LanguageScope{Mode: "restricted", Languages: []string{"en"}}}
			cmd.Decisions[0].EditedValue = &value
		}
		// The command carries no locks at all: the stored run request is
		// authoritative, so a locks-stripped request cannot defeat them.
		_, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "locked-"+action, cmd)
		if !errors.Is(err, inception.ErrProposalBlocked) {
			t.Fatalf("%s on locked language = %v, want blocked", action, err)
		}
	}
	got, _ := store.GetDraft(ctx, actor, w.ID, d.ID)
	if got.Revision != 1 || !strings.Contains(string(got.Snapshot), `"mode":"unrestricted"`) {
		t.Fatalf("draft changed by locked apply: %+v", got)
	}
}

func TestAssistanceUnauthorizedScope(t *testing.T) {
	ctx := context.Background()
	store, _, w, d, actor := setupAssistance(t, nil)
	otherW, err := store.Create(ctx, actor, "other-workspace", "Other")
	if err != nil {
		t.Fatal(err)
	}
	run, term, language := succeededUAVRun(t, store, actor, w, d)
	cmd := acceptanceCommand(d, run.ID, term.ID, language.ID)
	for name, fn := range map[string]func() error{
		"other actor get": func() error { _, e := store.GetAssistanceRun(ctx, "someone-else", w.ID, d.ID, run.ID); return e },
		"other actor apply": func() error {
			_, e := store.ApplyAssistanceDecisions(ctx, "someone-else", w.ID, d.ID, run.ID, "apply-x", cmd)
			return e
		},
		"other actor cancel": func() error { _, e := store.CancelAssistanceRun(ctx, "someone-else", w.ID, d.ID, run.ID); return e },
		"other workspace":    func() error { _, e := store.GetAssistanceRun(ctx, actor, otherW.ID, d.ID, run.ID); return e },
	} {
		if err := fn(); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s = %v, want ErrNotFound", name, err)
		}
	}
	unchanged, err := store.GetAssistanceRun(ctx, actor, w.ID, d.ID, run.ID)
	if err != nil || unchanged.Status != AssistanceRunSucceeded || len(unchanged.Decisions) != 0 {
		t.Fatalf("run changed by unauthorized attempts: %+v %v", unchanged, err)
	}
}

// lateProvider ignores context cancellation and returns its output only
// when the gate opens: the canonical late result after a cancel.
type lateProvider struct {
	gate chan struct{}
	fake *assistance.Fake
}

func (p *lateProvider) Name() string          { return p.fake.Name() }
func (p *lateProvider) Model() string         { return p.fake.Model() }
func (p *lateProvider) PromptVersion() string { return p.fake.PromptVersion() }
func (p *lateProvider) Generate(_ context.Context, req inception.AssistanceRequest) ([]byte, error) {
	<-p.gate
	return p.fake.Generate(context.Background(), req)
}

func TestAssistanceCancellationWithLateOutput(t *testing.T) {
	ctx := context.Background()
	gate := make(chan struct{})
	store, _, w, d, actor := setupAssistance(t, &lateProvider{gate: gate, fake: assistance.NewFake()})
	run, err := store.CreateAssistanceRun(ctx, actor, w.ID, d.ID, "run-1", AssistanceRunInput{
		Brief:        assistanceUAVBrief,
		LockedFields: []inception.FieldRef{{Field: inception.FieldLanguageScope}},
	})
	if err != nil {
		t.Fatal(err)
	}
	pollRunStatus(t, store, actor, w.ID, d.ID, run.ID, AssistanceRunRunning)
	cancelled, err := store.CancelAssistanceRun(ctx, actor, w.ID, d.ID, run.ID)
	if err != nil || cancelled.Status != AssistanceRunCancelled {
		t.Fatalf("cancel = %+v %v", cancelled, err)
	}
	close(gate) // provider finishes late; its output must be discarded
	store.assistanceWG.Wait()
	after, err := store.GetAssistanceRun(ctx, actor, w.ID, d.ID, run.ID)
	if err != nil || after.Status != AssistanceRunCancelled || after.Output != nil {
		t.Fatalf("late output resurrected run: %+v %v", after, err)
	}
	draftBefore, _ := store.GetDraft(ctx, actor, w.ID, d.ID)
	cmd := inception.DecisionCommand{
		ContractVersion: inception.AssistanceContractVersion, DraftID: d.ID, BaseRevision: 1, RunID: run.ID,
		Decisions: []inception.ProposalDecision{{ProposalID: "PROP-whatever", Action: inception.DecisionAccept}},
	}
	if _, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-cancelled", cmd); !errors.Is(err, ErrAssistanceRunCancelled) {
		t.Fatalf("apply cancelled run = %v, want cancelled", err)
	}
	draftAfter, _ := store.GetDraft(ctx, actor, w.ID, d.ID)
	if draftAfter.Revision != draftBefore.Revision || draftAfter.Digest != draftBefore.Digest {
		t.Fatalf("draft changed by cancelled apply: %+v vs %+v", draftAfter, draftBefore)
	}
}

func TestAssistanceOneActiveRunConflict(t *testing.T) {
	ctx := context.Background()
	gate := make(chan struct{})
	store, _, w, d, actor := setupAssistance(t, &lateProvider{gate: gate, fake: assistance.NewFake()})
	input := AssistanceRunInput{Brief: assistanceUAVBrief}
	first, err := store.CreateAssistanceRun(ctx, actor, w.ID, d.ID, "run-1", input)
	if err != nil {
		t.Fatal(err)
	}
	pollRunStatus(t, store, actor, w.ID, d.ID, first.ID, AssistanceRunRunning)
	if _, err := store.CreateAssistanceRun(ctx, actor, w.ID, d.ID, "run-2", input); !errors.Is(err, ErrAssistanceRunConflict) {
		t.Fatalf("second active run = %v, want conflict", err)
	}
	replay, err := store.CreateAssistanceRun(ctx, actor, w.ID, d.ID, "run-1", input)
	if err != nil || replay.ID != first.ID {
		t.Fatalf("idempotent create replay = %+v %v", replay, err)
	}
	if _, err := store.CancelAssistanceRun(ctx, actor, w.ID, d.ID, first.ID); err != nil {
		t.Fatal(err)
	}
	close(gate)
	store.assistanceWG.Wait()
	second, err := store.CreateAssistanceRun(ctx, actor, w.ID, d.ID, "run-2", input)
	if err != nil {
		t.Fatalf("create after cancel = %v", err)
	}
	waitAssistanceRun(t, store, actor, w.ID, d.ID, second.ID)
}

func TestAssistanceAcceptsFencedProviderOutput(t *testing.T) {
	ctx := context.Background()
	// Chat models often wrap the envelope in a markdown fence plus prose; the
	// run boundary extracts the one balanced object like the import path does.
	fenced := "Here is the protocol draft:\n```json\n" +
		`{"contract_version":1,"clarifications":[],"warnings":[],"proposals":[]}` +
		"\n```\nLet me know if you want changes."
	store, _, w, d, actor := setupAssistance(t, &assistance.Fake{Output: []byte(fenced)})
	run, err := store.CreateAssistanceRun(ctx, actor, w.ID, d.ID, "run-fenced", AssistanceRunInput{Brief: assistanceUAVBrief})
	if err != nil {
		t.Fatal(err)
	}
	run = waitAssistanceRun(t, store, actor, w.ID, d.ID, run.ID)
	if run.Status != AssistanceRunSucceeded || run.Output == nil {
		t.Fatalf("fenced run = %+v", run)
	}
}

func TestAssistanceMalformedAndMixedProviderOutput(t *testing.T) {
	ctx := context.Background()
	store, root, w, d, actor := setupAssistance(t, &assistance.Fake{Mode: assistance.ModeMalformed})
	bad, err := store.CreateAssistanceRun(ctx, actor, w.ID, d.ID, "run-bad", AssistanceRunInput{Brief: assistanceUAVBrief})
	if err != nil {
		t.Fatal(err)
	}
	bad = waitAssistanceRun(t, store, actor, w.ID, d.ID, bad.ID)
	if bad.Status != AssistanceRunFailed || bad.Failure != "malformed_output" || bad.Output != nil {
		t.Fatalf("malformed run = %+v", bad)
	}
	cmd := inception.DecisionCommand{
		ContractVersion: inception.AssistanceContractVersion, DraftID: d.ID, BaseRevision: 1, RunID: bad.ID,
		Decisions: []inception.ProposalDecision{{ProposalID: "PROP-x", Action: inception.DecisionAccept}},
	}
	if _, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, bad.ID, "apply-bad", cmd); !errors.Is(err, ErrAssistanceRunFailed) {
		t.Fatalf("apply failed run = %v, want failed", err)
	}
	// Manual editing still works after a failed run.
	manual := json.RawMessage(strings.Replace(assistanceTestSnapshot, `"title":"UAV`, `"title":"Manual after failure UAV`, 1))
	saved, err := store.SaveDraft(ctx, actor, w.ID, d.ID, "manual-after-failure", 1, "PRISMA_SLR", "1", manual)
	if err != nil || saved.Revision != 2 {
		t.Fatalf("manual save after failure: %+v %v", saved, err)
	}

	// Mixed-validity: valid retained, claim dropped, no execution record.
	store.SetAssistanceProvider(&assistance.Fake{Mode: assistance.ModeMixed})
	mixed, err := store.CreateAssistanceRun(ctx, actor, w.ID, d.ID, "run-mixed", AssistanceRunInput{Brief: "rotorcraft survey brief"})
	if err != nil {
		t.Fatal(err)
	}
	mixed = waitAssistanceRun(t, store, actor, w.ID, d.ID, mixed.ID)
	if mixed.Status != AssistanceRunSucceeded || mixed.Output == nil || len(mixed.Output.Proposals) != 1 {
		t.Fatalf("mixed run = %+v", mixed)
	}
	encoded, _ := json.Marshal(mixed.Output)
	if strings.Contains(string(encoded), "42 results found") {
		t.Fatalf("unsupported claim presented: %s", encoded)
	}
	db, err := openDB(filepath.Join(root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var executionTables int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE type='table' AND (lower(name) LIKE '%search%' OR lower(name) LIKE '%execution%')`).Scan(&executionTables); err != nil || executionTables != 0 {
		t.Fatalf("execution tables = %d %v, want none", executionTables, err)
	}
}

func TestAssistanceDismissOnlyRecordsDecisionsWithoutRevision(t *testing.T) {
	ctx := context.Background()
	store, _, w, d, actor := setupAssistance(t, nil)
	run, term, _ := succeededUAVRun(t, store, actor, w, d)
	cmd := inception.DecisionCommand{
		ContractVersion: inception.AssistanceContractVersion, DraftID: d.ID, BaseRevision: 1, RunID: run.ID,
		Decisions:        []inception.ProposalDecision{{ProposalID: term.ID, Action: inception.DecisionDismiss}},
		DismissRemaining: true,
	}
	receipt, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "dismiss-1", cmd)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.AppliedRevision != 0 || receipt.CurrentRevision != 1 || len(receipt.Decisions) != 2 {
		t.Fatalf("dismiss receipt = %+v", receipt)
	}
	got, _ := store.GetDraft(ctx, actor, w.ID, d.ID)
	if got.Revision != 1 {
		t.Fatalf("dismiss-only created a revision: %+v", got)
	}
}

// A dismiss-only apply records decisions without a new revision; a second
// tab must not then accept an already-dismissed proposal under a new key.
func TestAssistanceReDecisionAfterDismissOnlyRefused(t *testing.T) {
	ctx := context.Background()
	store, root, w, d, actor := setupAssistance(t, nil)
	run, term, _ := succeededUAVRun(t, store, actor, w, d)
	dismiss := inception.DecisionCommand{
		ContractVersion: inception.AssistanceContractVersion, DraftID: d.ID, BaseRevision: 1, RunID: run.ID,
		Decisions: []inception.ProposalDecision{{ProposalID: term.ID, Action: inception.DecisionDismiss}},
	}
	receipt, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "dismiss-1", dismiss)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.AppliedRevision != 0 || receipt.CurrentRevision != 1 {
		t.Fatalf("dismiss receipt = %+v", receipt)
	}
	// Legitimate replay (same key + payload) still returns the receipt.
	replay, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "dismiss-1", dismiss)
	if err != nil || !reflect.DeepEqual(replay, receipt) {
		t.Fatalf("replay = %+v (%v), want original receipt %+v", replay, err, receipt)
	}
	_, decBefore, auditBefore, reqBefore := assistanceCounts(t, root, w.ID, d.ID)

	accept := inception.DecisionCommand{
		ContractVersion: inception.AssistanceContractVersion, DraftID: d.ID, BaseRevision: 1, RunID: run.ID,
		Decisions: []inception.ProposalDecision{{ProposalID: term.ID, Action: inception.DecisionAccept}},
	}
	if _, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "second-tab-accept", accept); !errors.Is(err, ErrAssistanceRunAlreadyDecided) {
		t.Fatalf("re-decision = %v, want ErrAssistanceRunAlreadyDecided", err)
	}
	_, decAfter, auditAfter, reqAfter := assistanceCounts(t, root, w.ID, d.ID)
	if decAfter != decBefore || auditAfter != auditBefore || reqAfter != reqBefore {
		t.Fatalf("refused re-decision left traces: dec %d->%d audit %d->%d req %d->%d", decBefore, decAfter, auditBefore, auditAfter, reqBefore, reqAfter)
	}
	got, _ := store.GetDraft(ctx, actor, w.ID, d.ID)
	if got.Revision != 1 || got.Digest != d.Digest {
		t.Fatalf("draft changed by refused re-decision: %+v", got)
	}
}

func assistanceCounts(t *testing.T, root, workspaceID, draftID string) (revisions, decisions, audits, applyRequests int) {
	t.Helper()
	db, err := openDB(filepath.Join(root, workspaceID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	queries := map[string]*int{
		`SELECT count(*) FROM draft_revisions WHERE draft_id='` + draftID + `'`:      &revisions,
		`SELECT count(*) FROM assistance_decisions`:                                  &decisions,
		`SELECT count(*) FROM audit_events`:                                          &audits,
		`SELECT count(*) FROM assistance_requests WHERE operation='apply_decisions'`: &applyRequests,
	}
	for q, target := range queries {
		if err := db.QueryRow(q).Scan(target); err != nil {
			t.Fatal(err)
		}
	}
	return
}

// Gate test 1: a failure after the new revision row (and decisions/audit)
// are written but before commit rolls back everything; the identical
// retry then applies exactly once.
func TestAssistanceApplyRollsBackAtomically(t *testing.T) {
	ctx := context.Background()
	store, root, w, d, actor := setupAssistance(t, nil)
	run, term, language := succeededUAVRun(t, store, actor, w, d)
	cmd := acceptanceCommand(d, run.ID, term.ID, language.ID)
	before, _ := store.GetDraft(ctx, actor, w.ID, d.ID)
	revBefore, decBefore, auditBefore, reqBefore := assistanceCounts(t, root, w.ID, d.ID)

	db, err := openDB(filepath.Join(root, w.ID, "workspace.sqlite"), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER fail_assistance_receipt BEFORE INSERT ON assistance_requests BEGIN SELECT RAISE(ABORT, 'injected receipt failure'); END`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if _, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-rollback", cmd); err == nil {
		db.Close()
		t.Fatal("expected injected receipt failure")
	}
	revAfter, decAfter, auditAfter, reqAfter := assistanceCounts(t, root, w.ID, d.ID)
	if revAfter != revBefore || decAfter != decBefore || auditAfter != auditBefore || reqAfter != reqBefore {
		db.Close()
		t.Fatalf("rollback left traces: rev %d->%d dec %d->%d audit %d->%d req %d->%d", revBefore, revAfter, decBefore, decAfter, auditBefore, auditAfter, reqBefore, reqAfter)
	}
	if _, err := db.Exec(`DROP TRIGGER fail_assistance_receipt`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	mid, _ := store.GetDraft(ctx, actor, w.ID, d.ID)
	if mid.Revision != before.Revision || mid.Digest != before.Digest {
		t.Fatalf("draft changed by rolled-back apply: %+v", mid)
	}

	receipt, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-rollback", cmd)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.AppliedRevision != 2 || receipt.CurrentRevision != 2 {
		t.Fatalf("retry receipt = %+v", receipt)
	}
	revFinal, decFinal, auditFinal, reqFinal := assistanceCounts(t, root, w.ID, d.ID)
	if revFinal != revBefore+1 || decFinal != decBefore+2 || auditFinal != auditBefore+1 || reqFinal != reqBefore+1 {
		t.Fatalf("retry counts: rev %d dec %d audit %d req %d", revFinal, decFinal, auditFinal, reqFinal)
	}
	replay, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-rollback", cmd)
	if err != nil || !reflect.DeepEqual(replay, receipt) {
		t.Fatalf("post-retry replay differs: %+v %v", replay, err)
	}
	revReplay, _, _, _ := assistanceCounts(t, root, w.ID, d.ID)
	if revReplay != revFinal {
		t.Fatalf("replay added a revision: %d -> %d", revFinal, revReplay)
	}
}

// Gate test 2: retrying the original decision after a later manual save
// returns the original receipt (applied_revision of the first apply)
// without touching the newer manual revision; the same key with a
// different payload conflicts.
func TestAssistanceReplayAfterDraftAdvances(t *testing.T) {
	ctx := context.Background()
	store, _, w, d, actor := setupAssistance(t, nil)
	run, term, language := succeededUAVRun(t, store, actor, w, d)
	cmd := acceptanceCommand(d, run.ID, term.ID, language.ID)
	receipt, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-1", cmd)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.AppliedRevision != 2 {
		t.Fatalf("first receipt applied_revision = %d, want 2", receipt.AppliedRevision)
	}
	manualSnapshot := strings.Replace(string(receiptSnapshot(t, store, actor, w, d)), "under sensor faults", "under sensor faults, manually revised", 1)
	saved, err := store.SaveDraft(ctx, actor, w.ID, d.ID, "manual-later", 2, "PRISMA_SLR", "1", json.RawMessage(manualSnapshot))
	if err != nil || saved.Revision != 3 {
		t.Fatalf("manual save: %+v %v", saved, err)
	}
	replay, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-1", cmd)
	if err != nil {
		t.Fatalf("replay after advance = %v", err)
	}
	if !reflect.DeepEqual(replay, receipt) {
		t.Fatalf("replay receipt differs:\n got %+v\nwant %+v", replay, receipt)
	}
	if replay.AppliedRevision != 2 {
		t.Fatalf("replay applied_revision = %d, want original 2 (not current 3)", replay.AppliedRevision)
	}
	current, _ := store.GetDraft(ctx, actor, w.ID, d.ID)
	if current.Revision != 3 || current.Digest != saved.Digest || string(current.Snapshot) != string(saved.Snapshot) {
		t.Fatalf("replay touched manual revision: %+v digest %s want %s", current, current.Digest, saved.Digest)
	}
	conflicting := cmd
	conflicting.Decisions = append([]inception.ProposalDecision{}, cmd.Decisions...)
	other := "weed cartography"
	conflicting.Decisions[0].EditedValue = &inception.ProposalValue{Term: &other}
	if _, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-1", conflicting); !errors.Is(err, ErrConflict) {
		t.Fatalf("same key different payload = %v, want ErrConflict", err)
	}
	current, _ = store.GetDraft(ctx, actor, w.ID, d.ID)
	if current.Revision != 3 || current.Digest != saved.Digest {
		t.Fatalf("conflicting retry touched draft: %+v", current)
	}
}

func TestAssistanceBackupRestorePreservesRunsAndDecisions(t *testing.T) {
	ctx := context.Background()
	store, _, w, d, actor := setupAssistance(t, nil)
	run, term, language := succeededUAVRun(t, store, actor, w, d)
	if _, err := store.ApplyAssistanceDecisions(ctx, actor, w.ID, d.ID, run.ID, "apply-1", acceptanceCommand(d, run.ID, term.ID, language.ID)); err != nil {
		t.Fatal(err)
	}
	// Ensure the workspace DB is at schema v4 before snapshot.
	bundle, err := store.Backup(ctx, actor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	receiver, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	receiverActor, err := receiver.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	inspection, err := receiver.StageRestore(ctx, receiverActor, bytes.NewReader(bundle.Data), int64(len(bundle.Data)))
	if err != nil {
		t.Fatal(err)
	}
	if inspection.SchemaVersion != workspaceSchemaChases {
		t.Fatalf("restored schema version = %d, want %d", inspection.SchemaVersion, workspaceSchemaChases)
	}
	if _, err := receiver.ConfirmRestore(ctx, receiverActor, inspection.RestoreID, inspection.ManifestDigest); err != nil {
		t.Fatal(err)
	}
	got, err := receiver.GetDraft(ctx, receiverActor, w.ID, d.ID)
	if err != nil || got.Revision != 2 {
		t.Fatalf("restored draft: %+v %v", got, err)
	}
	restoredRun, err := receiver.GetAssistanceRun(ctx, receiverActor, w.ID, d.ID, run.ID)
	if err != nil || restoredRun.Status != AssistanceRunSucceeded || len(restoredRun.Decisions) != 2 {
		t.Fatalf("restored run: %+v %v", restoredRun, err)
	}
}

func receiptSnapshot(t *testing.T, store *Store, actor string, w Workspace, d Draft) []byte {
	t.Helper()
	got, err := store.GetDraft(context.Background(), actor, w.ID, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got.Snapshot
}
