package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Screening is bound to the exact accepted corpus snapshot and the approved
// protocol fingerprint that created it. A seat is a blind-review label
// supplied by the client (for example "A" or "Researcher A"); it is NOT an
// identity. The session actor recording each event is always stamped by the
// server from the authenticated local actor, never from request content.

var (
	ErrStaleBinding     = errors.New("stale screening binding")
	ErrAlreadyCollected = errors.New("screening batch already collected")
)

type ScreeningError struct {
	Code                string `json:"code"`
	Field               string `json:"field"`
	Message             string `json:"message"`
	ProtocolFingerprint string `json:"protocol_fingerprint,omitempty"`
	SnapshotFingerprint string `json:"snapshot_fingerprint,omitempty"`
	ExpectedProtocol    string `json:"-"`
	ExpectedSnapshot    string `json:"-"`
}

func (e *ScreeningError) Error() string { return e.Message }
func (e *ScreeningError) Unwrap() error {
	if e.Code == "STALE_BINDING" {
		return ErrStaleBinding
	}
	if e.Code == "ALREADY_COLLECTED" {
		return ErrAlreadyCollected
	}
	return nil
}

type ScreeningBatch struct {
	ID                  string               `json:"id"`
	SnapshotID          string               `json:"snapshot_id"`
	ReviewID            string               `json:"review_id"`
	ProtocolFingerprint string               `json:"protocol_fingerprint"`
	SnapshotFingerprint string               `json:"snapshot_fingerprint"`
	BatchSHA256         string               `json:"batch_sha256"`
	CreatedBy           string               `json:"created_by"`
	CreatedAt           string               `json:"created_at"`
	Studies             []ScreeningStudy     `json:"studies,omitempty"`
	Collection          *ScreeningCollection `json:"collection,omitempty"`
}

type ScreeningEvent struct {
	ID           string   `json:"id"`
	BatchID      string   `json:"batch_id"`
	StudyID      string   `json:"study_id"`
	Seat         string   `json:"seat"`
	Actor        string   `json:"actor"`
	Kind         string   `json:"kind"`
	Outcome      string   `json:"outcome"`
	ReasonCode   *string  `json:"reason_code,omitempty"`
	Note         *string  `json:"note,omitempty"`
	SupersedesID *string  `json:"supersedes_id,omitempty"`
	ParentIDs    []string `json:"parent_ids,omitempty"`
	DecidedAt    string   `json:"decided_at"`
	CreatedAt    string   `json:"created_at"`
}

type ScreeningStudy struct {
	ID           string           `json:"id"`
	Title        *string          `json:"title,omitempty"`
	Abstract     *string          `json:"abstract,omitempty"`
	Year         *int             `json:"year,omitempty"`
	Authors      []string         `json:"authors"`
	OwnHead      *ScreeningEvent  `json:"own_head,omitempty"`
	Heads        []ScreeningEvent `json:"heads,omitempty"`
	Events       []ScreeningEvent `json:"events,omitempty"`
	Adjudication *ScreeningEvent  `json:"adjudication,omitempty"`
	Conflict     bool             `json:"conflict,omitempty"`
	Disagreement bool             `json:"disagreement,omitempty"`
}

type ScreeningFinal struct {
	StudyID   string   `json:"study_id"`
	Outcome   string   `json:"outcome"`
	Source    string   `json:"source"`
	ParentIDs []string `json:"parent_event_ids"`
}

type ScreeningCollection struct {
	ID         string           `json:"id"`
	BatchID    string           `json:"batch_id"`
	Finals     []ScreeningFinal `json:"finals"`
	DataDigest string           `json:"data_digest"`
	CreatedBy  string           `json:"created_by"`
	CreatedAt  string           `json:"created_at"`
}

