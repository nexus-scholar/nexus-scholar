package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"app/internal/inception"
	"app/internal/recon"
)

var (
	// ErrReconBindingStale covers a binding that no longer describes the
	// draft's current recon origin or scope.
	ErrReconBindingStale = errors.New("stale recon binding")
	// ErrReconSessionSuperseded means the named session is no longer the
	// current origin of its draft revision.
	ErrReconSessionSuperseded = errors.New("the recon session is no longer current for this draft revision")
	// ErrReconThinPool means a direction was proposed on a pool under the
	// calibrated floor without an explicit acknowledgement.
	ErrReconThinPool = errors.New("the recon pool is thin and needs an explicit acknowledgement")
	// ErrReconDirectionUnknown means the chosen label is not one the frozen
	// pool derives.
	ErrReconDirectionUnknown = errors.New("the chosen direction is not one of the current pool's directions")
	// ErrReconNoDirection means the request chose zero or several of
	// direction, own and skip.
	ErrReconNoDirection = errors.New("choose exactly one direction, own direction or skip")
)

const (
	reconBindingCurrent    = "current"
	reconBindingSuperseded = "superseded"

	reconChoicePool       = "pool"
	reconChoiceResearcher = "researcher"
	reconChoiceNone       = "none"
)

// ThinPoolError refuses a proposed direction on a pool under the floor.
type ThinPoolError struct{ NDocs, Floor int }

func (e *ThinPoolError) Error() string {
	return fmt.Sprintf("the pool has %d papers, under the floor of %d; directions from it are often fragments", e.NDocs, e.Floor)
}
func (e *ThinPoolError) Unwrap() error { return ErrReconThinPool }

// DirectionUnknownError refuses a label the frozen pool did not derive.
type DirectionUnknownError struct {
	Label      string
	Directions []string
}

func (e *DirectionUnknownError) Error() string {
	return fmt.Sprintf("%q is not one of the directions of the current pool", e.Label)
}
func (e *DirectionUnknownError) Unwrap() error { return ErrReconDirectionUnknown }

// NoDirectionError refuses a request that did not choose exactly one option.
type NoDirectionError struct{}

func (e *NoDirectionError) Error() string {
	return "choose one of the proposed directions, write your own, or go on without one"
}
func (e *NoDirectionError) Unwrap() error { return ErrReconNoDirection }

// StaleBindingError explains why a stored binding cannot ground a preview or
// confirmation. Code mirrors the oracle's POOL_CHANGED / SCOPE_CHANGED split;
// BINDING_FORGED means the recorded evidence does not match the frozen pool.
type StaleBindingError struct {
	Code    string
	Reason  string
	Changes []string
}

func (e *StaleBindingError) Error() string { return "stale recon binding: " + e.Reason }
func (e *StaleBindingError) Unwrap() error { return ErrReconBindingStale }

// BindReconInput is one explicit researcher choice about a frozen pool.
type BindReconInput struct {
	Direction      string
	Own            string
	Skip           bool
	AcceptThinPool bool
	BaseUpdatedAt  string
}

// ReconBindingDirection is the server-derived direction of a binding. For an
// own direction Source is "researcher"; for an explicit skip it is "none" and
// every field is empty.
type ReconBindingDirection struct {
	Label      string   `json:"label"`
	Concept    string   `json:"concept"`
	AnchorDOIs []string `json:"anchor_dois"`
	ObservedIn int      `json:"observed_in"`
	Detail     string   `json:"detail"`
	Source     string   `json:"source"`
	Grounded   bool     `json:"grounded"`
}

// ReconBinding is the recorded recon origin of a draft revision: the exact
// pool, distiller payload, chosen direction, re-derived anchors and evidence,
// and the draft scope at choice. Stale markers are computed on read; they are
// never stored.
type ReconBinding struct {
	ID              string                    `json:"id"`
	DraftID         string                    `json:"draft_id"`
	DraftRevision   int                       `json:"draft_revision"`
	SessionID       string                    `json:"session_id"`
	PoolID          string                    `json:"pool_id"`
	PoolFingerprint string                    `json:"pool_fingerprint"`
	PayloadDigest   string                    `json:"payload_digest"`
	Choice          string                    `json:"choice"`
	Direction       ReconBindingDirection     `json:"direction"`
	AcceptThinPool  bool                      `json:"accept_thin_pool"`
	Anchors         []string                  `json:"anchors"`
	AnchoredTerms   map[string][]string       `json:"anchored_terms"`
	TermEvidence    map[string]recon.Evidence `json:"term_evidence"`
	Scope           ReconScopeView            `json:"scope"`
	BaseUpdatedAt   string                    `json:"base_updated_at,omitempty"`
	Status          string                    `json:"status"`
	CreatedBy       string                    `json:"created_by"`
	CreatedAt       string                    `json:"created_at"`
	SupersededAt    string                    `json:"superseded_at,omitempty"`
	Stale           bool                      `json:"stale,omitempty"`
	StaleCode       string                    `json:"stale_code,omitempty"`
	StaleReason     string                    `json:"stale_reason,omitempty"`
}

