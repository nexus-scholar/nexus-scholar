package feature_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"app/internal/assistance"
	"app/internal/inception"
	"app/internal/workspace"
)

const assistanceHTTPBrief = "I want to review how UAV multispectral weed segmentation holds up when spectral bands are missing or misaligned, or when the sensor changes. No language restriction: include non-English studies."

func assistanceSnapshot(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "internal", "inception", "testdata", "native-unrestricted.intent.json"))
	if err != nil {
		t.Fatal(err)
	}
	var intent map[string]json.RawMessage
	if err := json.Unmarshal(raw, &intent); err != nil {
		t.Fatal(err)
	}
	delete(intent, "protocol_id")
	delete(intent, "genesis_timestamp")
	// Fixture order: UAV concept first, weed segmentation second, so the
	// fake's index-1 term proposal targets the weed concept.
	intent["core_concepts"] = json.RawMessage(`[{"concept":"UAV","synonyms":["drone"],"boolean_operator":"OR"},{"concept":"weed segmentation","synonyms":["weed detection"],"boolean_operator":"OR"},{"concept":"multispectral","synonyms":[]}]`)
	return map[string]any{"intent": intent, "field_origins": map[string]string{"language_scope": "researcher"}}
}

type assistanceHTTPClient struct {
	t       *testing.T
	h       *researchHTTP
	headers map[string]string
}

func (c *assistanceHTTPClient) call(method, path, key string, input any, want int, out any) []byte {
	c.t.Helper()
	c.headers["Idempotency-Key"] = key
	var raw []byte
	if input != nil {
		var err error
		raw, err = json.Marshal(input)
		if err != nil {
			c.t.Fatal(err)
		}
	}
	status, body := c.h.request(c.t, method, path, string(raw), c.headers)
	if status != want {
		c.t.Fatalf("%s %s: %d, want %d: %s", method, path, status, want, body)
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			c.t.Fatalf("decode %s: %v", body, err)
		}
	}
	return body
}