type CollectRefusal struct {
	StudyID string `json:"study_id"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

type CollectRefusedError struct {
	Reasons []CollectRefusal
}

func (e *CollectRefusedError) Error() string { return "screening collection refused" }

type ScreeningVoteInput struct {
	Seat                string  `json:"seat"`
	Outcome             string  `json:"outcome"`
	ReasonCode          *string `json:"reason_code,omitempty"`
	Note                *string `json:"note,omitempty"`
	SupersedesID        *string `json:"supersedes_id,omitempty"`
	ProtocolFingerprint *string `json:"protocol_fingerprint,omitempty"`
	SnapshotFingerprint *string `json:"snapshot_fingerprint,omitempty"`
}

type ScreeningAdjudicationInput struct {
	Seat                string   `json:"seat"`
	Outcome             string   `json:"outcome"`
	ReasonCode          *string  `json:"reason_code,omitempty"`
	Note                *string  `json:"note,omitempty"`
	ParentIDs           []string `json:"parent_ids"`
	ProtocolFingerprint *string  `json:"protocol_fingerprint,omitempty"`
	SnapshotFingerprint *string  `json:"snapshot_fingerprint,omitempty"`
}

var screeningReasonPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

func screeningInvalid(code, field, message string) error {
	return &ScreeningError{Code: code, Field: field, Message: message}
}

func cleanSeat(raw string) (string, error) {
	seat := strings.TrimSpace(raw)
	if seat == "" || utf8.RuneCountInString(seat) > 64 || !utf8.ValidString(seat) {
		return "", screeningInvalid("INVALID_OUTPUT", "seat", "Provide a seat label of at most 64 characters.")
	}
	for _, r := range seat {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '-' || r == '_' || r == '.' || r == ':' {
			continue
		}
		return "", screeningInvalid("INVALID_OUTPUT", "seat", "Seat label contains unsupported characters.")
	}
	return seat, nil
}

func cleanNote(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	note := strings.TrimSpace(*raw)
	if note == "" {
		return nil, nil
	}
	if !utf8.ValidString(note) || utf8.RuneCountInString(note) > 1000 {
		return nil, screeningInvalid("INVALID_OUTPUT", "note", "Note is too long.")
	}
	return &note, nil
}

func validateOutcomeReason(outcome string, reason *string) (*string, error) {
	if outcome != "INCLUDE" && outcome != "MAYBE" && outcome != "EXCLUDE" {
		return nil, screeningInvalid("INVALID_OUTPUT", "outcome", "Outcome must be INCLUDE, MAYBE or EXCLUDE.")
	}
	var cleaned *string
	if reason != nil {
		v := strings.TrimSpace(*reason)
		if v != "" {
			cleaned = &v
		}
	}
	if outcome == "EXCLUDE" {
		if cleaned == nil || len(*cleaned) > 64 || !screeningReasonPattern.MatchString(*cleaned) {
			return nil, screeningInvalid("REASON_CODE_INVALID", "reason_code", "EXCLUDE requires a valid reason code.")
		}
		return cleaned, nil
	}
	if cleaned != nil {
		return nil, screeningInvalid("REASON_CODE_INVALID", "reason_code", "Only EXCLUDE outcomes carry a reason code.")
	}
	return nil, nil
}

func strPtrValue(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

func staleBinding(batch ScreeningBatch) error {
	return &ScreeningError{
		Code: "STALE_BINDING", Field: "binding",
		Message:             "The screening binding is stale; reload the batch for the exact accepted snapshot and protocol.",
		ProtocolFingerprint: batch.ProtocolFingerprint,
		SnapshotFingerprint: batch.SnapshotFingerprint,
	}
}

func checkBindingEcho(batch ScreeningBatch, protocolFP, snapshotFP *string) error {
	if v := strPtrValue(protocolFP); v != "" && v != batch.ProtocolFingerprint {
		return staleBinding(batch)
	}
	if v := strPtrValue(snapshotFP); v != "" && v != batch.SnapshotFingerprint {
		return staleBinding(batch)
	}
	return nil
}

// seatHead is the deterministic winning head for one (study, seat).
type seatHead struct {
	Seat     string
	Event    ScreeningEvent
	Heads    []ScreeningEvent
	Conflict bool
}

// computeSeatHeads derives per-seat heads from vote events in chronological
// (insertion) order. Superseded votes are history, not heads. Multiple heads
// with the same outcome are confirmations and the earliest wins; disagreeing
// heads are a per-seat conflict.
func computeSeatHeads(events []ScreeningEvent) []seatHead {
	superseded := map[string]bool{}
	for _, e := range events {
		if e.Kind == "vote" && e.SupersedesID != nil && *e.SupersedesID != "" {
			superseded[*e.SupersedesID] = true
		}
	}
	bySeat := map[string][]ScreeningEvent{}
	var seats []string
	for _, e := range events {
		if e.Kind != "vote" || superseded[e.ID] {
			continue
		}
		if _, ok := bySeat[e.Seat]; !ok {
			seats = append(seats, e.Seat)
		}
		bySeat[e.Seat] = append(bySeat[e.Seat], e)
	}
	sort.Strings(seats)
	result := make([]seatHead, 0, len(seats))
	for _, seat := range seats {
		heads := bySeat[seat]
		conflict := false
		for _, h := range heads[1:] {
			if h.Outcome != heads[0].Outcome {
				conflict = true
			}
		}
		result = append(result, seatHead{Seat: seat, Event: heads[0], Heads: heads, Conflict: conflict})
	}
	return result
}

func computeFinals(studyIDs []string, events []ScreeningEvent) ([]ScreeningFinal, []CollectRefusal) {
	finals := []ScreeningFinal{}
	refusals := []CollectRefusal{}
	for _, studyID := range studyIDs {
		var studyEvents []ScreeningEvent
		for _, e := range events {
			if e.StudyID == studyID {
				studyEvents = append(studyEvents, e)
			}
		}
		var latestAdj *ScreeningEvent
		for i := range studyEvents {
			if studyEvents[i].Kind == "adjudication" {
				latestAdj = &studyEvents[i]
			}
		}
		if latestAdj != nil {
			parents := append([]string{}, latestAdj.ParentIDs...)
			sort.Strings(parents)
			finals = append(finals, ScreeningFinal{StudyID: studyID, Outcome: latestAdj.Outcome, Source: "adjudication", ParentIDs: parents})
			continue
		}
		heads := computeSeatHeads(studyEvents)
		if len(heads) == 0 {
			refusals = append(refusals, CollectRefusal{StudyID: studyID, Reason: "undecided", Message: "No vote has been recorded for this study."})
			continue
		}
		conflict := false
		for _, h := range heads {
			if h.Conflict {
				conflict = true
			}
		}
		if conflict {
			refusals = append(refusals, CollectRefusal{StudyID: studyID, Reason: "per_seat_conflict", Message: "A seat has disagreeing current heads; supersede to one outcome before collecting."})
			continue
		}
		outcome := heads[0].Event.Outcome
		agree := true
		parents := []string{}
		for _, h := range heads {
			if h.Event.Outcome != outcome {
				agree = false
			}
			parents = append(parents, h.Event.ID)
		}
		if !agree {
			refusals = append(refusals, CollectRefusal{StudyID: studyID, Reason: "disagreement_requires_adjudication", Message: "Reviewers disagree; an adjudication naming both parents is required."})
			continue
		}
		sort.Strings(parents)
		source := "single"
		if len(heads) >= 2 {
			source = "consensus"
		}
		finals = append(finals, ScreeningFinal{StudyID: studyID, Outcome: outcome, Source: source, ParentIDs: parents})
	}
	return finals, refusals
}

func screeningBatchSHA(protocolFP, snapshotFP string, studyIDs []string) string {
	sorted := append([]string{}, studyIDs...)
	sort.Strings(sorted)
	raw, _ := json.Marshal(map[string]any{
		"protocol_fingerprint": protocolFP,
		"snapshot_fingerprint": snapshotFP,
		"study_ids":            sorted,
	})
	return digest(raw)
}

type screeningQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func loadScreeningBatch(ctx context.Context, q screeningQuerier, reviewID, batchID string) (ScreeningBatch, error) {
	var batch ScreeningBatch
	err := q.QueryRowContext(ctx, `SELECT id,snapshot_id,review_id,protocol_fingerprint,snapshot_fingerprint,batch_sha256,created_by,created_at FROM screening_batches WHERE id=? AND review_id=?`, batchID, reviewID).
		Scan(&batch.ID, &batch.SnapshotID, &batch.ReviewID, &batch.ProtocolFingerprint, &batch.SnapshotFingerprint, &batch.BatchSHA256, &batch.CreatedBy, &batch.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ScreeningBatch{}, ErrNotFound
	}
	return batch, err
}

func loadScreeningEvents(ctx context.Context, q screeningQuerier, batchID string) ([]ScreeningEvent, error) {
	rows, err := q.QueryContext(ctx, `SELECT id,batch_id,study_id,seat,actor,kind,outcome,reason_code,note,supersedes_id,parent_ids,decided_at,created_at FROM screening_events WHERE batch_id=? ORDER BY rowid`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []ScreeningEvent{}
	for rows.Next() {
		var e ScreeningEvent
		var reason, note, supersedes, parents sql.NullString
		if err := rows.Scan(&e.ID, &e.BatchID, &e.StudyID, &e.Seat, &e.Actor, &e.Kind, &e.Outcome, &reason, &note, &supersedes, &parents, &e.DecidedAt, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.ReasonCode = strFromNull(reason)
		e.Note = strFromNull(note)
		e.SupersedesID = strFromNull(supersedes)
		if parents.Valid && parents.String != "" {
			_ = json.Unmarshal([]byte(parents.String), &e.ParentIDs)
		}
		result = append(result, e)
	}
	return result, rows.Err()
}

func loadScreeningStudies(ctx context.Context, q screeningQuerier, snapshotID string) ([]ScreeningStudy, []string, error) {
	rows, err := q.QueryContext(ctx, `SELECT st.id,r.title,r.authors,r.year,st.display_abstract,r.abstract FROM corpus_studies st JOIN corpus_records r ON r.id=st.representative_record_id JOIN corpus_sources s ON s.id=r.source_id WHERE st.snapshot_id=? ORDER BY s.staging_seq,r.position`, snapshotID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	result := []ScreeningStudy{}
	var ids []string
	for rows.Next() {
		var study ScreeningStudy
		var title, abstract, display sql.NullString
		var year sql.NullInt64
		var authorsRaw []byte
		if err := rows.Scan(&study.ID, &title, &authorsRaw, &year, &display, &abstract); err != nil {
			return nil, nil, err
		}
		study.Title = strFromNull(title)
		study.Year = intFromNull(year)
		if display.Valid && strings.TrimSpace(display.String) != "" {
			study.Abstract = strFromNull(display)
		} else {
			study.Abstract = strFromNull(abstract)
		}
		study.Authors = []string{}
		if len(authorsRaw) > 0 {
			_ = json.Unmarshal(authorsRaw, &study.Authors)
		}
		ids = append(ids, study.ID)
		result = append(result, study)
	}
	return result, ids, rows.Err()
}

// screeningReplay returns the stored response when (actor, operation, key)
// was already recorded. A different payload under the same key conflicts.
func screeningReplay(ctx context.Context, tx *sql.Tx, actor, operation, key, requestHash string) ([]byte, bool, error) {
	var storedHash string
	var storedResponse []byte
	err := tx.QueryRowContext(ctx, `SELECT request_hash,response FROM screening_requests WHERE actor=? AND operation=? AND request_key=?`, actor, operation, key).Scan(&storedHash, &storedResponse)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if storedHash != requestHash {
		return nil, false, ErrConflict
	}
	return storedResponse, true, nil
}

func (s *Store) CreateScreeningBatch(ctx context.Context, actor, workspaceID, reviewID, key string) (ScreeningBatch, error) {
	if actor == "" || key == "" {
		return ScreeningBatch{}, screeningInvalid("INVALID_OUTPUT", "idempotency_key", "actor and idempotency key required")
	}
	requestRaw, _ := json.Marshal(map[string]any{"review_id": reviewID})
	requestHash := digest(requestRaw)
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return ScreeningBatch{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ScreeningBatch{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE drafts SET state=state WHERE 0`); err != nil {
		return ScreeningBatch{}, err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return ScreeningBatch{}, err
	}
	if stored, found, replayErr := screeningReplay(ctx, tx, actor, "create_batch", key, requestHash); replayErr != nil {
		return ScreeningBatch{}, replayErr
	} else if found {
		var result ScreeningBatch
		if json.Unmarshal(stored, &result) != nil {
			return ScreeningBatch{}, ErrUnavailable
		}
		return result, nil
	}
	if _, _, err = corpusReviewConfirmed(ctx, tx, reviewID); err != nil {
		return ScreeningBatch{}, err
	}
	snapshot, err := readCorpusSnapshot(ctx, tx, reviewID)
	if err != nil {
		return ScreeningBatch{}, err
	}
	// One batch per snapshot for this phase: return the existing batch.
	var existingID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM screening_batches WHERE snapshot_id=?`, snapshot.ID).Scan(&existingID)
	if err == nil {
		existing, loadErr := loadScreeningBatch(ctx, tx, reviewID, existingID)
		if loadErr != nil {
			return ScreeningBatch{}, loadErr
		}
		response, _ := json.Marshal(existing)
		if _, err = tx.ExecContext(ctx, `INSERT INTO screening_requests(actor,operation,request_key,request_hash,event_id,response) VALUES(?,'create_batch',?,?,?,?)`, actor, key, requestHash, existing.ID, response); err != nil {
			return ScreeningBatch{}, err
		}
		if err = tx.Commit(); err != nil {
			return ScreeningBatch{}, err
		}
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return ScreeningBatch{}, err
	}
	_, studyIDs, err := loadScreeningStudies(ctx, tx, snapshot.ID)
	if err != nil {
		return ScreeningBatch{}, err
	}
	batchID, err := newID("SCR-")
	if err != nil {
		return ScreeningBatch{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	batchSHA := screeningBatchSHA(snapshot.ProtocolFingerprint, snapshot.Fingerprint, studyIDs)
	if _, err = tx.ExecContext(ctx, `INSERT INTO screening_batches(id,snapshot_id,review_id,protocol_fingerprint,snapshot_fingerprint,batch_sha256,created_by,created_at) VALUES(?,?,?,?,?,?,?,?)`,
		batchID, snapshot.ID, reviewID, snapshot.ProtocolFingerprint, snapshot.Fingerprint, batchSHA, actor, now); err != nil {
		return ScreeningBatch{}, err
	}
	batch := ScreeningBatch{
		ID: batchID, SnapshotID: snapshot.ID, ReviewID: reviewID,
		ProtocolFingerprint: snapshot.ProtocolFingerprint, SnapshotFingerprint: snapshot.Fingerprint,
		BatchSHA256: batchSHA, CreatedBy: actor, CreatedAt: now,
	}
	if err = appendWorkspaceAudit(ctx, tx, workspaceID, actor, "screening_batch", batchID, "screening_batch_create", map[string]any{
		"review_id": reviewID, "snapshot_id": snapshot.ID,
		"protocol_fingerprint": snapshot.ProtocolFingerprint, "snapshot_fingerprint": snapshot.Fingerprint,
		"batch_sha256": batchSHA, "study_count": len(studyIDs),
	}); err != nil {
		return ScreeningBatch{}, err
	}
	response, err := json.Marshal(batch)
	if err != nil {
		return ScreeningBatch{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO screening_requests(actor,operation,request_key,request_hash,event_id,response) VALUES(?,'create_batch',?,?,?,?)`, actor, key, requestHash, batchID, response); err != nil {
		return ScreeningBatch{}, err
	}
	if err = tx.Commit(); err != nil {
		return ScreeningBatch{}, err
	}
	return batch, nil
}

