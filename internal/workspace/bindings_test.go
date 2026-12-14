package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"app/internal/discovery"
	"app/internal/recon"
)

func reconRichRecords(n int) []discovery.Record {
	records := make([]discovery.Record, 0, n)
	for i := 0; i < n; i++ {
		year := 2020 + i%5
		records = append(records, discovery.Record{
			ProviderID: fmt.Sprintf("W%d", i),
			Title:      fmt.Sprintf("Weed detection for field %d", i),
			Abstract:   "Weed detection improves precision agriculture.",
			DOI:        fmt.Sprintf("10.1000/weed-%03d", i),
			Year:       &year,
		})
	}
	return records
}

func reconFreeze(t *testing.T, ctx context.Context, s *Store, actor string, w Workspace, d Draft, key string, records ...discovery.Record) ReconSession {
	t.Helper()
	run := reconDiscoveryRun(t, ctx, s, actor, w.ID, d.ID, key, records...)
	session, err := s.FreezeReconSession(ctx, actor, w.ID, d.ID, d.Revision, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func reconDirections(t *testing.T, ctx context.Context, s *Store, actor, workspaceID, sessionID string) []recon.Direction {
	t.Helper()
	distilled, err := s.DistillReconSession(ctx, actor, workspaceID, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if distilled.Payload == nil {
		t.Fatal("distillation returned no payload")
	}
	return recon.GroundedDirections(distilled.Payload.MicroTaxonomy)
}

func TestReconBindRecordsServerDerivedEvidenceAndAudits(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	session := reconFreeze(t, ctx, s, actor, w, d, "bind-rich", reconRichRecords(12)...)
	directions := reconDirections(t, ctx, s, actor, w.ID, session.ID)
	if len(directions) == 0 {
		t.Fatal("the rich pool derived no directions")
	}
	chosen := directions[0]

	binding, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Direction: chosen.Label, BaseUpdatedAt: d.Digest})
	if err != nil {
		t.Fatal(err)
	}
	if binding.ID == "" || binding.Status != reconBindingCurrent || binding.Choice != reconChoicePool ||
		binding.DraftID != d.ID || binding.DraftRevision != d.Revision || binding.SessionID != session.ID ||
		binding.PoolFingerprint != session.Pool.Fingerprint || binding.PayloadDigest == "" ||
		binding.Direction.Label != chosen.Label || !binding.Direction.Grounded || binding.Direction.Source != reconChoicePool {
		t.Fatalf("unexpected binding: %+v", binding)
	}
	if len(binding.Anchors) < recon.MinDirectionAnchors || !equalStrings(binding.Anchors, chosen.AnchorDOIs) {
		t.Fatalf("anchors were not the server-derived ones: %+v want %v", binding.Anchors, chosen.AnchorDOIs)
	}
	if len(binding.TermEvidence) == 0 || len(binding.AnchoredTerms) == 0 {
		t.Fatalf("evidence was not recorded: %+v", binding)
	}
	if binding.Scope.Topic != session.Pool.Scope.Topic || !sameOptionalInt(binding.Scope.YearMin, session.Pool.Scope.YearMin) ||
		!sameOptionalInt(binding.Scope.YearMax, session.Pool.Scope.YearMax) || !equalStrings(binding.Scope.Languages, session.Pool.Scope.Languages) {
		t.Fatalf("scope was not recorded: %+v want %+v", binding.Scope, session.Pool.Scope)
	}

	read, err := s.GetReconBinding(ctx, actor, w.ID, session.ID)
	if err != nil || read.ID != binding.ID || read.Stale {
		t.Fatalf("read-back: %+v %v", read, err)
	}
	if _, err := s.VerifyAudit(ctx, actor, w.ID); err != nil {
		t.Fatalf("binding broke the audit chain: %v", err)
	}
	history, err := s.AuditHistory(ctx, actor, w.ID, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, event := range history.Events {
		if event.Parsed != nil && event.Parsed["action"] == "recon_binding" && event.Parsed["object_id"] == binding.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("binding was not audited: %+v", history.Events)
	}
}

func TestReconBindRefusesStaleBaseAndRevision(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	session := reconFreeze(t, ctx, s, actor, w, d, "bind-base", reconRichRecords(12)...)
	directions := reconDirections(t, ctx, s, actor, w.ID, session.ID)

	var stale *StaleDraftError
	if _, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Direction: directions[0].Label, BaseUpdatedAt: "not-the-draft"}); !errors.As(err, &stale) || stale.CurrentRevision != d.Revision {
		t.Fatalf("stale base token was not refused: %v", err)
	}
	if _, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Skip: true, BaseUpdatedAt: d.Digest}); err != nil {
		t.Fatal(err)
	}

	edited, err := s.SaveDraft(ctx, actor, w.ID, d.ID, "bind-next", d.Revision, d.TemplateID, d.TemplateVersion, discoveryEditedSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Skip: true}); !errors.As(err, &stale) || stale.CurrentRevision != edited.Revision {
		t.Fatalf("binding against a moved revision was not refused: %v", err)
	}
}