const reconBindingColumns = `id,draft_id,draft_revision,session_id,pool_id,pool_fingerprint,payload_digest,choice,direction,accept_thin_pool,anchors,anchored_terms,term_evidence,scope,base_updated_at,status,created_by,created_at,superseded_at`

// BindReconDirection records one explicit choice on the current frozen pool of
// a draft revision. The server derives the direction's anchors and evidence
// itself: a client can name a direction or propose its own text, but cannot
// supply evidence. A new binding supersedes the previous current binding of the
// same draft revision inside one transaction; an already accepted protocol
// generation is never mutated because a confirmed draft refuses binds.
func (s *Store) BindReconDirection(ctx context.Context, actor, workspaceID, sessionID string, input BindReconInput) (ReconBinding, error) {
	sessionID = strings.TrimSpace(sessionID)
	input.Direction = strings.TrimSpace(input.Direction)
	input.Own = strings.TrimSpace(input.Own)
	choices := 0
	if input.Direction != "" {
		choices++
	}
	if input.Own != "" {
		choices++
	}
	if input.Skip {
		choices++
	}
	if sessionID == "" {
		return ReconBinding{}, reconInvalid("session_id", "provide a recon session")
	}
	if choices != 1 {
		return ReconBinding{}, &NoDirectionError{}
	}
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return ReconBinding{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ReconBinding{}, err
	}
	defer tx.Rollback()
	// Acquiring the write lock before the checks serializes competing binds.
	if _, err = tx.ExecContext(ctx, `UPDATE drafts SET state=state WHERE 0`); err != nil {
		return ReconBinding{}, err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return ReconBinding{}, err
	}
	session, pool, err := readReconSession(ctx, tx, sessionID)
	if err != nil {
		return ReconBinding{}, err
	}
	draft, err := readDraft(ctx, tx, session.DraftID, 0)
	if err != nil {
		return ReconBinding{}, err
	}
	if draft.Revision != session.DraftRevision {
		return ReconBinding{}, &StaleDraftError{CurrentRevision: draft.Revision}
	}
	if draft.State != "draft" {
		return ReconBinding{}, reconInvalid("draft_id", "the draft is already confirmed")
	}
	if session.Status != reconSessionCurrent {
		return ReconBinding{}, ErrReconSessionSuperseded
	}
	var currentID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM recon_sessions WHERE draft_id=? AND draft_revision=? AND status=?`, draft.ID, draft.Revision, reconSessionCurrent).Scan(&currentID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && currentID != session.ID) {
		return ReconBinding{}, ErrReconSessionSuperseded
	}
	if err != nil {
		return ReconBinding{}, err
	}
	// Draft revisions are immutable here, so the head's content digest is its
	// updated_at token: any save produces a different revision and digest. An
	// empty token is accepted, as the oracle accepts a missing base_updated_at.
	if input.BaseUpdatedAt != "" && input.BaseUpdatedAt != draft.Digest {
		return ReconBinding{}, &StaleDraftError{CurrentRevision: draft.Revision}
	}
	scope, err := reconDraftScope(draft)
	if err != nil {
		return ReconBinding{}, err
	}
	if changes := reconScopeChanges(scope, session.Pool.Scope); len(changes) > 0 {
		return ReconBinding{}, &StaleBindingError{
			Code: "SCOPE_CHANGED", Changes: changes,
			Reason: "the draft's " + strings.Join(changes, ", ") + " changed after the pool was frozen",
		}
	}
	if !session.Pool.Gate.Sufficient && !input.AcceptThinPool && !input.Skip {
		return ReconBinding{}, &ThinPoolError{NDocs: session.Pool.Gate.NDocs, Floor: session.Pool.Gate.Threshold}
	}
	payload, err := reconBindingPayload(session, pool)
	if err != nil {
		return ReconBinding{}, err
	}
	payloadDigest, err := payload.Digest()
	if err != nil {
		return ReconBinding{}, err
	}
	binding := ReconBinding{
		DraftID: draft.ID, DraftRevision: draft.Revision, SessionID: session.ID,
		PoolID: session.Pool.ID, PoolFingerprint: session.Pool.Fingerprint,
		PayloadDigest: payloadDigest, AcceptThinPool: input.AcceptThinPool,
		Scope: scope, BaseUpdatedAt: input.BaseUpdatedAt,
	}
	switch {
	case input.Skip:
		binding.Choice = reconChoiceNone
		binding.Direction = ReconBindingDirection{AnchorDOIs: []string{}, Source: reconChoiceNone}
	case input.Own != "":
		binding.Choice = reconChoiceResearcher
		evidence := recon.TermEvidence(pool, input.Own)
		binding.Direction = ReconBindingDirection{
			Label: input.Own, Concept: input.Own, AnchorDOIs: append([]string{}, evidence.AnchorDOIs...),
			ObservedIn: evidence.ObservedIn, Source: reconChoiceResearcher,
			Grounded: evidence.ObservedIn >= recon.MinDirectionAnchors,
		}
		binding.Anchors = append([]string{}, evidence.AnchorDOIs...)
	default:
		binding.Choice = reconChoicePool
		directions := reconPoolDirections(payload)
		chosen, ok := findDirection(directions, input.Direction)
		if !ok {
			labels := make([]string, 0, len(directions))
			for _, direction := range directions {
				labels = append(labels, direction.Label)
			}
			return ReconBinding{}, &DirectionUnknownError{Label: input.Direction, Directions: labels}
		}
		if len(chosen.AnchorDOIs) < recon.MinDirectionAnchors {
			return ReconBinding{}, reconInvalid("direction", "the chosen direction needs at least two anchored papers")
		}
		binding.Direction = reconDirectionView(chosen)
		binding.Anchors = append([]string{}, chosen.AnchorDOIs...)
	}
	derived, anchored, evidence, stale := reconBindingDerivation(pool, payload, binding)
	if stale != nil {
		return ReconBinding{}, stale
	}
	binding.Direction = derived
	binding.AnchoredTerms = anchored
	binding.TermEvidence = evidence
	binding.Anchors = append([]string{}, derived.AnchorDOIs...)

	binding.ID, err = newID("RCB-")
	if err != nil {
		return ReconBinding{}, err
	}
	createdAt := time.Now().UTC().Format(time.RFC3339Nano)
	binding.Status = reconBindingCurrent
	binding.CreatedBy = actor
	binding.CreatedAt = createdAt
	directionRaw, err := json.Marshal(binding.Direction)
	if err != nil {
		return ReconBinding{}, err
	}
	anchorsRaw, err := json.Marshal(binding.Anchors)
	if err != nil {
		return ReconBinding{}, err
	}
	anchoredRaw, err := json.Marshal(binding.AnchoredTerms)
	if err != nil {
		return ReconBinding{}, err
	}
	evidenceRaw, err := json.Marshal(binding.TermEvidence)
	if err != nil {
		return ReconBinding{}, err
	}
	scopeRaw, err := json.Marshal(binding.Scope)
	if err != nil {
		return ReconBinding{}, err
	}
	accepted := 0
	if binding.AcceptThinPool {
		accepted = 1
	}
	if _, err = tx.ExecContext(ctx, `UPDATE recon_bindings SET status=?,superseded_at=? WHERE draft_id=? AND draft_revision=? AND status=?`,
		reconBindingSuperseded, createdAt, draft.ID, draft.Revision, reconBindingCurrent); err != nil {
		return ReconBinding{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO recon_bindings(id,draft_id,draft_revision,session_id,pool_id,pool_fingerprint,payload_digest,choice,direction,accept_thin_pool,anchors,anchored_terms,term_evidence,scope,base_updated_at,status,created_by,created_at,superseded_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		binding.ID, binding.DraftID, binding.DraftRevision, binding.SessionID, binding.PoolID, binding.PoolFingerprint, binding.PayloadDigest,
		binding.Choice, directionRaw, accepted, anchorsRaw, anchoredRaw, evidenceRaw, scopeRaw, binding.BaseUpdatedAt,
		binding.Status, binding.CreatedBy, binding.CreatedAt, ""); err != nil {
		return ReconBinding{}, err
	}
	if err = appendWorkspaceAudit(ctx, tx, workspaceID, actor, "recon_binding", binding.ID, "recon_binding", map[string]any{
		"draft_id": draft.ID, "draft_revision": draft.Revision, "draft_digest": draft.Digest,
		"session_id": session.ID, "pool_id": session.Pool.ID, "pool_fingerprint": session.Pool.Fingerprint,
		"payload_digest": payloadDigest, "choice": binding.Choice, "direction": binding.Direction.Label,
		"accept_thin_pool": binding.AcceptThinPool, "anchor_dois": binding.Anchors,
		"scope": map[string]any{
			"topic": binding.Scope.Topic, "year_min": binding.Scope.YearMin, "year_max": binding.Scope.YearMax,
			"languages": binding.Scope.Languages, "lineage_id": binding.Scope.LineageID,
		},
		"status": binding.Status,
	}); err != nil {
		return ReconBinding{}, err
	}
	if err = tx.Commit(); err != nil {
		return ReconBinding{}, err
	}
	return binding, nil
}

// GetReconBinding reads the current binding of one session, verifying the
// frozen pool and re-deriving the recorded evidence. A binding that no longer
// matches the draft's scope or pool is returned with stale markers so the
// caller can ask the researcher to choose again; a superseded or absent
// binding is a 404.
func (s *Store) GetReconBinding(ctx context.Context, actor, workspaceID, sessionID string) (ReconBinding, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return ReconBinding{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ReconBinding{}, err
	}
	defer tx.Rollback()
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return ReconBinding{}, err
	}
	session, pool, err := readReconSession(ctx, tx, sessionID)
	if err != nil {
		return ReconBinding{}, err
	}
	binding, err := readSessionBinding(ctx, tx, sessionID)
	if err != nil {
		return ReconBinding{}, err
	}
	draft, err := readDraft(ctx, tx, session.DraftID, 0)
	if err != nil {
		return ReconBinding{}, err
	}
	stale, err := assessReconBinding(ctx, tx, draft, binding, session, pool)
	if err != nil {
		return ReconBinding{}, err
	}
	if stale != nil {
		binding.Stale = true
		binding.StaleCode = stale.Code
		binding.StaleReason = stale.Reason
	}
	if err = tx.Commit(); err != nil {
		return ReconBinding{}, err
	}
	return binding, nil
}

// requireReconBinding is the pre-Inception gate. A draft that never touched
// recon keeps the no-recon identity path; once a session or binding exists the
// current draft must still be grounded by a current, matching binding.
func (s *Store) requireReconBinding(ctx context.Context, tx *sql.Tx, d Draft) error {
	var sessions, bindings int
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM recon_sessions WHERE draft_id=?),(SELECT count(*) FROM recon_bindings WHERE draft_id=?)`, d.ID, d.ID).Scan(&sessions, &bindings); err != nil {
		return err
	}
	if sessions == 0 && bindings == 0 {
		return nil
	}
	binding, err := readLatestReconBinding(ctx, tx, d.ID, d.Revision)
	if errors.Is(err, ErrNotFound) {
		return &StaleBindingError{Code: "STALE_BINDING", Reason: "no direction is bound to this draft"}
	}
	if err != nil {
		return err
	}
	session, pool, err := readReconSession(ctx, tx, binding.SessionID)
	if errors.Is(err, ErrNotFound) {
		return &StaleBindingError{Code: "POOL_CHANGED", Reason: "the recon session is gone"}
	}
	if errors.Is(err, ErrReconPoolStale) {
		return &StaleBindingError{Code: "POOL_CHANGED", Reason: "the frozen pool no longer matches its fingerprint"}
	}
	if err != nil {
		return err
	}
	stale, err := assessReconBinding(ctx, tx, d, binding, session, pool)
	if err != nil {
		return err
	}
	if stale != nil {
		return stale
	}
	return nil
}