func (s *Store) GetScreeningBatch(ctx context.Context, actor, workspaceID, reviewID, batchID, seat string, adjudicatorView bool) (ScreeningBatch, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return ScreeningBatch{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ScreeningBatch{}, err
	}
	defer tx.Rollback()
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return ScreeningBatch{}, err
	}
	if _, _, err = corpusReviewConfirmed(ctx, tx, reviewID); err != nil {
		return ScreeningBatch{}, err
	}
	batch, err := loadScreeningBatch(ctx, tx, reviewID, batchID)
	if err != nil {
		return ScreeningBatch{}, err
	}
	studies, _, err := loadScreeningStudies(ctx, tx, batch.SnapshotID)
	if err != nil {
		return ScreeningBatch{}, err
	}
	events, err := loadScreeningEvents(ctx, tx, batchID)
	if err != nil {
		return ScreeningBatch{}, err
	}
	callerSeat := strings.TrimSpace(seat)
	for i := range studies {
		var studyEvents []ScreeningEvent
		for _, e := range events {
			if e.StudyID == studies[i].ID {
				studyEvents = append(studyEvents, e)
			}
		}
		heads := computeSeatHeads(studyEvents)
		if adjudicatorView {
			studies[i].Events = append([]ScreeningEvent{}, studyEvents...)
			for _, h := range heads {
				studies[i].Heads = append(studies[i].Heads, h.Heads...)
				if h.Conflict {
					studies[i].Conflict = true
				}
			}
			outcomes := map[string]bool{}
			for _, h := range heads {
				outcomes[h.Event.Outcome] = true
			}
			studies[i].Disagreement = len(outcomes) > 1
			for j := range studyEvents {
				if studyEvents[j].Kind == "adjudication" {
					copyEvent := studyEvents[j]
					studies[i].Adjudication = &copyEvent
				}
			}
			// Own head still useful when a seat is supplied.
			for _, h := range heads {
				if h.Seat == callerSeat {
					copyEvent := h.Event
					studies[i].OwnHead = &copyEvent
				}
			}
		} else if callerSeat != "" {
			for _, h := range heads {
				if h.Seat != callerSeat {
					continue
				}
				copyEvent := h.Event
				studies[i].OwnHead = &copyEvent
				studies[i].Heads = append([]ScreeningEvent{}, h.Heads...)
				studies[i].Conflict = h.Conflict
			}
			for _, e := range studyEvents {
				if e.Kind == "vote" && e.Seat == callerSeat {
					studies[i].Events = append(studies[i].Events, e)
				}
			}
		}
	}
	batch.Studies = studies
	if err = tx.Commit(); err != nil {
		return ScreeningBatch{}, err
	}
	return batch, nil
}