func TestReconBindThinPoolNeedsAcknowledgement(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	session := reconFreeze(t, ctx, s, actor, w, d, "bind-thin", reconRecords()...)
	directions := reconDirections(t, ctx, s, actor, w.ID, session.ID)
	if len(directions) == 0 {
		t.Fatal("the thin pool derived no directions")
	}
	var thin *ThinPoolError
	if _, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Direction: directions[0].Label}); !errors.As(err, &thin) || thin.NDocs != 2 || thin.Floor != recon.PoolThinFloor {
		t.Fatalf("thin pool was not refused: %v", err)
	}
	if _, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Direction: directions[0].Label, AcceptThinPool: true}); err != nil {
		t.Fatalf("acknowledged thin pool: %v", err)
	}
	if _, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Skip: true}); err != nil {
		t.Fatalf("skip on a thin pool: %v", err)
	}
}

func TestReconBindOwnSkipAndUnknownDirection(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	session := reconFreeze(t, ctx, s, actor, w, d, "bind-own", reconRichRecords(12)...)

	own := BindReconInput{Own: "weed detection"}
	binding, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, own)
	if err != nil {
		t.Fatal(err)
	}
	if binding.Choice != reconChoiceResearcher || !binding.Direction.Grounded || binding.Direction.ObservedIn != 12 || len(binding.Anchors) != 12 {
		t.Fatalf("anchored own direction: %+v", binding)
	}
	binding, err = s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Own: "quantum error correction"})
	if err != nil {
		t.Fatal(err)
	}
	if binding.Direction.Grounded || binding.Direction.ObservedIn != 0 || len(binding.Anchors) != 0 {
		t.Fatalf("unanchored own direction: %+v", binding)
	}
	binding, err = s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Skip: true})
	if err != nil {
		t.Fatal(err)
	}
	if binding.Choice != reconChoiceNone || binding.Direction.Label != "" || binding.Direction.Grounded || len(binding.Anchors) != 0 {
		t.Fatalf("explicit skip: %+v", binding)
	}
	if _, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Own: "x", Direction: "y"}); !errors.Is(err, ErrReconNoDirection) {
		t.Fatalf("two choices were not refused: %v", err)
	}
	var unknown *DirectionUnknownError
	if _, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Direction: "not a derived direction"}); !errors.As(err, &unknown) {
		t.Fatalf("unknown direction was not refused: %v", err)
	}
	if _, err := s.BindReconDirection(ctx, actor, w.ID, "RCS-missing", BindReconInput{Skip: true}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing session: %v", err)
	}
}