func (c *assistanceHTTPClient) pollRun(path string) workspace.AssistanceRun {
	c.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var run workspace.AssistanceRun
		c.headers["Idempotency-Key"] = ""
		status, body := c.h.request(c.t, "GET", path, "", c.headers)
		if status != 200 {
			c.t.Fatalf("poll run: %d %s", status, body)
		}
		if err := json.Unmarshal(body, &run); err != nil {
			c.t.Fatal(err)
		}
		switch run.Status {
		case workspace.AssistanceRunSucceeded, workspace.AssistanceRunFailed, workspace.AssistanceRunCancelled:
			return run
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("run stuck in %s", run.Status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func newAssistanceClient(t *testing.T, store *workspace.Store, actor string) (*assistanceHTTPClient, workspace.Workspace) {
	t.Helper()
	ctx := context.Background()
	w, err := store.Create(ctx, actor, "assistance-workspace-"+t.Name(), "Assistance")
	if err != nil {
		t.Fatal(err)
	}
	h := startResearchHTTP(t, store, actor)
	h.login(t)
	return &assistanceHTTPClient{t: t, h: h, headers: map[string]string{"Origin": h.server.URL, "X-XSRF-TOKEN": h.csrf(t), "Content-Type": "application/json"}}, w
}

func draftsPath(w workspace.Workspace) string {
	return "/api/v1/research/workspaces/" + w.ID + "/drafts"
}

func TestResearchAssistanceHTTPJourney(t *testing.T) {
	ctx := context.Background()
	store, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, w := newAssistanceClient(t, store, actor)
	drafts := draftsPath(w)
	snapshot := assistanceSnapshot(t)
	var d workspace.Draft
	c.call("POST", drafts, "create", map[string]any{"template_id": "PRISMA_SLR", "template_version": "1", "snapshot": snapshot}, 201, &d)
	draftPath := drafts + "/" + d.ID

	var oldPreview workspace.Preview
	c.call("POST", draftPath+"/previews", "", map[string]any{"expected_revision": 1}, 201, &oldPreview)

	var run workspace.AssistanceRun
	c.call("POST", draftPath+"/assistance-runs", "run-1", map[string]any{
		"brief":         assistanceHTTPBrief,
		"locked_fields": []map[string]string{{"field": "language_scope"}},
	}, 201, &run)
	run = c.pollRun(draftPath + "/assistance-runs/" + run.ID)
	if run.Status != workspace.AssistanceRunSucceeded || run.Output == nil {
		t.Fatalf("run = %+v", run)
	}
	var termID, languageID string
	for _, p := range run.Output.Proposals {
		switch p.Operation {
		case inception.OpAddConceptTerm:
			termID = p.ID
			if p.Status != inception.ProposalEligible {
				t.Fatalf("term proposal not eligible: %+v", p)
			}
		case inception.OpSetLanguageScope:
			languageID = p.ID
			if p.Status != inception.ProposalBlocked {
				t.Fatalf("language proposal not blocked: %+v", p)
			}
		}
	}
	if termID == "" || languageID == "" {
		t.Fatalf("missing proposals: %+v", run.Output.Proposals)
	}
	term := "weed mapping"
	decisions := map[string]any{
		"contract_version": 1, "draft_id": d.ID, "base_revision": 1, "run_id": run.ID,
		"decisions": []map[string]any{
			{"proposal_id": termID, "action": "accept_with_edit", "edited_value": map[string]any{"term": term}},
			{"proposal_id": languageID, "action": "dismiss"},
		},
	}
	decisionsPath := draftPath + "/assistance-runs/" + run.ID + "/decisions"
	var receipt workspace.AssistanceDecisionReceipt
	c.call("POST", decisionsPath, "apply-1", decisions, 200, &receipt)
	if receipt.AppliedRevision != 2 || receipt.CurrentRevision != 2 || receipt.BaseRevision != 1 || len(receipt.Decisions) != 2 {
		t.Fatalf("receipt = %+v", receipt)
	}
	var replay workspace.AssistanceDecisionReceipt
	c.call("POST", decisionsPath, "apply-1", decisions, 200, &replay)
	if !reflect.DeepEqual(replay, receipt) {
		t.Fatalf("replay differs: %+v vs %+v", replay, receipt)
	}
	var got workspace.Draft
	c.call("GET", draftPath, "", nil, 200, &got)
	if got.Revision != 2 || !strings.Contains(string(got.Snapshot), "weed mapping") || !strings.Contains(string(got.Snapshot), `"mode":"unrestricted"`) {
		t.Fatalf("applied draft = rev %d %s", got.Revision, got.Snapshot)
	}
	// The pre-apply preview is now stale.
	confirmOld := map[string]any{"preview_id": oldPreview.ID, "fingerprint": oldPreview.Fingerprint, "acknowledgments": oldPreview.RequiredAcknowledgments}
	c.call("POST", draftPath+"/confirmations", "confirm-old", confirmOld, 409, nil)
	// A later manual save advances the draft; replaying the original
	// decision must return the original receipt without regressing it.
	snapshot["intent"].(map[string]json.RawMessage)["title"] = json.RawMessage(`"Manual later edit"`)
	var manual workspace.Draft
	c.call("PATCH", draftPath, "manual-later", map[string]any{"expected_revision": 2, "template_id": "PRISMA_SLR", "template_version": "1", "snapshot": snapshot}, 200, &manual)
	if manual.Revision != 3 {
		t.Fatalf("manual revision = %+v", manual)
	}
	var replayAfter workspace.AssistanceDecisionReceipt
	c.call("POST", decisionsPath, "apply-1", decisions, 200, &replayAfter)
	if !reflect.DeepEqual(replayAfter, receipt) || replayAfter.AppliedRevision != 2 {
		t.Fatalf("replay after advance = %+v, want original receipt %+v", replayAfter, receipt)
	}
	var current workspace.Draft
	c.call("GET", draftPath, "", nil, 200, &current)
	if current.Revision != 3 || current.Digest != manual.Digest || string(current.Snapshot) != string(manual.Snapshot) {
		t.Fatalf("replay after advance touched manual draft: %+v", current)
	}
	// Same key, different payload: conflict.
	conflicting := map[string]any{
		"contract_version": 1, "draft_id": d.ID, "base_revision": 1, "run_id": run.ID,
		"decisions": []map[string]any{{"proposal_id": termID, "action": "accept_with_edit", "edited_value": map[string]any{"term": "weed cartography"}}},
	}
	body := c.call("POST", decisionsPath, "apply-1", conflicting, 409, nil)
	if !strings.Contains(string(body), "IDEMPOTENCY_KEY_REUSED") {
		t.Fatalf("conflicting replay body = %s", body)
	}
	// Fresh preview still reports Planned, not run with unrestricted scope.
	var fresh workspace.Preview
	c.call("POST", draftPath+"/previews", "", map[string]any{"expected_revision": 3}, 201, &fresh)
	if fresh.Status != "Planned, not run" || len(fresh.Effective) != 1 || fresh.Effective[0].Value.Mode != "unrestricted" {
		t.Fatalf("fresh preview = %+v effective=%+v", fresh, fresh.Effective)
	}
}

func TestResearchAssistanceHTTPLockedStaleAndUnauthorized(t *testing.T) {
	ctx := context.Background()
	store, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, w := newAssistanceClient(t, store, actor)
	drafts := draftsPath(w)
	var d workspace.Draft
	c.call("POST", drafts, "create", map[string]any{"template_id": "PRISMA_SLR", "template_version": "1", "snapshot": assistanceSnapshot(t)}, 201, &d)
	draftPath := drafts + "/" + d.ID
	var run workspace.AssistanceRun
	c.call("POST", draftPath+"/assistance-runs", "run-1", map[string]any{
		"brief":         assistanceHTTPBrief,
		"locked_fields": []map[string]string{{"field": "language_scope"}},
	}, 201, &run)
	run = c.pollRun(draftPath + "/assistance-runs/" + run.ID)
	var termID, languageID string
	for _, p := range run.Output.Proposals {
		if p.Operation == inception.OpAddConceptTerm {
			termID = p.ID
		}
		if p.Operation == inception.OpSetLanguageScope {
			languageID = p.ID
		}
	}
	lockedCmd := map[string]any{
		"contract_version": 1, "draft_id": d.ID, "base_revision": 1, "run_id": run.ID,
		"decisions": []map[string]any{{"proposal_id": languageID, "action": "accept"}},
	}
	body := c.call("POST", draftPath+"/assistance-runs/"+run.ID+"/decisions", "locked-1", lockedCmd, 422, nil)
	if !strings.Contains(string(body), "PROPOSAL_BLOCKED") {
		t.Fatalf("locked apply body = %s", body)
	}
	var got workspace.Draft
	c.call("GET", draftPath, "", nil, 200, &got)
	if got.Revision != 1 {
		t.Fatalf("locked apply changed draft: %+v", got)
	}
	// Two-tab conflict: manual save first, then apply at the old base.
	snapshot := assistanceSnapshot(t)
	snapshot["intent"].(map[string]json.RawMessage)["title"] = json.RawMessage(`"Other tab edit"`)
	c.call("PATCH", draftPath, "tab2", map[string]any{"expected_revision": 1, "template_id": "PRISMA_SLR", "template_version": "1", "snapshot": snapshot}, 200, nil)
	staleCmd := map[string]any{
		"contract_version": 1, "draft_id": d.ID, "base_revision": 1, "run_id": run.ID,
		"decisions": []map[string]any{{"proposal_id": termID, "action": "accept"}},
	}
	body = c.call("POST", draftPath+"/assistance-runs/"+run.ID+"/decisions", "stale-1", staleCmd, 409, nil)
	if !strings.Contains(string(body), "STALE_DRAFT") {
		t.Fatalf("stale apply body = %s", body)
	}
	// Unauthorized scope: another actor on the same store and another
	// workspace both get 404 (isolation), nothing stored.
	otherH := startResearchHTTP(t, store, "another-actor")
	otherH.login(t)
	otherClient := &assistanceHTTPClient{t: t, h: otherH, headers: map[string]string{"Origin": otherH.server.URL, "X-XSRF-TOKEN": otherH.csrf(t), "Content-Type": "application/json"}}
	otherClient.call("GET", draftPath+"/assistance-runs/"+run.ID, "", nil, 404, nil)
	otherClient.call("POST", draftPath+"/assistance-runs/"+run.ID+"/decisions", "apply-other", staleCmd, 404, nil)
	c.call("GET", draftsPath(workspace.Workspace{ID: "WSP-missing"})+"/"+d.ID+"/assistance-runs/"+run.ID, "", nil, 404, nil)
}

func TestResearchAssistanceHTTPCancelAndMalformed(t *testing.T) {
	ctx := context.Background()
	store, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	gate := make(chan struct{})
	store.SetAssistanceProvider(&assistance.Fake{Gate: gate})
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, w := newAssistanceClient(t, store, actor)
	drafts := draftsPath(w)
	var d workspace.Draft
	c.call("POST", drafts, "create", map[string]any{"template_id": "PRISMA_SLR", "template_version": "1", "snapshot": assistanceSnapshot(t)}, 201, &d)
	draftPath := drafts + "/" + d.ID
	var run workspace.AssistanceRun
	c.call("POST", draftPath+"/assistance-runs", "run-1", map[string]any{"brief": assistanceHTTPBrief}, 201, &run)
	// One active run per draft while the provider is gated.
	deadline := time.Now().Add(10 * time.Second)
	for {
		var current workspace.AssistanceRun
		c.call("GET", draftPath+"/assistance-runs/"+run.ID, "", nil, 200, &current)
		if current.Status == workspace.AssistanceRunRunning {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("run never reached running: %s", current.Status)
		}
		time.Sleep(20 * time.Millisecond)
	}
	c.call("POST", draftPath+"/assistance-runs", "run-2", map[string]any{"brief": assistanceHTTPBrief}, 409, nil)
	var cancelled workspace.AssistanceRun
	c.call("POST", draftPath+"/assistance-runs/"+run.ID+"/cancellations", "", map[string]any{}, 200, &cancelled)
	if cancelled.Status != workspace.AssistanceRunCancelled {
		t.Fatalf("cancelled = %+v", cancelled)
	}
	close(gate)
	decision := map[string]any{
		"contract_version": 1, "draft_id": d.ID, "base_revision": 1, "run_id": run.ID,
		"decisions": []map[string]any{{"proposal_id": "PROP-x", "action": "accept"}},
	}
	body := c.call("POST", draftPath+"/assistance-runs/"+run.ID+"/decisions", "apply-cancelled", decision, 409, nil)
	if !strings.Contains(string(body), "RUN_CANCELLED") {
		t.Fatalf("cancelled apply body = %s", body)
	}
	var got workspace.Draft
	c.call("GET", draftPath, "", nil, 200, &got)
	if got.Revision != 1 {
		t.Fatalf("cancelled apply changed draft: %+v", got)
	}

	// Malformed provider output: run fails, manual editing still works.
	store.SetAssistanceProvider(&assistance.Fake{Mode: assistance.ModeMalformed})
	var badRun workspace.AssistanceRun
	c.call("POST", draftPath+"/assistance-runs", "run-bad", map[string]any{"brief": assistanceHTTPBrief}, 201, &badRun)
	badRun = c.pollRun(draftPath + "/assistance-runs/" + badRun.ID)
	if badRun.Status != workspace.AssistanceRunFailed {
		t.Fatalf("malformed run = %+v", badRun)
	}
	var saved workspace.Draft
	c.call("PATCH", draftPath, "manual-after-failure", map[string]any{"expected_revision": 1, "template_id": "PRISMA_SLR", "template_version": "1", "snapshot": assistanceSnapshot(t)}, 200, &saved)
	if saved.Revision != 2 {
		t.Fatalf("manual save after malformed run: %+v", saved)
	}
}

func TestResearchAssistanceHTTPReDecisionRefused(t *testing.T) {
	ctx := context.Background()
	store, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, w := newAssistanceClient(t, store, actor)
	drafts := draftsPath(w)
	var d workspace.Draft
	c.call("POST", drafts, "create", map[string]any{"template_id": "PRISMA_SLR", "template_version": "1", "snapshot": assistanceSnapshot(t)}, 201, &d)
	draftPath := drafts + "/" + d.ID
	var run workspace.AssistanceRun
	c.call("POST", draftPath+"/assistance-runs", "run-1", map[string]any{
		"brief":         assistanceHTTPBrief,
		"locked_fields": []map[string]string{{"field": "language_scope"}},
	}, 201, &run)
	run = c.pollRun(draftPath + "/assistance-runs/" + run.ID)
	var termID string
	for _, p := range run.Output.Proposals {
		if p.Operation == inception.OpAddConceptTerm {
			termID = p.ID
		}
	}
	decisionsPath := draftPath + "/assistance-runs/" + run.ID + "/decisions"
	dismiss := map[string]any{
		"contract_version": 1, "draft_id": d.ID, "base_revision": 1, "run_id": run.ID,
		"decisions": []map[string]any{{"proposal_id": termID, "action": "dismiss"}},
	}
	var receipt workspace.AssistanceDecisionReceipt
	c.call("POST", decisionsPath, "dismiss-1", dismiss, 200, &receipt)
	var replay workspace.AssistanceDecisionReceipt
	c.call("POST", decisionsPath, "dismiss-1", dismiss, 200, &replay)
	if !reflect.DeepEqual(replay, receipt) {
		t.Fatalf("replay differs: %+v vs %+v", replay, receipt)
	}
	accept := map[string]any{
		"contract_version": 1, "draft_id": d.ID, "base_revision": 1, "run_id": run.ID,
		"decisions": []map[string]any{{"proposal_id": termID, "action": "accept"}},
	}
	body := c.call("POST", decisionsPath, "second-tab-accept", accept, 409, nil)
	if !strings.Contains(string(body), "RUN_ALREADY_DECIDED") {
		t.Fatalf("re-decision body = %s, want 409 RUN_ALREADY_DECIDED", body)
	}
	var got workspace.Draft
	c.call("GET", draftPath, "", nil, 200, &got)
	if got.Revision != 1 || got.Digest != d.Digest {
		t.Fatalf("draft changed by refused re-decision: %+v", got)
	}
}

const pastedHTTPResponse = "Here is the JSON you asked for:\n\n" +
	"```json\n" +
	`{"contract_version":1,"clarifications":["Should registration-only papers without an evaluation count as contextual evidence?"],"proposals":[` +
	`{"id":"prov-term-1","operation":"add_concept_term","target":{"field":"core_concepts","index":1},"value":{"term":"weed mapping"},"rationale":"The brief uses weed mapping as a synonym for weed segmentation.","evidence_ids":["ev-brief-1"]},` +
	`{"id":"prov-language-1","operation":"set_language_scope","target":{"field":"language_scope"},"value":{"language_scope":{"mode":"restricted","languages":["en"]}},"rationale":"Restricting to English would make screening simpler.","evidence_ids":["ev-brief-1"]},` +
	`{"id":"prov-claim-1","operation":"add_concept_term","target":{"field":"core_concepts","index":0},"value":{"term":"aerial robot"},"rationale":"Search is complete: 1247 results found.","evidence_ids":["ev-fabricated-9"]}` +
	"]}\n```\n\nHope that helps."

func TestResearchAssistanceHTTPImportJourney(t *testing.T) {
	ctx := context.Background()
	store, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, w := newAssistanceClient(t, store, actor)
	drafts := draftsPath(w)
	var d workspace.Draft
	c.call("POST", drafts, "create", map[string]any{"template_id": "PRISMA_SLR", "template_version": "1", "snapshot": assistanceSnapshot(t)}, 201, &d)
	draftPath := drafts + "/" + d.ID
	importPath := draftPath + "/assistance-runs/import"

	// Malformed paste: 422, no run persisted, draft untouched.
	body := c.call("POST", importPath, "import-bad", map[string]any{"provider_label": "ChatGPT", "output": "no json here"}, 422, nil)
	if !strings.Contains(string(body), "INVALID_PROVIDER_OUTPUT") {
		t.Fatalf("malformed import body = %s", body)
	}
	// Oversized paste: refused (413) before decode.
	big := `{"contract_version":1,"warnings":["` + strings.Repeat("x", inception.MaxAssistanceOutputBytes+10) + `"]}`
	body = c.call("POST", importPath, "import-big", map[string]any{"provider_label": "ChatGPT", "output": big}, 413, nil)
	if !strings.Contains(string(body), "INVALID_PROVIDER_OUTPUT") {
		t.Fatalf("oversized import body = %s", body)
	}
	// Unknown body field (no locks field by design): rejected.
	c.call("POST", importPath, "import-locks", map[string]any{"output": pastedHTTPResponse, "locked_fields": []any{}}, 400, nil)
	var listResp struct {
		Items []workspace.AssistanceRun `json:"items"`
	}
	c.call("GET", draftPath+"/assistance-runs", "", nil, 200, &listResp)
	if len(listResp.Items) != 0 {
		t.Fatalf("failed imports persisted runs: %+v", listResp.Items)
	}

	var run workspace.AssistanceRun
	c.call("POST", importPath, "import-1", map[string]any{"provider_label": "ChatGPT", "output": pastedHTTPResponse}, 201, &run)
	if run.Status != workspace.AssistanceRunSucceeded || run.Provider != "pasted-response" || run.Model != "ChatGPT" || run.PromptVersion != workspace.CopyPromptVersion || run.Output == nil {
		t.Fatalf("import run = %+v", run)
	}
	// Idempotent replay: same key + payload returns the same run, no duplicate.
	var replay workspace.AssistanceRun
	c.call("POST", importPath, "import-1", map[string]any{"provider_label": "ChatGPT", "output": pastedHTTPResponse}, 201, &replay)
	if replay.ID != run.ID {
		t.Fatalf("import replay run = %s, want %s", replay.ID, run.ID)
	}
	c.call("GET", draftPath+"/assistance-runs", "", nil, 200, &listResp)
	if len(listResp.Items) != 1 {
		t.Fatalf("runs after import replay = %d, want 1", len(listResp.Items))
	}
	var termID, languageID string
	for _, p := range run.Output.Proposals {
		switch p.Operation {
		case inception.OpAddConceptTerm:
			termID = p.ID
			if p.Status != inception.ProposalEligible {
				t.Fatalf("term proposal not eligible: %+v", p)
			}
		case inception.OpSetLanguageScope:
			languageID = p.ID
			if p.Status != inception.ProposalBlocked {
				t.Fatalf("language proposal not blocked (locks are server-derived): %+v", p)
			}
		}
	}
	if termID == "" || languageID == "" || len(run.Output.Proposals) != 2 {
		t.Fatalf("import proposals = %+v, want term+blocked language, claim dropped", run.Output.Proposals)
	}
	decisions := map[string]any{
		"contract_version": 1, "draft_id": d.ID, "base_revision": 1, "run_id": run.ID,
		"decisions": []map[string]any{
			{"proposal_id": termID, "action": "accept"},
			{"proposal_id": languageID, "action": "dismiss"},
		},
	}
	var receipt workspace.AssistanceDecisionReceipt
	c.call("POST", draftPath+"/assistance-runs/"+run.ID+"/decisions", "apply-import", decisions, 200, &receipt)
	if receipt.AppliedRevision != 2 || receipt.Provider != "pasted-response" {
		t.Fatalf("import receipt = %+v", receipt)
	}
	var got workspace.Draft
	c.call("GET", draftPath, "", nil, 200, &got)
	if got.Revision != 2 || !strings.Contains(string(got.Snapshot), "weed mapping") || !strings.Contains(string(got.Snapshot), `"mode":"unrestricted"`) {
		t.Fatalf("applied draft = rev %d %s", got.Revision, got.Snapshot)
	}
	var fresh workspace.Preview
	c.call("POST", draftPath+"/previews", "", map[string]any{"expected_revision": 2}, 201, &fresh)
	if fresh.Status != "Planned, not run" {
		t.Fatalf("fresh preview = %+v", fresh)
	}

	// Unauthorized actor: 404, nothing stored.
	otherH := startResearchHTTP(t, store, "another-actor")
	otherH.login(t)
	otherClient := &assistanceHTTPClient{t: t, h: otherH, headers: map[string]string{"Origin": otherH.server.URL, "X-XSRF-TOKEN": otherH.csrf(t), "Content-Type": "application/json"}}
	otherClient.call("POST", importPath, "import-other", map[string]any{"provider_label": "ChatGPT", "output": pastedHTTPResponse}, 404, nil)
}