// assessReconBinding returns nil when the binding still grounds the draft, or
// the first reason it cannot. It never mutates the binding.
func assessReconBinding(ctx context.Context, tx *sql.Tx, draft Draft, binding ReconBinding, session ReconSession, pool recon.Pool) (*StaleBindingError, error) {
	if binding.Status != reconBindingCurrent {
		return &StaleBindingError{Code: "STALE_BINDING", Reason: "the bound direction was superseded"}, nil
	}
	if binding.DraftID != session.DraftID || binding.DraftRevision != session.DraftRevision || binding.SessionID != session.ID {
		return &StaleBindingError{Code: "BINDING_FORGED", Reason: "the binding does not belong to this session"}, nil
	}
	var currentID string
	err := tx.QueryRowContext(ctx, `SELECT id FROM recon_sessions WHERE draft_id=? AND draft_revision=? AND status=?`, session.DraftID, session.DraftRevision, reconSessionCurrent).Scan(&currentID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && currentID != session.ID) {
		return &StaleBindingError{Code: "POOL_CHANGED", Reason: "the recon session was superseded by a newer search"}, nil
	}
	if err != nil {
		return nil, err
	}
	if session.Pool.Fingerprint != binding.PoolFingerprint {
		return &StaleBindingError{Code: "POOL_CHANGED", Reason: "the direction was chosen on a different pool"}, nil
	}
	// The recorded scope is the frozen pool's scope at choice; a row whose
	// scope drifted from its pool cannot vouch for the draft.
	if changes := reconScopeChanges(binding.Scope, session.Pool.Scope); len(changes) > 0 {
		return &StaleBindingError{Code: "BINDING_FORGED", Reason: "the recorded scope does not match the frozen pool"}, nil
	}
	var latestRevision int
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(draft_revision),0) FROM recon_sessions WHERE draft_id=?`, draft.ID).Scan(&latestRevision); err != nil {
		return nil, err
	}
	if latestRevision > binding.DraftRevision {
		return &StaleBindingError{Code: "POOL_CHANGED", Reason: "a newer recon session exists for this draft; choose the direction again"}, nil
	}
	scope, err := reconDraftScope(draft)
	if err != nil {
		return nil, err
	}
	if changes := reconScopeChanges(scope, binding.Scope); len(changes) > 0 {
		return &StaleBindingError{
			Code: "SCOPE_CHANGED", Changes: changes,
			Reason: "the draft's " + strings.Join(changes, ", ") + " changed after this direction was chosen",
		}, nil
	}
	if stale := verifyReconBinding(binding, session, pool); stale != nil {
		return stale, nil
	}
	return nil, nil
}

// reconDraftScope projects the draft's searchable scope. It is the same
// projection discovery plans with, so it compares like-for-like with a frozen
// pool's recorded scope.
func reconDraftScope(d Draft) (ReconScopeView, error) {
	var snapshot struct {
		Intent json.RawMessage `json:"intent"`
	}
	if json.Unmarshal(d.Snapshot, &snapshot) != nil {
		return ReconScopeView{}, ErrUnavailable
	}
	intent, err := inception.DecodeNative(snapshot.Intent)
	if err != nil {
		return ReconScopeView{}, reconInvalid("draft_id", "the draft has no usable search strategy")
	}
	query, _ := queryFromIntent(intent)
	query = query.Normalize()
	if err := query.Validate(); err != nil {
		return ReconScopeView{}, reconInvalid("draft_id", "complete the search concepts before binding a direction")
	}
	languages := query.Languages
	if languages == nil {
		languages = []string{}
	}
	return ReconScopeView{Topic: query.Boolean(), YearMin: query.FromYear, YearMax: query.ToYear, Languages: languages}, nil
}

// reconScopeChanges names the parts of then that differ from now, in the
// oracle's order. Every binding records the full scope, so every part is
// compared.
func reconScopeChanges(now, then ReconScopeView) []string {
	changes := []string{}
	if now.Topic != then.Topic {
		changes = append(changes, "topic")
	}
	if !sameOptionalInt(now.YearMin, then.YearMin) || !sameOptionalInt(now.YearMax, then.YearMax) {
		changes = append(changes, "years")
	}
	nowLanguages := append([]string{}, now.Languages...)
	thenLanguages := append([]string{}, then.Languages...)
	sort.Strings(nowLanguages)
	sort.Strings(thenLanguages)
	if !slices.Equal(nowLanguages, thenLanguages) {
		changes = append(changes, "languages")
	}
	return changes
}

// reconBindingPayload prefers the session's persisted distillation, which was
// verified against its digest on read, and recomputes it only when the session
// was never distilled.
func reconBindingPayload(session ReconSession, pool recon.Pool) (recon.Payload, error) {
	if session.Payload != nil {
		return *session.Payload, nil
	}
	return recon.Distill(pool, recon.DistillOptions{})
}

// reconPoolDirections is the one derivation bind validates against and the
// session detail response exposes, so a proposed label is always bindable.
func reconPoolDirections(payload recon.Payload) []recon.Direction {
	return recon.GroundedDirections(payload.MicroTaxonomy)
}

// reconDirectionView projects one derived pool direction into the shape
// recorded in recon_bindings.direction.
func reconDirectionView(direction recon.Direction) ReconBindingDirection {
	return ReconBindingDirection{
		Label: direction.Label, Concept: direction.Concept,
		AnchorDOIs: append([]string{}, direction.AnchorDOIs...),
		ObservedIn: len(direction.AnchorDOIs), Detail: direction.Detail,
		Source: reconChoicePool, Grounded: true,
	}
}

// reconBindingDerivation recomputes one binding's anchors, anchored terms and
// term evidence from the frozen pool. Bind uses it to record server-derived
// values; the stale check uses it to detect a forged or outdated row.
func reconBindingDerivation(pool recon.Pool, payload recon.Payload, binding ReconBinding) (ReconBindingDirection, map[string][]string, map[string]recon.Evidence, *StaleBindingError) {
	forged := &StaleBindingError{Code: "BINDING_FORGED", Reason: "the recorded evidence does not match the frozen pool"}
	var direction ReconBindingDirection
	anchors := []string{}
	switch binding.Choice {
	case reconChoiceNone:
		if binding.Direction.Label != "" || len(binding.Anchors) != 0 {
			return direction, nil, nil, forged
		}
		direction = ReconBindingDirection{AnchorDOIs: []string{}, Source: reconChoiceNone}
	case reconChoiceResearcher:
		if binding.Direction.Label == "" {
			return direction, nil, nil, forged
		}
		evidence := recon.TermEvidence(pool, binding.Direction.Label)
		anchors = append(anchors, evidence.AnchorDOIs...)
		direction = ReconBindingDirection{
			Label: binding.Direction.Label, Concept: binding.Direction.Label,
			AnchorDOIs: append([]string{}, evidence.AnchorDOIs...), ObservedIn: evidence.ObservedIn,
			Detail: fmt.Sprintf("your direction; it occurs in %d of %d titles or abstracts", evidence.ObservedIn, pool.Len()),
			Source: reconChoiceResearcher, Grounded: evidence.ObservedIn >= recon.MinDirectionAnchors,
		}
	case reconChoicePool:
		chosen, ok := findDirection(reconPoolDirections(payload), binding.Direction.Label)
		if !ok || len(chosen.AnchorDOIs) < recon.MinDirectionAnchors {
			return direction, nil, nil, forged
		}
		anchors = append(anchors, chosen.AnchorDOIs...)
		direction = reconDirectionView(chosen)
	default:
		return direction, nil, nil, forged
	}
	sort.Strings(anchors)
	sort.Strings(direction.AnchorDOIs)
	if !equalStrings(anchors, binding.Anchors) || !equalStrings(direction.AnchorDOIs, binding.Direction.AnchorDOIs) ||
		direction.ObservedIn != binding.Direction.ObservedIn || direction.Grounded != binding.Direction.Grounded ||
		direction.Source != binding.Direction.Source {
		return direction, nil, nil, forged
	}
	anchored := map[string][]string{}
	if direction.Concept != "" {
		anchored[direction.Concept] = append([]string{}, direction.AnchorDOIs...)
	}
	for _, term := range payload.MicroTaxonomy {
		if len(term.AnchorDOIs) == 0 {
			continue
		}
		if _, exists := anchored[term.Term]; !exists {
			anchored[term.Term] = append([]string{}, term.AnchorDOIs...)
		}
	}
	evidence := map[string]recon.Evidence{}
	if direction.Concept != "" {
		evidence[direction.Concept] = recon.TermEvidence(pool, direction.Concept)
	}
	if topic := pool.Scope().Topic; topic != "" {
		evidence[topic] = recon.TermEvidence(pool, topic)
	}
	return direction, anchored, evidence, nil
}

// verifyReconBinding re-derives a stored binding and rejects any recorded
// anchor, direction or evidence that the frozen pool does not reproduce.
func verifyReconBinding(binding ReconBinding, session ReconSession, pool recon.Pool) *StaleBindingError {
	payload, err := reconBindingPayload(session, pool)
	if err != nil {
		return &StaleBindingError{Code: "BINDING_FORGED", Reason: "the frozen pool cannot be distilled"}
	}
	digest, err := payload.Digest()
	if err != nil || digest != binding.PayloadDigest {
		return &StaleBindingError{Code: "BINDING_FORGED", Reason: "the recorded payload digest does not match the frozen pool"}
	}
	_, anchored, evidence, stale := reconBindingDerivation(pool, payload, binding)
	if stale != nil {
		return stale
	}
	if !equalAnchorMap(anchored, binding.AnchoredTerms) || !equalEvidenceMap(evidence, binding.TermEvidence) {
		return &StaleBindingError{Code: "BINDING_FORGED", Reason: "the recorded evidence does not match the frozen pool"}
	}
	return nil
}

func findDirection(directions []recon.Direction, label string) (recon.Direction, bool) {
	for _, direction := range directions {
		if direction.Label == label {
			return direction, true
		}
	}
	return recon.Direction{}, false
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalAnchorMap(a, b map[string][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, left := range a {
		if right, ok := b[key]; !ok || !equalStrings(left, right) {
			return false
		}
	}
	return true
}

func equalEvidenceMap(a, b map[string]recon.Evidence) bool {
	if len(a) != len(b) {
		return false
	}
	for key, left := range a {
		right, ok := b[key]
		if !ok || left.Hits != right.Hits || left.ObservedIn != right.ObservedIn || !equalStrings(left.AnchorDOIs, right.AnchorDOIs) {
			return false
		}
	}
	return true
}

func scanReconBinding(row *sql.Row) (ReconBinding, error) {
	var binding ReconBinding
	var directionRaw, anchorsRaw, anchoredRaw, evidenceRaw, scopeRaw []byte
	var acceptThin int
	err := row.Scan(&binding.ID, &binding.DraftID, &binding.DraftRevision, &binding.SessionID, &binding.PoolID, &binding.PoolFingerprint,
		&binding.PayloadDigest, &binding.Choice, &directionRaw, &acceptThin, &anchorsRaw, &anchoredRaw, &evidenceRaw, &scopeRaw,
		&binding.BaseUpdatedAt, &binding.Status, &binding.CreatedBy, &binding.CreatedAt, &binding.SupersededAt)
	if err != nil {
		return ReconBinding{}, err
	}
	if json.Unmarshal(directionRaw, &binding.Direction) != nil || json.Unmarshal(anchorsRaw, &binding.Anchors) != nil ||
		json.Unmarshal(anchoredRaw, &binding.AnchoredTerms) != nil || json.Unmarshal(evidenceRaw, &binding.TermEvidence) != nil ||
		json.Unmarshal(scopeRaw, &binding.Scope) != nil {
		return ReconBinding{}, ErrUnavailable
	}
	binding.AcceptThinPool = acceptThin == 1
	if binding.Anchors == nil {
		binding.Anchors = []string{}
	}
	if binding.AnchoredTerms == nil {
		binding.AnchoredTerms = map[string][]string{}
	}
	if binding.TermEvidence == nil {
		binding.TermEvidence = map[string]recon.Evidence{}
	}
	return binding, nil
}

func readSessionBinding(ctx context.Context, tx *sql.Tx, sessionID string) (ReconBinding, error) {
	binding, err := scanReconBinding(tx.QueryRowContext(ctx, `SELECT `+reconBindingColumns+` FROM recon_bindings WHERE session_id=? AND status=? LIMIT 1`, sessionID, reconBindingCurrent))
	if errors.Is(err, sql.ErrNoRows) {
		return ReconBinding{}, ErrNotFound
	}
	return binding, err
}

func readLatestReconBinding(ctx context.Context, tx *sql.Tx, draftID string, revision int) (ReconBinding, error) {
	binding, err := scanReconBinding(tx.QueryRowContext(ctx, `SELECT `+reconBindingColumns+` FROM recon_bindings WHERE draft_id=? AND draft_revision<=? ORDER BY draft_revision DESC, created_at DESC, rowid DESC LIMIT 1`, draftID, revision))
	if errors.Is(err, sql.ErrNoRows) {
		return ReconBinding{}, ErrNotFound
	}
	return binding, err
}