func TestReconBindKeepsOneCurrentBindingPerRevision(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	session := reconFreeze(t, ctx, s, actor, w, d, "bind-supersede", reconRichRecords(12)...)
	first, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Own: "weed detection"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Skip: true})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID {
		t.Fatal("the second binding did not create a new row")
	}
	db, err := s.draftDB(ctx, actor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var current, superseded int
	var status, supersededAt string
	if err := db.QueryRow(`SELECT count(*) FROM recon_bindings WHERE draft_id=? AND draft_revision=? AND status='current'`, d.ID, d.Revision).Scan(&current); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM recon_bindings WHERE draft_id=? AND draft_revision=? AND status='superseded'`, d.ID, d.Revision).Scan(&superseded); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT status,superseded_at FROM recon_bindings WHERE id=?`, first.ID).Scan(&status, &supersededAt); err != nil {
		t.Fatal(err)
	}
	if current != 1 || superseded != 1 || status != reconBindingSuperseded || supersededAt == "" {
		t.Fatalf("current=%d superseded=%d first=%s@%s", current, superseded, status, supersededAt)
	}
	read, err := s.GetReconBinding(ctx, actor, w.ID, session.ID)
	if err != nil || read.ID != second.ID {
		t.Fatalf("current binding: %+v %v", read, err)
	}
}

func TestReconBindingGatesPreviewAndConfirmation(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	session := reconFreeze(t, ctx, s, actor, w, d, "bind-gate", reconRichRecords(12)...)

	var stale *StaleBindingError
	if _, err := s.CreatePreview(ctx, actor, w.ID, d.ID, d.Revision); !errors.As(err, &stale) || stale.Code != "STALE_BINDING" {
		t.Fatalf("preview without a binding: %v", err)
	}
	if _, err := s.ConfirmDraft(ctx, actor, w.ID, d.ID, "bind-gate-confirm", "PRV-missing", "sha256:missing", []string{"IMMUTABLE_PROTOCOL_V1"}); !errors.As(err, &stale) {
		t.Fatalf("confirmation without a binding: %v", err)
	}

	if _, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Skip: true}); err != nil {
		t.Fatal(err)
	}
	preview, err := s.CreatePreview(ctx, actor, w.ID, d.ID, d.Revision)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := s.ConfirmDraft(ctx, actor, w.ID, d.ID, "bind-gate-confirm", preview.ID, preview.Fingerprint, preview.RequiredAcknowledgments)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.DraftRevision != d.Revision {
		t.Fatalf("receipt: %+v", receipt)
	}
	// An accepted generation is never mutated.
	if _, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Skip: true}); err == nil {
		t.Fatal("bind after confirmation was accepted")
	}
}

func TestReconBindingCarriesForwardUntilScopeChanges(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	session := reconFreeze(t, ctx, s, actor, w, d, "bind-scope", reconRichRecords(12)...)
	directions := reconDirections(t, ctx, s, actor, w.ID, session.ID)
	if _, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Direction: directions[0].Label}); err != nil {
		t.Fatal(err)
	}

	// A save that does not touch the searched scope keeps the binding usable.
	sameScope, err := s.SaveDraft(ctx, actor, w.ID, d.ID, "bind-same-scope", d.Revision, d.TemplateID, d.TemplateVersion, discoveryEditedSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePreview(ctx, actor, w.ID, d.ID, sameScope.Revision); err != nil {
		t.Fatalf("unchanged scope: %v", err)
	}

	// A language change moves the draft away from the frozen pool.
	changed, err := s.SaveDraft(ctx, actor, w.ID, d.ID, "bind-scope-change", sameScope.Revision, sameScope.TemplateID, sameScope.TemplateVersion, discoverySnapshotWith(t, func(intent map[string]json.RawMessage) {
		intent["language_scope"] = json.RawMessage(`{"mode":"restricted","languages":["en","fr"]}`)
	}))
	if err != nil {
		t.Fatal(err)
	}
	var stale *StaleBindingError
	if _, err := s.CreatePreview(ctx, actor, w.ID, d.ID, changed.Revision); !errors.As(err, &stale) || stale.Code != "SCOPE_CHANGED" || !equalStrings(stale.Changes, []string{"languages"}) {
		t.Fatalf("scope change: %v", err)
	}
	read, err := s.GetReconBinding(ctx, actor, w.ID, session.ID)
	if err != nil || !read.Stale || read.StaleCode != "SCOPE_CHANGED" {
		t.Fatalf("stale read: %+v %v", read, err)
	}
	if _, err := s.ConfirmDraft(ctx, actor, w.ID, d.ID, "bind-scope-confirm", "PRV-missing", "sha256:missing", []string{"IMMUTABLE_PROTOCOL_V1"}); !errors.As(err, &stale) {
		t.Fatalf("confirmation after a scope change: %v", err)
	}
}