func loadScreeningCollection(ctx context.Context, q screeningQuerier, batchID string) (ScreeningCollection, error) {
	var raw []byte
	err := q.QueryRowContext(ctx, `SELECT response FROM screening_collections WHERE batch_id=?`, batchID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ScreeningCollection{}, ErrNotFound
	}
	if err != nil {
		return ScreeningCollection{}, err
	}
	var collection ScreeningCollection
	if json.Unmarshal(raw, &collection) != nil {
		return ScreeningCollection{}, ErrUnavailable
	}
	return collection, nil
}

func (s *Store) GetScreeningCollection(ctx context.Context, actor, workspaceID, reviewID, batchID string) (ScreeningCollection, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return ScreeningCollection{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ScreeningCollection{}, err
	}
	defer tx.Rollback()
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return ScreeningCollection{}, err
	}
	if _, _, err = corpusReviewConfirmed(ctx, tx, reviewID); err != nil {
		return ScreeningCollection{}, err
	}
	if _, err = loadScreeningBatch(ctx, tx, reviewID, batchID); err != nil {
		return ScreeningCollection{}, err
	}
	collection, err := loadScreeningCollection(ctx, tx, batchID)
	if err != nil {
		return ScreeningCollection{}, err
	}
	if err = tx.Commit(); err != nil {
		return ScreeningCollection{}, err
	}
	return collection, nil
}

