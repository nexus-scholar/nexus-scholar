package workspace

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"app/internal/discovery"
	"app/internal/recon"
)

func reconDiscoveryRun(t *testing.T, ctx context.Context, s *Store, actor, workspaceID, draftID, key string, records ...discovery.Record) DiscoveryRun {
	t.Helper()
	s.SetDiscoveryProviders(discoveryRegistry(records...))
	run, err := s.StartDiscovery(ctx, actor, workspaceID, key, DiscoveryOptions{
		Scope: DiscoveryScope{Kind: "draft", ID: draftID}, Purpose: discovery.PurposeExploratory,
	})
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func reconRecords() []discovery.Record {
	year := 2022
	return []discovery.Record{
		{ProviderID: "W1", Title: "Weed segmentation with UAVs", Abstract: "Multispectral imagery improves segmentation.", DOI: "10.1/one", Year: &year},
		{ProviderID: "W2", Title: "Grape disease detection", Abstract: "A deep learning baseline with mAP@0.5.", DOI: "10.1/two", Year: &year},
	}
}

func TestReconFreezeCopiesCompletedRunAndAudits(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	run := reconDiscoveryRun(t, ctx, s, actor, w.ID, d.ID, "recon-run", reconRecords()...)

	session, err := s.FreezeReconSession(ctx, actor, w.ID, d.ID, d.Revision, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if session.ID == "" || session.Status != reconSessionCurrent || session.DraftID != d.ID || session.DraftRevision != d.Revision {
		t.Fatalf("unexpected session: %+v", session)
	}
	if session.Pool.RecordCount != 2 || session.Pool.SourceDiscoveryRunID != run.ID || session.Pool.Fingerprint == "" {
		t.Fatalf("pool summary: %+v", session.Pool)
	}
	if session.Pool.SourceDataDigest == "" {
		t.Fatal("the verified discovery data digest was not recorded")
	}
	scope := session.Pool.Scope
	if !strings.Contains(scope.Topic, "weed segmentation") || scope.YearMin == nil || *scope.YearMin != 2015 || scope.YearMax == nil || *scope.YearMax != 2026 {
		t.Fatalf("scope was not taken from the stored request: %+v", scope)
	}
	if scope.LineageID != reconLineageID(d.ID, d.Revision) {
		t.Fatalf("lineage = %q", scope.LineageID)
	}
	if session.Pool.Gate.Sufficient || session.Pool.Gate.NDocs != 2 {
		t.Fatalf("thin pool gate: %+v", session.Pool.Gate)
	}
	if session.Payload != nil || session.PayloadDigest != "" {
		t.Fatalf("a fresh session must not carry a payload: %+v", session)
	}

	read, err := s.GetReconSession(ctx, actor, w.ID, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if read.Pool.Fingerprint != session.Pool.Fingerprint || read.Pool.RecordCount != 2 || read.Replayed {
		t.Fatalf("read-back: %+v", read)
	}
	if _, err := s.VerifyAudit(ctx, actor, w.ID); err != nil {
		t.Fatalf("freeze broke the audit chain: %v", err)
	}
	history, err := s.AuditHistory(ctx, actor, w.ID, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, event := range history.Events {
		if event.Parsed != nil && event.Parsed["action"] == "recon_session" && event.Parsed["object_id"] == session.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("recon session was not audited: %+v", history.Events)
	}
}

func TestReconFreezeRefusesIncompleteEmptyAndTamperedRuns(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)

	empty := reconDiscoveryRun(t, ctx, s, actor, w.ID, d.ID, "recon-empty")
	var invalid *ReconInvalid
	if _, err := s.FreezeReconSession(ctx, actor, w.ID, d.ID, d.Revision, empty.ID); !errors.As(err, &invalid) || invalid.Field != "discovery_run_id" {
		t.Fatalf("empty run was not refused: %v", err)
	}

	openalex := discovery.NewFake(reconRecords()...)
	openalex.Key, openalex.Label = "openalex", "OpenAlex"
	openalex.Err = errors.New("provider exploded")
	crossref := discovery.NewFake()
	crossref.Key, crossref.Label = "crossref", "Crossref"
	s.SetDiscoveryProviders(discovery.NewRegistry(openalex, crossref))
	partial, err := s.StartDiscovery(ctx, actor, w.ID, "recon-partial", DiscoveryOptions{
		Scope: DiscoveryScope{Kind: "draft", ID: d.ID}, Purpose: discovery.PurposeExploratory,
	})
	if err != nil || partial.Status != discovery.RunPartial {
		t.Fatalf("partial run: %+v %v", partial, err)
	}
	if _, err := s.FreezeReconSession(ctx, actor, w.ID, d.ID, d.Revision, partial.ID); !errors.As(err, &invalid) {
		t.Fatalf("partial run was not refused: %v", err)
	}

	tampered := reconDiscoveryRun(t, ctx, s, actor, w.ID, d.ID, "recon-tampered", reconRecords()...)
	db, err := s.draftDB(ctx, actor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE discovery_records SET record='{"provider_id":"W1","title":"Tampered"}' WHERE run_id=?`, tampered.ID); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	if _, err := s.FreezeReconSession(ctx, actor, w.ID, d.ID, d.Revision, tampered.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("tampered run was trusted: %v", err)
	}
}

func TestReconFreezeBindsRevisionAndRefusesStaleDraft(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	run := reconDiscoveryRun(t, ctx, s, actor, w.ID, d.ID, "recon-bind", reconRecords()...)

	edited, err := s.SaveDraft(ctx, actor, w.ID, d.ID, "recon-edit", d.Revision, d.TemplateID, d.TemplateVersion, discoveryEditedSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	var stale *StaleDraftError
	if _, err := s.FreezeReconSession(ctx, actor, w.ID, d.ID, d.Revision, run.ID); !errors.As(err, &stale) || stale.CurrentRevision != edited.Revision {
		t.Fatalf("stale revision was not refused: %v", err)
	}
	var invalid *ReconInvalid
	if _, err := s.FreezeReconSession(ctx, actor, w.ID, d.ID, edited.Revision, run.ID); !errors.As(err, &invalid) || invalid.Field != "discovery_run_id" {
		t.Fatalf("run planned against another revision was accepted: %v", err)
	}
	if _, err := s.FreezeReconSession(ctx, "another-owner", w.ID, d.ID, edited.Revision, run.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-actor freeze was not refused: %v", err)
	}
}

func TestReconOneCurrentSessionPerDraftRevision(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	firstRun := reconDiscoveryRun(t, ctx, s, actor, w.ID, d.ID, "recon-first", reconRecords()...)
	first, err := s.FreezeReconSession(ctx, actor, w.ID, d.ID, d.Revision, firstRun.ID)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := s.FreezeReconSession(ctx, actor, w.ID, d.ID, d.Revision, firstRun.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !replayed.Replayed || replayed.ID != first.ID || replayed.Pool.Fingerprint != first.Pool.Fingerprint {
		t.Fatalf("exact replay: %+v", replayed)
	}

	secondRun := reconDiscoveryRun(t, ctx, s, actor, w.ID, d.ID, "recon-second", reconRecords()...)
	if _, err := s.FreezeReconSession(ctx, actor, w.ID, d.ID, d.Revision, secondRun.ID); !errors.Is(err, ErrReconSessionActive) {
		t.Fatalf("second current origin was not refused: %v", err)
	}

	edited, err := s.SaveDraft(ctx, actor, w.ID, d.ID, "recon-next-revision", d.Revision, d.TemplateID, d.TemplateVersion, discoveryEditedSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	nextRun := reconDiscoveryRun(t, ctx, s, actor, w.ID, d.ID, "recon-next", reconRecords()...)
	next, err := s.FreezeReconSession(ctx, actor, w.ID, d.ID, edited.Revision, nextRun.ID)
	if err != nil {
		t.Fatal(err)
	}
	if next.DraftRevision != edited.Revision || next.ID == first.ID {
		t.Fatalf("new revision origin: %+v", next)
	}
}

func TestReconSessionExposesDeterministicBindableDirections(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	session := reconFreeze(t, ctx, s, actor, w, d, "recon-directions", reconRichRecords(12)...)
	if len(session.Directions) != 0 {
		t.Fatalf("a fresh session exposed directions: %+v", session.Directions)
	}

	distilled, err := s.DistillReconSession(ctx, actor, w.ID, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(distilled.Directions) == 0 {
		t.Fatal("the distilled session exposed no directions")
	}
	read, err := s.GetReconSession(ctx, actor, w.ID, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(read.Directions, distilled.Directions) {
		t.Fatalf("read-back directions differ: %+v want %+v", read.Directions, distilled.Directions)
	}
	again, err := s.GetReconSession(ctx, actor, w.ID, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again.Directions, read.Directions) {
		t.Fatalf("directions are not deterministic: %+v then %+v", read.Directions, again.Directions)
	}

	derived := recon.GroundedDirections(read.Payload.MicroTaxonomy)
	if len(derived) != len(read.Directions) {
		t.Fatalf("exposed %d directions, the payload derives %d", len(read.Directions), len(derived))
	}
	for i, direction := range derived {
		exposed := read.Directions[i]
		if exposed.Label != direction.Label || exposed.Concept != direction.Concept ||
			exposed.ObservedIn != len(direction.AnchorDOIs) || !equalStrings(exposed.AnchorDOIs, direction.AnchorDOIs) ||
			exposed.Detail != direction.Detail || exposed.Source != reconChoicePool || !exposed.Grounded {
			t.Fatalf("direction %d: exposed %+v, derived %+v", i, exposed, direction)
		}
	}

	chosen := read.Directions[0]
	binding, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Direction: chosen.Label})
	if err != nil {
		t.Fatalf("bind refused an exposed direction %q: %v", chosen.Label, err)
	}
	if !reflect.DeepEqual(binding.Direction, chosen) {
		t.Fatalf("bound direction %+v differs from the exposed one %+v", binding.Direction, chosen)
	}
}

func TestReconDistillPersistsPayloadAndRefusesStalePool(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	run := reconDiscoveryRun(t, ctx, s, actor, w.ID, d.ID, "recon-distill", reconRecords()...)
	session, err := s.FreezeReconSession(ctx, actor, w.ID, d.ID, d.Revision, run.ID)
	if err != nil {
		t.Fatal(err)
	}

	distilled, err := s.DistillReconSession(ctx, actor, w.ID, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if distilled.Payload == nil || distilled.PayloadDigest == "" || distilled.DistillerVersion != recon.DistillerVersion {
		t.Fatalf("distillation was not persisted: %+v", distilled)
	}
	payload := distilled.Payload
	if payload.LineageID != session.Pool.Scope.LineageID || payload.Version != recon.DistillerVersion || payload.LexiconVersion != recon.DefaultLexiconVersion {
		t.Fatalf("payload identity: %+v", payload)
	}
	if len(payload.MicroTaxonomy) == 0 || payload.Metrics["mAP"] != 1 {
		t.Fatalf("payload evidence: %+v", payload)
	}
	if digest, err := payload.Digest(); err != nil || digest != distilled.PayloadDigest {
		t.Fatalf("payload digest %q %v, stored %q", digest, err, distilled.PayloadDigest)
	}

	again, err := s.DistillReconSession(ctx, actor, w.ID, session.ID)
	if err != nil || again.PayloadDigest != distilled.PayloadDigest {
		t.Fatalf("re-distill replay: %+v %v", again, err)
	}
	read, err := s.GetReconSession(ctx, actor, w.ID, session.ID)
	if err != nil || read.Payload == nil || read.PayloadDigest != distilled.PayloadDigest {
		t.Fatalf("payload read-back: %+v %v", read, err)
	}

	db, err := s.draftDB(ctx, actor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	var stored []byte
	if err = db.QueryRowContext(ctx, `SELECT pool FROM recon_pools WHERE id=?`, session.Pool.ID).Scan(&stored); err != nil {
		db.Close()
		t.Fatal(err)
	}
	tampered := bytes.Replace(stored, []byte("Weed segmentation with UAVs"), []byte("Weed segmentation with UAVs, retitled"), 1)
	if bytes.Equal(tampered, stored) {
		db.Close()
		t.Fatal("test pool did not contain the expected title")
	}
	if _, err = db.ExecContext(ctx, `UPDATE recon_pools SET pool=? WHERE id=?`, tampered, session.Pool.ID); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	if _, err := s.GetReconSession(ctx, actor, w.ID, session.ID); !errors.Is(err, ErrReconPoolStale) {
		t.Fatalf("tampered pool was trusted: %v", err)
	}
	if _, err := s.DistillReconSession(ctx, actor, w.ID, session.ID); !errors.Is(err, ErrReconPoolStale) {
		t.Fatalf("tampered pool was re-distilled: %v", err)
	}
}