func TestReconBindingRefusesForgedEvidence(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	session := reconFreeze(t, ctx, s, actor, w, d, "bind-forged", reconRichRecords(12)...)
	binding, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Skip: true})
	if err != nil {
		t.Fatal(err)
	}
	db, err := s.draftDB(ctx, actor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE recon_bindings SET anchors='["10.9999/forged"]' WHERE id=?`, binding.ID); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()

	var stale *StaleBindingError
	if _, err := s.CreatePreview(ctx, actor, w.ID, d.ID, d.Revision); !errors.As(err, &stale) || stale.Code != "BINDING_FORGED" {
		t.Fatalf("forged anchors were trusted: %v", err)
	}
	read, err := s.GetReconBinding(ctx, actor, w.ID, session.ID)
	if err != nil || !read.Stale || read.StaleCode != "BINDING_FORGED" {
		t.Fatalf("forged read: %+v %v", read, err)
	}
}

func TestReconBindingRefusesTamperedPool(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	session := reconFreeze(t, ctx, s, actor, w, d, "bind-pool", reconRichRecords(12)...)
	if _, err := s.BindReconDirection(ctx, actor, w.ID, session.ID, BindReconInput{Skip: true}); err != nil {
		t.Fatal(err)
	}
	db, err := s.draftDB(ctx, actor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var stored []byte
	if err := db.QueryRowContext(ctx, `SELECT pool FROM recon_pools WHERE id=?`, session.Pool.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	tampered := bytes.Replace(stored, []byte("Weed detection for field 0"), []byte("Weed detection for field 0, retitled"), 1)
	if bytes.Equal(tampered, stored) {
		t.Fatal("test pool did not contain the expected title")
	}
	if _, err := db.ExecContext(ctx, `UPDATE recon_pools SET pool=? WHERE id=?`, tampered, session.Pool.ID); err != nil {
		t.Fatal(err)
	}
	var stale *StaleBindingError
	if _, err := s.CreatePreview(ctx, actor, w.ID, d.ID, d.Revision); !errors.As(err, &stale) || stale.Code != "POOL_CHANGED" {
		t.Fatalf("tampered pool preview: %v", err)
	}
	if _, err := s.GetReconBinding(ctx, actor, w.ID, session.ID); !errors.Is(err, ErrReconPoolStale) {
		t.Fatalf("tampered pool was trusted: %v", err)
	}
}

func TestReconBindingMigratesV9ToV10(t *testing.T) {
	ctx, s, actor, w, d := acceptanceProtocolFixture(t)
	session := reconFreeze(t, ctx, s, actor, w, d, "bind-migrate", reconRichRecords(12)...)
	db, err := s.draftDB(ctx, actor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DROP TABLE chase_candidates; DROP TABLE citation_edges; DROP TABLE chase_legs; DROP TABLE chase_runs; DROP TABLE recon_bindings; PRAGMA user_version=9`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	read, err := s.GetReconSession(ctx, actor, w.ID, session.ID)
	if err != nil || read.Pool.Fingerprint != session.Pool.Fingerprint {
		t.Fatalf("v9 session after migration: %+v %v", read, err)
	}
	db, err = s.draftDB(ctx, actor, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil || version != workspaceSchemaChases {
		t.Fatalf("schema version %d: %v", version, err)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type='table' AND name='recon_bindings'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("recon_bindings table %d: %v", count, err)
	}
}