func screeningBatchStudyCheck(ctx context.Context, tx *sql.Tx, batch ScreeningBatch, studyID string) error {
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM corpus_studies WHERE id=? AND snapshot_id=?`, studyID, batch.SnapshotID).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}
	return nil
}

func screeningCollectedCheck(ctx context.Context, tx *sql.Tx, batchID string) error {
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM screening_collections WHERE batch_id=?`, batchID).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return &ScreeningError{Code: "ALREADY_COLLECTED", Field: "batch", Message: "This screening batch has already been collected."}
	}
	return nil
}

func (s *Store) CastVote(ctx context.Context, actor, workspaceID, reviewID, batchID, studyID, key string, input ScreeningVoteInput) (ScreeningEvent, error) {
	if actor == "" || key == "" {
		return ScreeningEvent{}, screeningInvalid("INVALID_OUTPUT", "idempotency_key", "actor and idempotency key required")
	}
	raw, _ := json.Marshal(struct {
		ReviewID   string  `json:"review_id"`
		BatchID    string  `json:"batch_id"`
		StudyID    string  `json:"study_id"`
		Seat       string  `json:"seat"`
		Outcome    string  `json:"outcome"`
		ReasonCode *string `json:"reason_code,omitempty"`
		Note       *string `json:"note,omitempty"`
		Supersedes *string `json:"supersedes_id,omitempty"`
		ProtocolFP *string `json:"protocol_fingerprint,omitempty"`
		SnapshotFP *string `json:"snapshot_fingerprint,omitempty"`
	}{reviewID, batchID, studyID, strings.TrimSpace(input.Seat), strings.TrimSpace(input.Outcome), input.ReasonCode, input.Note, input.SupersedesID, input.ProtocolFingerprint, input.SnapshotFingerprint})
	requestHash := digest(raw)
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return ScreeningEvent{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ScreeningEvent{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE drafts SET state=state WHERE 0`); err != nil {
		return ScreeningEvent{}, err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return ScreeningEvent{}, err
	}
	if stored, found, replayErr := screeningReplay(ctx, tx, actor, "vote", key, requestHash); replayErr != nil {
		return ScreeningEvent{}, replayErr
	} else if found {
		var result ScreeningEvent
		if json.Unmarshal(stored, &result) != nil {
			return ScreeningEvent{}, ErrUnavailable
		}
		return result, nil
	}
	batch, err := loadScreeningBatch(ctx, tx, reviewID, batchID)
	if err != nil {
		return ScreeningEvent{}, err
	}
	if err = screeningBatchStudyCheck(ctx, tx, batch, studyID); err != nil {
		return ScreeningEvent{}, err
	}
	if err = checkBindingEcho(batch, input.ProtocolFingerprint, input.SnapshotFingerprint); err != nil {
		return ScreeningEvent{}, err
	}
	if err = screeningCollectedCheck(ctx, tx, batchID); err != nil {
		return ScreeningEvent{}, err
	}
	seat, err := cleanSeat(input.Seat)
	if err != nil {
		return ScreeningEvent{}, err
	}
	reason, err := validateOutcomeReason(strings.TrimSpace(input.Outcome), input.ReasonCode)
	if err != nil {
		return ScreeningEvent{}, err
	}
	note, err := cleanNote(input.Note)
	if err != nil {
		return ScreeningEvent{}, err
	}
	var supersedes *string
	if v := strPtrValue(input.SupersedesID); v != "" {
		var supSeat, supStudy, supBatch, supKind string
		qerr := tx.QueryRowContext(ctx, `SELECT seat,study_id,batch_id,kind FROM screening_events WHERE id=?`, v).Scan(&supSeat, &supStudy, &supBatch, &supKind)
		if errors.Is(qerr, sql.ErrNoRows) {
			return ScreeningEvent{}, screeningInvalid("INVALID_OUTPUT", "supersedes_id", "Superseded event does not exist for this study and seat.")
		}
		if qerr != nil {
			return ScreeningEvent{}, qerr
		}
		if supSeat != seat || supStudy != studyID || supBatch != batchID || supKind != "vote" {
			return ScreeningEvent{}, screeningInvalid("INVALID_OUTPUT", "supersedes_id", "Superseded event does not exist for this study and seat.")
		}
		supersedes = &v
	}
	eventID, err := newID("EVT-")
	if err != nil {
		return ScreeningEvent{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	event := ScreeningEvent{
		ID: eventID, BatchID: batchID, StudyID: studyID, Seat: seat, Actor: actor,
		Kind: "vote", Outcome: strings.TrimSpace(input.Outcome), ReasonCode: reason, Note: note,
		SupersedesID: supersedes, DecidedAt: now, CreatedAt: now,
	}
	parentsRaw := sql.NullString{}
	_ = parentsRaw
	if _, err = tx.ExecContext(ctx, `INSERT INTO screening_events(id,batch_id,study_id,seat,actor,kind,outcome,reason_code,note,supersedes_id,parent_ids,decided_at,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		event.ID, batchID, studyID, seat, actor, "vote", event.Outcome, nullString(reason), nullString(note), nullString(supersedes), nil, now, now); err != nil {
		return ScreeningEvent{}, err
	}
	if err = appendWorkspaceAudit(ctx, tx, workspaceID, actor, "screening_event", eventID, "screening_vote", map[string]any{
		"batch_id": batchID, "study_id": studyID, "seat": seat, "outcome": event.Outcome,
		"reason_code": nullString(reason).String, "supersedes_id": nullString(supersedes).String,
	}); err != nil {
		return ScreeningEvent{}, err
	}
	response, err := json.Marshal(event)
	if err != nil {
		return ScreeningEvent{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO screening_requests(actor,operation,request_key,request_hash,event_id,response) VALUES(?,'vote',?,?,?,?)`, actor, key, requestHash, eventID, response); err != nil {
		return ScreeningEvent{}, err
	}
	if err = tx.Commit(); err != nil {
		return ScreeningEvent{}, err
	}
	return event, nil
}

func (s *Store) Adjudicate(ctx context.Context, actor, workspaceID, reviewID, batchID, studyID, key string, input ScreeningAdjudicationInput) (ScreeningEvent, error) {
	if actor == "" || key == "" {
		return ScreeningEvent{}, screeningInvalid("INVALID_OUTPUT", "idempotency_key", "actor and idempotency key required")
	}
	parentsSorted := append([]string{}, input.ParentIDs...)
	sort.Strings(parentsSorted)
	raw, _ := json.Marshal(struct {
		ReviewID   string   `json:"review_id"`
		BatchID    string   `json:"batch_id"`
		StudyID    string   `json:"study_id"`
		Seat       string   `json:"seat"`
		Outcome    string   `json:"outcome"`
		ReasonCode *string  `json:"reason_code,omitempty"`
		Note       *string  `json:"note,omitempty"`
		Parents    []string `json:"parent_ids"`
		ProtocolFP *string  `json:"protocol_fingerprint,omitempty"`
		SnapshotFP *string  `json:"snapshot_fingerprint,omitempty"`
	}{reviewID, batchID, studyID, strings.TrimSpace(input.Seat), strings.TrimSpace(input.Outcome), input.ReasonCode, input.Note, parentsSorted, input.ProtocolFingerprint, input.SnapshotFingerprint})
	requestHash := digest(raw)
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return ScreeningEvent{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ScreeningEvent{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE drafts SET state=state WHERE 0`); err != nil {
		return ScreeningEvent{}, err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return ScreeningEvent{}, err
	}
	if stored, found, replayErr := screeningReplay(ctx, tx, actor, "adjudicate", key, requestHash); replayErr != nil {
		return ScreeningEvent{}, replayErr
	} else if found {
		var result ScreeningEvent
		if json.Unmarshal(stored, &result) != nil {
			return ScreeningEvent{}, ErrUnavailable
		}
		return result, nil
	}
	batch, err := loadScreeningBatch(ctx, tx, reviewID, batchID)
	if err != nil {
		return ScreeningEvent{}, err
	}
	if err = screeningBatchStudyCheck(ctx, tx, batch, studyID); err != nil {
		return ScreeningEvent{}, err
	}
	if err = checkBindingEcho(batch, input.ProtocolFingerprint, input.SnapshotFingerprint); err != nil {
		return ScreeningEvent{}, err
	}
	if err = screeningCollectedCheck(ctx, tx, batchID); err != nil {
		return ScreeningEvent{}, err
	}
	seat, err := cleanSeat(input.Seat)
	if err != nil {
		return ScreeningEvent{}, err
	}
	reason, err := validateOutcomeReason(strings.TrimSpace(input.Outcome), input.ReasonCode)
	if err != nil {
		return ScreeningEvent{}, err
	}
	note, err := cleanNote(input.Note)
	if err != nil {
		return ScreeningEvent{}, err
	}
	if len(input.ParentIDs) != 2 || input.ParentIDs[0] == "" || input.ParentIDs[1] == "" || input.ParentIDs[0] == input.ParentIDs[1] {
		return ScreeningEvent{}, screeningInvalid("INVALID_ADJUDICATION", "parent_ids", "Adjudication must name exactly both parent decisions.")
	}
	events, err := loadScreeningEvents(ctx, tx, batchID)
	if err != nil {
		return ScreeningEvent{}, err
	}
	var studyEvents []ScreeningEvent
	for _, e := range events {
		if e.StudyID == studyID {
			studyEvents = append(studyEvents, e)
		}
	}
	heads := computeSeatHeads(studyEvents)
	winning := map[string]string{} // eventID -> seat
	for _, h := range heads {
		winning[h.Event.ID] = h.Seat
	}
	parentSeats := map[string]bool{}
	for _, pid := range input.ParentIDs {
		seatOf, ok := winning[strings.TrimSpace(pid)]
		if !ok {
			return ScreeningEvent{}, screeningInvalid("INVALID_ADJUDICATION", "parent_ids", "Adjudication parents must be the current heads of two distinct seats.")
		}
		if parentSeats[seatOf] {
			return ScreeningEvent{}, screeningInvalid("INVALID_ADJUDICATION", "parent_ids", "Adjudication parents must be the current heads of two distinct seats.")
		}
		parentSeats[seatOf] = true
	}
	if len(parentSeats) != 2 {
		return ScreeningEvent{}, screeningInvalid("INVALID_ADJUDICATION", "parent_ids", "Adjudication parents must be the current heads of two distinct seats.")
	}
	eventID, err := newID("EVT-")
	if err != nil {
		return ScreeningEvent{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	parentsRaw, _ := json.Marshal(parentsSorted)
	event := ScreeningEvent{
		ID: eventID, BatchID: batchID, StudyID: studyID, Seat: seat, Actor: actor,
		Kind: "adjudication", Outcome: strings.TrimSpace(input.Outcome), ReasonCode: reason, Note: note,
		ParentIDs: parentsSorted, DecidedAt: now, CreatedAt: now,
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO screening_events(id,batch_id,study_id,seat,actor,kind,outcome,reason_code,note,supersedes_id,parent_ids,decided_at,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		event.ID, batchID, studyID, seat, actor, "adjudication", event.Outcome, nullString(reason), nullString(note), nil, string(parentsRaw), now, now); err != nil {
		return ScreeningEvent{}, err
	}
	if err = appendWorkspaceAudit(ctx, tx, workspaceID, actor, "screening_event", eventID, "screening_adjudicate", map[string]any{
		"batch_id": batchID, "study_id": studyID, "seat": seat, "outcome": event.Outcome,
		"reason_code": nullString(reason).String, "parent_ids": parentsSorted,
	}); err != nil {
		return ScreeningEvent{}, err
	}
	response, err := json.Marshal(event)
	if err != nil {
		return ScreeningEvent{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO screening_requests(actor,operation,request_key,request_hash,event_id,response) VALUES(?,'adjudicate',?,?,?,?)`, actor, key, requestHash, eventID, response); err != nil {
		return ScreeningEvent{}, err
	}
	if err = tx.Commit(); err != nil {
		return ScreeningEvent{}, err
	}
	return event, nil
}

func (s *Store) Collect(ctx context.Context, actor, workspaceID, reviewID, batchID, key string) (ScreeningCollection, error) {
	if actor == "" || key == "" {
		return ScreeningCollection{}, screeningInvalid("INVALID_OUTPUT", "idempotency_key", "actor and idempotency key required")
	}
	raw, _ := json.Marshal(map[string]any{"review_id": reviewID, "batch_id": batchID})
	requestHash := digest(raw)
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return ScreeningCollection{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ScreeningCollection{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE drafts SET state=state WHERE 0`); err != nil {
		return ScreeningCollection{}, err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return ScreeningCollection{}, err
	}
	if stored, found, replayErr := screeningReplay(ctx, tx, actor, "collect", key, requestHash); replayErr != nil {
		return ScreeningCollection{}, replayErr
	} else if found {
		var result ScreeningCollection
		if json.Unmarshal(stored, &result) != nil {
			return ScreeningCollection{}, ErrUnavailable
		}
		return result, nil
	}
	batch, err := loadScreeningBatch(ctx, tx, reviewID, batchID)
	if err != nil {
		return ScreeningCollection{}, err
	}
	if existing, collErr := loadScreeningCollection(ctx, tx, batchID); collErr == nil {
		response, _ := json.Marshal(existing)
		if _, err = tx.ExecContext(ctx, `INSERT INTO screening_requests(actor,operation,request_key,request_hash,event_id,response) VALUES(?,'collect',?,?,?,?)`, actor, key, requestHash, existing.ID, response); err != nil {
			return ScreeningCollection{}, err
		}
		if err = tx.Commit(); err != nil {
			return ScreeningCollection{}, err
		}
		return existing, nil
	} else if !errors.Is(collErr, ErrNotFound) {
		return ScreeningCollection{}, collErr
	}
	_, studyIDs, err := loadScreeningStudies(ctx, tx, batch.SnapshotID)
	if err != nil {
		return ScreeningCollection{}, err
	}
	events, err := loadScreeningEvents(ctx, tx, batchID)
	if err != nil {
		return ScreeningCollection{}, err
	}
	finals, refusals := computeFinals(studyIDs, events)
	if len(refusals) > 0 {
		return ScreeningCollection{}, &CollectRefusedError{Reasons: refusals}
	}
	collectionID, err := newID("COL-")
	if err != nil {
		return ScreeningCollection{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	finalsRaw, _ := json.Marshal(struct {
		BatchID string           `json:"batch_id"`
		Finals  []ScreeningFinal `json:"finals"`
	}{batchID, finals})
	dataDigest := digest(finalsRaw)
	collection := ScreeningCollection{
		ID: collectionID, BatchID: batchID, Finals: finals,
		DataDigest: dataDigest, CreatedBy: actor, CreatedAt: now,
	}
	response, err := json.Marshal(collection)
	if err != nil {
		return ScreeningCollection{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO screening_collections(id,batch_id,response,data_digest,created_by,created_at) VALUES(?,?,?,?,?,?)`,
		collectionID, batchID, response, dataDigest, actor, now); err != nil {
		return ScreeningCollection{}, err
	}
	if err = appendWorkspaceAudit(ctx, tx, workspaceID, actor, "screening_collection", collectionID, "screening_collect", map[string]any{
		"batch_id": batchID, "collection_id": collectionID, "study_count": len(finals), "data_digest": dataDigest,
	}); err != nil {
		return ScreeningCollection{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO screening_requests(actor,operation,request_key,request_hash,event_id,response) VALUES(?,'collect',?,?,?,?)`, actor, key, requestHash, collectionID, response); err != nil {
		return ScreeningCollection{}, err
	}
	if err = tx.Commit(); err != nil {
		return ScreeningCollection{}, err
	}
	return collection, nil
}
