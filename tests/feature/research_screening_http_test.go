package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"app/internal/workspace"
)

func TestResearchScreeningHTTPJourney(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := store.Create(ctx, actor, "screening-ws", "Screening")
	if err != nil {
		t.Fatal(err)
	}
	reviewID, protocolFingerprint, _ := confirmedReviewForCorpus(t, store, actor, ws.ID, "screen")

	fixture := loadPhase3Fixture(t)
	sourcesByKey := map[string]struct{ Label, FileName, Content string }{}
	for _, source := range fixture.Sources {
		fileName := source.Key + ".ris"
		if source.Format == "nbib" {
			fileName = source.Key + "-set.nbib"
		}
		sourcesByKey[source.Key] = struct{ Label, FileName, Content string }{source.Label, fileName, source.Content}
	}

	h := startResearchHTTP(t, store, actor)
	h.login(t)
	corpusBase := "/api/v1/research/workspaces/" + ws.ID + "/reviews/" + reviewID + "/corpus"

	for _, key := range []string{"pubmed", "ieee"} {
		src := sourcesByKey[key]
		status, body := h.stageCorpus(t, corpusBase+"/sources", "stage-"+key, src.Label, src.FileName, []byte(src.Content))
		if status != http.StatusCreated {
			t.Fatalf("stage %s: %d %s", key, status, body)
		}
	}
	headers := headersFor(h, t)
	headers["Idempotency-Key"] = "accept-screening"
	headers["Content-Type"] = "application/json"
	status, body := h.request(t, "POST", corpusBase+"/accept", "{}", headers)
	if status != http.StatusCreated {
		t.Fatalf("accept: %d %s", status, body)
	}
	var snapshot workspace.CorpusSnapshot
	if err := json.Unmarshal(body, &snapshot); err != nil || snapshot.StudyCount != 5 {
		t.Fatalf("snapshot: %s %v", body, err)
	}

	post := func(path, key string, payload any) (int, []byte) {
		t.Helper()
		hdrs := headersFor(h, t)
		hdrs["Idempotency-Key"] = key
		hdrs["Content-Type"] = "application/json"
		raw, _ := json.Marshal(payload)
		return h.request(t, "POST", path, string(raw), hdrs)
	}
	get := func(path string) (int, []byte) {
		t.Helper()
		return h.request(t, "GET", path, "", headersFor(h, t))
	}

	// Create the screening batch bound to the accepted snapshot + protocol.
	status, body = post(corpusBase+"/screening-batches", "batch-1", map[string]any{})
	if status != http.StatusCreated {
		t.Fatalf("create batch: %d %s", status, body)
	}
	var batch workspace.ScreeningBatch
	if err := json.Unmarshal(body, &batch); err != nil {
		t.Fatal(err)
	}
	// Retry same key and new key return the one batch.
	status, body = post(corpusBase+"/screening-batches", "batch-1", map[string]any{})
	var retryBatch workspace.ScreeningBatch
	_ = json.Unmarshal(body, &retryBatch)
	if status != http.StatusCreated || retryBatch.ID != batch.ID {
		t.Fatalf("create batch replay: %d %s", status, body)
	}
	status, body = post(corpusBase+"/screening-batches", "batch-2", map[string]any{})
	_ = json.Unmarshal(body, &retryBatch)
	if status != http.StatusCreated || retryBatch.ID != batch.ID {
		t.Fatalf("create batch new key: %d %s", status, body)
	}
	if batch.SnapshotID != snapshot.ID || batch.SnapshotFingerprint != snapshot.Fingerprint ||
		batch.ProtocolFingerprint != protocolFingerprint || batch.BatchSHA256 == "" {
		t.Fatalf("batch binding: %+v snapshot=%+v", batch, snapshot)
	}
	batchBase := corpusBase + "/screening-batches/" + batch.ID

	getBatch := func(query string) workspace.ScreeningBatch {
		t.Helper()
		st, b := get(batchBase + query)
		if st != 200 {
			t.Fatalf("get batch %s: %d %s", query, st, b)
		}
		var view workspace.ScreeningBatch
		if err := json.Unmarshal(b, &view); err != nil {
			t.Fatal(err)
		}
		return view
	}
	studyIDByTitle := func(fragment string) string {
		for _, study := range getBatch("?seat=Researcher%20A").Studies {
			if study.Title != nil && strings.Contains(*study.Title, fragment) {
				return study.ID
			}
		}
		t.Fatalf("study %q not found", fragment)
		return ""
	}
	deepID := studyIDByTitle("Deep learning weed detection")
	hypID := studyIDByTitle("Hyperspectral weed discrimination")
	semID := studyIDByTitle("Semantic segmentation")
	droneID := studyIDByTitle("Drone crop scouting")
	fieldID := studyIDByTitle("Field notes on grass weed pressure")

	eventCount := func() int {
		total := 0
		for _, study := range getBatch("?adjudicator=1").Studies {
			total += len(study.Events)
		}
		return total
	}
	votePath := func(studyID string) string {
		return batchBase + "/studies/" + studyID + "/votes"
	}
	vote := func(studyID, key string, payload map[string]any) (int, workspace.ScreeningEvent, []byte) {
		t.Helper()
		st, b := post(votePath(studyID), key, payload)
		var ev workspace.ScreeningEvent
		_ = json.Unmarshal(b, &ev)
		return st, ev, b
	}

	const seatA = "Researcher A"
	const seatB = "Researcher B"

	binding := map[string]any{
		"protocol_fingerprint": batch.ProtocolFingerprint,
		"snapshot_fingerprint": batch.SnapshotFingerprint,
	}
	withBinding := func(payload map[string]any) map[string]any {
		for k, v := range binding {
			payload[k] = v
		}
		return payload
	}

	// Step 1: A INCLUDE on deep-learning.
	step1 := withBinding(map[string]any{"seat": seatA, "outcome": "INCLUDE"})
	status, ev1, body := vote(deepID, "vote-1", step1)
	if status != http.StatusCreated || ev1.ID == "" || ev1.Outcome != "INCLUDE" || ev1.Seat != seatA || ev1.Actor != actor {
		t.Fatalf("step1: %d %s ev=%+v", status, body, ev1)
	}
	// Step 2: replay byte-identical -> duplicate original, nothing new stored.
	status, replayEv, body := vote(deepID, "vote-1", step1)
	if status != http.StatusCreated || replayEv.ID != ev1.ID || eventCount() != 1 {
		t.Fatalf("step2 replay: %d %s count=%d", status, body, eventCount())
	}
	// Step 3: same key, changed outcome -> 409, nothing stored.
	status, _, body = vote(deepID, "vote-1", withBinding(map[string]any{"seat": seatA, "outcome": "EXCLUDE", "reason_code": "EXC-01"}))
	if status != http.StatusConflict || eventCount() != 1 {
		t.Fatalf("step3 conflict: %d %s count=%d", status, body, eventCount())
	}
	// Step 4: B EXCLUDE+EXC-01 accepted as an independent head.
	status, ev4, body := vote(deepID, "vote-4", map[string]any{"seat": seatB, "outcome": "EXCLUDE", "reason_code": "EXC-01"})
	if status != http.StatusCreated || ev4.ID == "" {
		t.Fatalf("step4: %d %s", status, body)
	}
	// Blindness: seat A view shows only A (INCLUDE) and never B's event.
	st, blindBody := get(batchBase + "?seat=Researcher%20A")
	if st != 200 || strings.Contains(string(blindBody), ev4.ID) || strings.Contains(string(blindBody), seatB) {
		t.Fatalf("blind seat A view leaked B: %d %s", st, blindBody)
	}
	var blindView workspace.ScreeningBatch
	_ = json.Unmarshal(blindBody, &blindView)
	for _, study := range blindView.Studies {
		if study.ID == deepID {
			if study.OwnHead == nil || study.OwnHead.ID != ev1.ID || study.OwnHead.Outcome != "INCLUDE" {
				t.Fatalf("blind A deep head: %+v", study.OwnHead)
			}
		}
	}
	// Adjudicator view contains both heads.
	adjView := getBatch("?adjudicator=1")
	foundBoth := false
	for _, study := range adjView.Studies {
		if study.ID == deepID {
			ids := map[string]bool{}
			for _, head := range study.Heads {
				ids[head.ID] = true
			}
			foundBoth = ids[ev1.ID] && ids[ev4.ID] && study.Disagreement
		}
	}
	if !foundBoth {
		t.Fatalf("adjudicator deep view missing both heads: %+v", adjView.Studies)
	}
	// Step 5: B supersedes own EXCLUDE with INCLUDE.
	status, ev5, body := vote(deepID, "vote-5", map[string]any{"seat": seatB, "outcome": "INCLUDE", "supersedes_id": ev4.ID})
	if status != http.StatusCreated || ev5.SupersedesID == nil || *ev5.SupersedesID != ev4.ID {
		t.Fatalf("step5: %d %s ev=%+v", status, body, ev5)
	}
	// Step 6: A INCLUDE drone.
	status, ev6, body := vote(droneID, "vote-6", map[string]any{"seat": seatA, "outcome": "INCLUDE"})
	if status != http.StatusCreated {
		t.Fatalf("step6: %d %s", status, body)
	}
	// Step 7: A supersedes drone INCLUDE with MAYBE (reopen).
	status, ev7, body := vote(droneID, "vote-7", map[string]any{"seat": seatA, "outcome": "MAYBE", "supersedes_id": ev6.ID})
	if status != http.StatusCreated || ev7.Outcome != "MAYBE" {
		t.Fatalf("step7: %d %s ev=%+v", status, body, ev7)
	}
	beforeRefusals := eventCount()
	// Step 8: stale binding echo -> 409 STALE_BINDING, nothing stored.
	stalePayload := map[string]any{"seat": seatA, "outcome": "INCLUDE", "protocol_fingerprint": "sha256:forged", "snapshot_fingerprint": batch.SnapshotFingerprint}
	status, _, body = vote(hypID, "vote-8", stalePayload)
	if status != http.StatusConflict || !strings.Contains(string(body), "STALE_BINDING") || eventCount() != beforeRefusals {
		t.Fatalf("step8 stale: %d %s count=%d", status, body, eventCount())
	}
	// Step 9: EXCLUDE without reason -> 422 REASON_CODE_INVALID, nothing stored.
	status, _, body = vote(hypID, "vote-9", map[string]any{"seat": seatA, "outcome": "EXCLUDE"})
	if status != http.StatusUnprocessableEntity || !strings.Contains(string(body), "REASON_CODE_INVALID") || eventCount() != beforeRefusals {
		t.Fatalf("step9 reason: %d %s count=%d", status, body, eventCount())
	}

	collect := func(key string) (int, []byte) {
		t.Helper()
		return post(batchBase+"/collect", key, map[string]any{})
	}
	parseRefusals := func(b []byte) []workspace.CollectRefusal {
		var parsed struct {
			Detail struct {
				Code    string                     `json:"code"`
				Reasons []workspace.CollectRefusal `json:"reasons"`
			} `json:"detail"`
		}
		_ = json.Unmarshal(b, &parsed)
		return parsed.Detail.Reasons
	}
	reasonByStudy := func(reasons []workspace.CollectRefusal) map[string]string {
		out := map[string]string{}
		for _, r := range reasons {
			out[r.StudyID] = r.Reason
		}
		return out
	}

	// Collect refused: hyperspectral/semantic/field-notes undecided after steps.
	status, body = collect("collect-1")
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("collect after steps: %d %s", status, body)
	}
	reasons := reasonByStudy(parseRefusals(body))
	if reasons[hypID] != "undecided" || reasons[semID] != "undecided" || reasons[fieldID] != "undecided" || len(reasons) != 3 {
		t.Fatalf("collect refusals after steps: %v body=%s", reasons, body)
	}

	// Dual disagreement on hyperspectral: A INCLUDE, B EXCLUDE.
	status, hypA, body := vote(hypID, "hyp-a", map[string]any{"seat": seatA, "outcome": "INCLUDE"})
	if status != http.StatusCreated {
		t.Fatalf("hyp A: %d %s", status, body)
	}
	status, hypB, body := vote(hypID, "hyp-b", map[string]any{"seat": seatB, "outcome": "EXCLUDE", "reason_code": "EXC-01"})
	if status != http.StatusCreated {
		t.Fatalf("hyp B: %d %s", status, body)
	}
	// INCLUDE with a reason code is also refused.
	status, _, body = vote(semID, "sem-bad-reason", map[string]any{"seat": seatA, "outcome": "INCLUDE", "reason_code": "EXC-01"})
	if status != http.StatusUnprocessableEntity || !strings.Contains(string(body), "REASON_CODE_INVALID") {
		t.Fatalf("include with reason: %d %s", status, body)
	}
	// Collect still refused on disagreement.
	status, body = collect("collect-2")
	reasons = reasonByStudy(parseRefusals(body))
	if status != http.StatusUnprocessableEntity || reasons[hypID] != "disagreement_requires_adjudication" {
		t.Fatalf("collect disagreement: %d %s reasons=%v", status, body, reasons)
	}

	adjPath := batchBase + "/studies/" + hypID + "/adjudications"
	adjudicate := func(key string, parents []string) (int, workspace.ScreeningEvent, []byte) {
		t.Helper()
		st, b := post(adjPath, key, map[string]any{
			"seat": seatA, "outcome": "INCLUDE", "note": "Full text confirms relevance",
			"parent_ids": parents,
		})
		var ev workspace.ScreeningEvent
		_ = json.Unmarshal(b, &ev)
		return st, ev, b
	}
	// Only one parent -> 422.
	status, _, body = adjudicate("adj-1", []string{hypA.ID})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("adjudicate one parent: %d %s", status, body)
	}
	// Wrong parents (deep-learning events) -> 422.
	status, _, body = adjudicate("adj-2", []string{ev1.ID, ev5.ID})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("adjudicate wrong parents: %d %s", status, body)
	}
	// Correct both parents (reversed order) -> accepted.
	status, adjEv, body := adjudicate("adj-3", []string{hypB.ID, hypA.ID})
	if status != http.StatusCreated || adjEv.ID == "" || adjEv.Kind != "adjudication" || len(adjEv.ParentIDs) != 2 {
		t.Fatalf("adjudicate correct: %d %s ev=%+v", status, body, adjEv)
	}

	// Complete the remaining studies.
	for _, payload := range []struct {
		study, key, seatId, outcome, reason string
	}{
		{semID, "sem-a", seatA, "INCLUDE", ""},
		{semID, "sem-b", seatB, "INCLUDE", ""},
		{droneID, "drone-b", seatB, "MAYBE", ""},
		{fieldID, "field-a", seatA, "EXCLUDE", "EXC-02"},
		{fieldID, "field-b", seatB, "EXCLUDE", "EXC-02"},
	} {
		p := map[string]any{"seat": payload.seatId, "outcome": payload.outcome}
		if payload.reason != "" {
			p["reason_code"] = payload.reason
		}
		st, _, b := vote(payload.study, payload.key, p)
		if st != http.StatusCreated {
			t.Fatalf("complete %s (%s): %d %s", payload.key, payload.outcome, st, b)
		}
	}

	// Collect succeeds with consensus + adjudication finals.
	status, body = collect("collect-final")
	if status != http.StatusCreated {
		t.Fatalf("collect final: %d %s", status, body)
	}
	var collection workspace.ScreeningCollection
	if err := json.Unmarshal(body, &collection); err != nil {
		t.Fatal(err)
	}
	finalByStudy := map[string]workspace.ScreeningFinal{}
	for _, f := range collection.Finals {
		finalByStudy[f.StudyID] = f
	}
	if len(finalByStudy) != 5 {
		t.Fatalf("finals: %+v", collection.Finals)
	}
	deepFinal := finalByStudy[deepID]
	if deepFinal.Outcome != "INCLUDE" || deepFinal.Source != "consensus" || len(deepFinal.ParentIDs) != 2 ||
		!(containsStr(deepFinal.ParentIDs, ev1.ID) && containsStr(deepFinal.ParentIDs, ev5.ID)) {
		t.Fatalf("deep final: %+v ev1=%s ev5=%s", deepFinal, ev1.ID, ev5.ID)
	}
	hypFinal := finalByStudy[hypID]
	if hypFinal.Outcome != "INCLUDE" || hypFinal.Source != "adjudication" || len(hypFinal.ParentIDs) != 2 ||
		!(containsStr(hypFinal.ParentIDs, hypA.ID) && containsStr(hypFinal.ParentIDs, hypB.ID)) {
		t.Fatalf("hyp final: %+v", hypFinal)
	}
	if finalByStudy[droneID].Outcome != "MAYBE" || finalByStudy[droneID].Source != "consensus" {
		t.Fatalf("drone final: %+v", finalByStudy[droneID])
	}
	if finalByStudy[fieldID].Outcome != "EXCLUDE" || finalByStudy[semID].Outcome != "INCLUDE" {
		t.Fatalf("remaining finals: %+v", finalByStudy)
	}
	// Collect replay (same key) and new key both return the original collection.
	status, body = collect("collect-final")
	var replayColl workspace.ScreeningCollection
	_ = json.Unmarshal(body, &replayColl)
	if status != http.StatusCreated || replayColl.ID != collection.ID || replayColl.DataDigest != collection.DataDigest {
		t.Fatalf("collect replay: %d %s", status, body)
	}
	status, body = collect("collect-again")
	_ = json.Unmarshal(body, &replayColl)
	if status != http.StatusCreated || replayColl.ID != collection.ID {
		t.Fatalf("collect new key: %d %s", status, body)
	}
	// GET collection.
	status, body = get(batchBase + "/collection")
	_ = json.Unmarshal(body, &replayColl)
	if status != 200 || replayColl.ID != collection.ID || len(replayColl.Finals) != 5 {
		t.Fatalf("get collection: %d %s", status, body)
	}
	// Votes after collection are refused.
	status, _, body = vote(semID, "post-collect-vote", map[string]any{"seat": seatA, "outcome": "EXCLUDE", "reason_code": "EXC-01"})
	if status != http.StatusConflict || !strings.Contains(string(body), "ALREADY_COLLECTED") {
		t.Fatalf("vote after collect: %d %s", status, body)
	}
	// Final blindness: seat A view contains no B votes and no adjudication outcome leak beyond own heads.
	st, blindBody = get(batchBase + "?seat=Researcher%20A")
	if st != 200 || strings.Contains(string(blindBody), hypB.ID) || strings.Contains(string(blindBody), adjEv.ID) {
		t.Fatalf("final blind view leaked: %d %s", st, blindBody)
	}
	// Other actor isolation.
	other := startResearchHTTP(t, store, "another-actor")
	other.login(t)
	if st, _ := other.request(t, "GET", batchBase+"?seat=Researcher%20A", "", nil); st != http.StatusNotFound {
		t.Fatalf("other actor batch: %d", st)
	}
	other.close()
}

func containsStr(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
