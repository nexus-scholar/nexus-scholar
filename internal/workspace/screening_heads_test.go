package workspace

import (
	"testing"
)

func voteEvent(id, study, seat, outcome string, supersedes *string) ScreeningEvent {
	return ScreeningEvent{ID: id, StudyID: study, Seat: seat, Kind: "vote", Outcome: outcome, SupersedesID: supersedes}
}

func strPtrForTest(v string) *string { return &v }

func TestComputeSeatHeadsConfirmationAndConflict(t *testing.T) {
	// Same-outcome multiple heads (no supersede) confirm; earliest wins.
	events := []ScreeningEvent{
		voteEvent("e1", "s1", "A", "INCLUDE", nil),
		voteEvent("e2", "s1", "A", "INCLUDE", nil),
		voteEvent("e3", "s1", "B", "INCLUDE", nil),
	}
	heads := computeSeatHeads(events)
	if len(heads) != 2 {
		t.Fatalf("heads: %+v", heads)
	}
	if heads[0].Seat != "A" || heads[0].Event.ID != "e1" || heads[0].Conflict || len(heads[0].Heads) != 2 {
		t.Fatalf("seat A confirmation: %+v", heads[0])
	}

	// Disagreeing heads without supersede are a per-seat conflict.
	conflicting := []ScreeningEvent{
		voteEvent("e1", "s1", "A", "INCLUDE", nil),
		voteEvent("e2", "s1", "A", "EXCLUDE", nil),
	}
	heads = computeSeatHeads(conflicting)
	if len(heads) != 1 || !heads[0].Conflict {
		t.Fatalf("per-seat conflict: %+v", heads)
	}

	// Superseded votes are history, not heads.
	superseded := []ScreeningEvent{
		voteEvent("e1", "s1", "A", "INCLUDE", nil),
		voteEvent("e2", "s1", "A", "MAYBE", strPtrForTest("e1")),
	}
	heads = computeSeatHeads(superseded)
	if len(heads) != 1 || heads[0].Event.ID != "e2" || heads[0].Conflict || len(heads[0].Heads) != 1 {
		t.Fatalf("supersede chain: %+v", heads)
	}
}

func TestComputeFinalsConsensusSingleDisagreementAndAdjudication(t *testing.T) {
	events := []ScreeningEvent{
		voteEvent("a1", "dual", "A", "INCLUDE", nil),
		voteEvent("b1", "dual", "B", "EXCLUDE", nil),
		voteEvent("a2", "single", "A", "MAYBE", nil),
		voteEvent("a3", "cons", "A", "INCLUDE", nil),
		voteEvent("b3", "cons", "B", "INCLUDE", nil),
	}
	finals, refusals := computeFinals([]string{"dual", "single", "cons", "none"}, events)
	if len(finals) != 2 || len(refusals) != 2 {
		t.Fatalf("finals=%+v refusals=%+v", finals, refusals)
	}
	// Cross-seat disagreement is not a conflict; it needs adjudication.
	if refusals[0].StudyID != "dual" || refusals[0].Reason != "disagreement_requires_adjudication" {
		t.Fatalf("dual refusal: %+v", refusals[0])
	}
	if refusals[1].Reason != "undecided" {
		t.Fatalf("undecided refusal: %+v", refusals[1])
	}
	if finals[0].Source != "single" || len(finals[0].ParentIDs) != 1 {
		t.Fatalf("single final: %+v", finals[0])
	}
	if finals[1].Source != "consensus" || len(finals[1].ParentIDs) != 2 {
		t.Fatalf("consensus final: %+v", finals[1])
	}

	// An adjudication naming both parents settles the dual disagreement.
	events = append(events, ScreeningEvent{
		ID: "adj1", StudyID: "dual", Seat: "Adjudicator", Kind: "adjudication",
		Outcome: "INCLUDE", ParentIDs: []string{"a1", "b1"},
	})
	finals, refusals = computeFinals([]string{"dual"}, events)
	if len(refusals) != 0 || len(finals) != 1 || finals[0].Source != "adjudication" || finals[0].Outcome != "INCLUDE" || len(finals[0].ParentIDs) != 2 {
		t.Fatalf("adjudicated final: %+v refusals=%+v", finals, refusals)
	}
}
