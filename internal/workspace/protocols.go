package workspace

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"app/internal/inception"
)

var (
	ErrExpiredPreview   = errors.New("preview expired")
	ErrPreviewMismatch  = errors.New("preview does not match confirmation")
	ErrAlreadyConfirmed = errors.New("draft already confirmed")
)

const compilerVersion = "native-v1"

type Preview struct {
	ID                      string                     `json:"preview_id"`
	DraftRevision           int                        `json:"draft_revision"`
	TemplateID              string                     `json:"template_id"`
	TemplateVersion         string                     `json:"template_version"`
	CompilerVersion         string                     `json:"compiler_version"`
	EncodingProfile         string                     `json:"encoding_profile"`
	Fingerprint             string                     `json:"fingerprint"`
	CanonicalBytes          []byte                     `json:"canonical_bytes"`
	Effective               []inception.EffectiveField `json:"effective"`
	SearchPlan              inception.SearchPlan       `json:"search_plan"`
	QuestionReferences      []inception.QuestionRef    `json:"question_references"`
	Status                  string                     `json:"status"`
	Warnings                []string                   `json:"warnings"`
	RequiredAcknowledgments []string                   `json:"required_acknowledgments"`
	ExpiresAt               string                     `json:"expires_at"`
}

type Confirmation struct {
	WorkspaceID     string   `json:"workspace_id"`
	ReceiptID       string   `json:"receipt_id"`
	ReviewID        string   `json:"review_id"`
	ProtocolVersion int      `json:"protocol_version"`
	EncodingProfile string   `json:"encoding_profile"`
	Fingerprint     string   `json:"fingerprint"`
	DraftID         string   `json:"draft_id"`
	DraftRevision   int      `json:"draft_revision"`
	DraftDigest     string   `json:"draft_digest"`
	PreviewID       string   `json:"preview_id"`
	ActorID         string   `json:"actor_id"`
	Acknowledgments []string `json:"acknowledgments"`
	EventID         string   `json:"event_id"`
}

type Protocol struct {
	Confirmation    Confirmation `json:"receipt"`
	CanonicalBytes  []byte       `json:"canonical_bytes"`
	Fingerprint     string       `json:"fingerprint"`
	EncodingProfile string       `json:"encoding_profile"`
	Status          string       `json:"status"`
}

func (s *Store) CreatePreview(ctx context.Context, actor, workspaceID, draftID string, revision int) (Preview, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return Preview{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Preview{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE drafts SET state=state WHERE 0`); err != nil {
		return Preview{}, err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return Preview{}, err
	}
	d, err := readDraft(ctx, tx, draftID, 0)
	if err != nil {
		return Preview{}, err
	}
	if d.Revision != revision || d.State != "draft" {
		return Preview{}, &StaleDraftError{CurrentRevision: d.Revision}
	}
	if d.TemplateID != "PRISMA_SLR" || d.TemplateVersion != "1" {
		return Preview{}, ErrUnavailable
	}
	// Grounding lives beside the draft, not inside the intent bytes: a preview
	// rechecks the stored binding instead of trusting the snapshot.
	if err = s.requireReconBinding(ctx, tx, d); err != nil {
		return Preview{}, err
	}
	id, err := newID("PRV-")
	if err != nil {
		return Preview{}, err
	}
	protocolID, err := newID("PRO-")
	if err != nil {
		return Preview{}, err
	}
	now := time.Now().UTC()
	compiled, err := inception.CompileDraftSnapshot(d.Snapshot, protocolID, now.Format(time.RFC3339Nano))
	if err != nil {
		return Preview{}, err
	}
	p := Preview{ID: id, DraftRevision: revision, TemplateID: d.TemplateID, TemplateVersion: d.TemplateVersion, CompilerVersion: compilerVersion, EncodingProfile: compiled.EncodingProfile, Fingerprint: compiled.Fingerprint, CanonicalBytes: append([]byte(nil), compiled.Protocol...), Effective: compiled.Effective, SearchPlan: compiled.SearchPlan, QuestionReferences: compiled.QuestionRefs, Status: compiled.Status, Warnings: []string{}, RequiredAcknowledgments: []string{"IMMUTABLE_PROTOCOL_V1"}, ExpiresAt: now.Add(30 * time.Minute).Format(time.RFC3339Nano)}
	raw, err := json.Marshal(p)
	if err != nil {
		return Preview{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO previews VALUES(?,?,?,?,?,?,?,?,?,?,?)`, id, actor, draftID, revision, d.Digest, d.TemplateID, d.TemplateVersion, compilerVersion, p.ExpiresAt, raw, digest(raw))
	if err != nil {
		return Preview{}, err
	}
	if err = tx.Commit(); err != nil {
		return Preview{}, err
	}
	return p, nil
}

func (s *Store) ConfirmDraft(ctx context.Context, actor, workspaceID, draftID, key, previewID, fingerprint string, acknowledgments []string) (Confirmation, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return Confirmation{}, err
	}
	defer db.Close()
	acks := append([]string{}, acknowledgments...)
	sort.Strings(acks)
	request, _ := json.Marshal([]any{draftID, previewID, fingerprint, acks})
	hash := digest(request)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Confirmation{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE drafts SET state=state WHERE 0`); err != nil {
		return Confirmation{}, err
	}
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return Confirmation{}, err
	}
	var oldHash, reviewID string
	var response []byte
	err = tx.QueryRowContext(ctx, `SELECT request_hash,review_id,response FROM confirmation_requests WHERE actor=? AND request_key=?`, actor, key).Scan(&oldHash, &reviewID, &response)
	if err == nil {
		if hash != oldHash {
			return Confirmation{}, ErrConflict
		}
		p, err := readProtocol(ctx, tx, workspaceID, reviewID)
		if err != nil {
			return Confirmation{}, err
		}
		var receipt Confirmation
		if json.Unmarshal(response, &receipt) != nil {
			return Confirmation{}, ErrUnavailable
		}
		raw, _ := json.Marshal(p.Confirmation)
		if string(raw) != string(response) {
			return Confirmation{}, ErrUnavailable
		}
		return receipt, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Confirmation{}, err
	}
	if actor == "" || key == "" {
		return Confirmation{}, &inception.Invalid{Field: "idempotency_key", Message: "actor and idempotency key required"}
	}
	for i, a := range acks {
		if a == "" || (i > 0 && a == acks[i-1]) {
			return Confirmation{}, &inception.Invalid{Field: "acknowledgments", Message: "codes must be nonempty and unique"}
		}
	}
	if previewID == "" || fingerprint == "" {
		return Confirmation{}, &inception.Invalid{Field: "preview_id", Message: "preview ID and fingerprint required"}
	}
	d, err := readDraft(ctx, tx, draftID, 0)
	if err != nil {
		return Confirmation{}, err
	}
	if d.State != "draft" {
		return Confirmation{}, ErrAlreadyConfirmed
	}
	// Recheck the binding at confirmation as well: a draft scope edited after
	// the preview must not be committed under an older direction.
	if err = s.requireReconBinding(ctx, tx, d); err != nil {
		return Confirmation{}, err
	}
	var previewActor, previewDraft, draftDigest, templateID, templateVersion, compiler, expires, dataDigest string
	var rev int
	var data []byte
	err = tx.QueryRowContext(ctx, `SELECT actor,draft_id,revision,draft_digest,template_id,template_version,compiler_version,expires_at,data,data_digest FROM previews WHERE id=?`, previewID).Scan(&previewActor, &previewDraft, &rev, &draftDigest, &templateID, &templateVersion, &compiler, &expires, &data, &dataDigest)
	if errors.Is(err, sql.ErrNoRows) {
		return Confirmation{}, ErrNotFound
	}
	if err != nil {
		return Confirmation{}, err
	}
	if previewActor != actor || previewDraft != draftID {
		return Confirmation{}, ErrNotFound
	}
	if rev != d.Revision {
		return Confirmation{}, &StaleDraftError{CurrentRevision: d.Revision}
	}
	// Expiry is checked before payload integrity so an expired preview keeps
	// its documented recovery response even after cleanup tombstones its data.
	expiry, err := time.Parse(time.RFC3339Nano, expires)
	if err != nil {
		return Confirmation{}, ErrUnavailable
	}
	if !time.Now().UTC().Before(expiry) {
		return Confirmation{}, ErrExpiredPreview
	}
	var p Preview
	if digest(data) != dataDigest || json.Unmarshal(data, &p) != nil || p.ID != previewID || p.DraftRevision != rev || p.ExpiresAt != expires || p.TemplateID != templateID || p.TemplateVersion != templateVersion || p.CompilerVersion != compiler || p.Fingerprint != "sha256:"+digest(p.CanonicalBytes) || draftDigest != d.Digest {
		return Confirmation{}, ErrUnavailable
	}
	if templateID != d.TemplateID || templateVersion != d.TemplateVersion || compiler != compilerVersion || p.EncodingProfile != inception.NativeEncodingProfile {
		return Confirmation{}, ErrPreviewMismatch
	}
	if fingerprint != p.Fingerprint {
		return Confirmation{}, ErrPreviewMismatch
	}
	required := append([]string{}, p.RequiredAcknowledgments...)
	sort.Strings(required)
	if len(required) != len(acks) {
		return Confirmation{}, ErrPreviewMismatch
	}
	for i := range required {
		if required[i] != acks[i] {
			return Confirmation{}, ErrPreviewMismatch
		}
	}
	reviewID, err = newID("REV-")
	if err != nil {
		return Confirmation{}, err
	}
	receiptID, err := newID("RCT-")
	if err != nil {
		return Confirmation{}, err
	}
	eventID, err := newID("EVT-")
	if err != nil {
		return Confirmation{}, err
	}
	operationID, err := newID("OP-")
	if err != nil {
		return Confirmation{}, err
	}
	r := Confirmation{WorkspaceID: workspaceID, ReceiptID: receiptID, ReviewID: reviewID, ProtocolVersion: 1, EncodingProfile: p.EncodingProfile, Fingerprint: p.Fingerprint, DraftID: draftID, DraftRevision: rev, DraftDigest: d.Digest, PreviewID: previewID, ActorID: actor, Acknowledgments: acks, EventID: eventID}
	var sequence int
	var previous string
	if err = tx.QueryRowContext(ctx, `SELECT sequence,event_hash FROM audit_events ORDER BY sequence DESC LIMIT 1`).Scan(&sequence, &previous); err != nil {
		return Confirmation{}, err
	}
	event := map[string]any{"action": "genesis", "actor_id": actor, "actor_kind": "local", "event_id": eventID, "object_id": reviewID, "object_kind": "protocol", "operation_id": operationID, "payload": r, "payload_version": 1, "previous_hash": previous, "sequence": sequence + 1, "timestamp": time.Now().UTC().Format(time.RFC3339Nano), "workspace_id": workspaceID}
	eventRaw, err := canonicalCreationJSON(event)
	if err != nil {
		return Confirmation{}, err
	}
	response, err = json.Marshal(r)
	if err != nil {
		return Confirmation{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_events VALUES(?,?,'contract-v1',?,?)`, sequence+1, eventID, eventRaw, digest(eventRaw)); err != nil {
		return Confirmation{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO reviews VALUES(?,?)`, reviewID, draftID); err != nil {
		return Confirmation{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO protocol_versions VALUES(?,1,?,?,?,?,?)`, reviewID, previewID, p.Fingerprint, p.CanonicalBytes, eventID, response); err != nil {
		return Confirmation{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE drafts SET state='confirmed' WHERE id=?`, draftID); err != nil {
		return Confirmation{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO confirmation_requests VALUES(?,?,?,?,?)`, actor, key, hash, reviewID, response); err != nil {
		return Confirmation{}, err
	}
	if err = tx.Commit(); err != nil {
		return Confirmation{}, err
	}
	return r, nil
}

func (s *Store) GetProtocol(ctx context.Context, actor, workspaceID, reviewID string) (Protocol, error) {
	db, err := s.draftDB(ctx, actor, workspaceID)
	if err != nil {
		return Protocol{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Protocol{}, err
	}
	defer tx.Rollback()
	if err = s.checkAuditChain(ctx, tx, workspaceID); err != nil {
		return Protocol{}, err
	}
	p, err := readProtocol(ctx, tx, workspaceID, reviewID)
	if err != nil {
		return Protocol{}, err
	}
	if err = tx.Commit(); err != nil {
		return Protocol{}, err
	}
	return p, nil
}

func readProtocol(ctx context.Context, tx *sql.Tx, workspaceID, reviewID string) (Protocol, error) {
	var raw, receiptRaw, eventRaw []byte
	var fingerprint, eventID, previewID, draftID string
	err := tx.QueryRowContext(ctx, `SELECT p.protocol,p.fingerprint,p.event_id,p.preview_id,p.receipt,r.draft_id,e.envelope FROM protocol_versions p JOIN reviews r ON r.id=p.review_id JOIN audit_events e ON e.event_id=p.event_id WHERE p.review_id=? AND p.version=1`, reviewID).Scan(&raw, &fingerprint, &eventID, &previewID, &receiptRaw, &draftID, &eventRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return Protocol{}, ErrNotFound
	}
	if err != nil {
		return Protocol{}, err
	}
	var receipt Confirmation
	var event struct {
		WorkspaceID string       `json:"workspace_id"`
		ActorID     string       `json:"actor_id"`
		ObjectID    string       `json:"object_id"`
		Action      string       `json:"action"`
		Payload     Confirmation `json:"payload"`
	}
	if json.Unmarshal(receiptRaw, &receipt) != nil || json.Unmarshal(eventRaw, &event) != nil {
		return Protocol{}, ErrUnavailable
	}
	eventReceipt, _ := json.Marshal(event.Payload)
	if string(eventReceipt) != string(receiptRaw) || receipt.WorkspaceID != workspaceID || event.WorkspaceID != workspaceID || event.ActorID != receipt.ActorID || event.ObjectID != reviewID || event.Action != "genesis" || receipt.ReviewID != reviewID || receipt.EventID != eventID || receipt.PreviewID != previewID || receipt.DraftID != draftID || receipt.ProtocolVersion != 1 || receipt.EncodingProfile != inception.NativeEncodingProfile || receipt.Fingerprint != fingerprint || fingerprint != "sha256:"+digest(raw) {
		return Protocol{}, ErrUnavailable
	}
	var count int
	var requestResponse []byte
	var requestHash string
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM confirmation_requests WHERE review_id=? AND actor=?`, reviewID, receipt.ActorID).Scan(&count); err != nil || count != 1 {
		return Protocol{}, ErrUnavailable
	}
	if err := tx.QueryRowContext(ctx, `SELECT response,request_hash FROM confirmation_requests WHERE review_id=? AND actor=?`, reviewID, receipt.ActorID).Scan(&requestResponse, &requestHash); err != nil || string(requestResponse) != string(receiptRaw) {
		return Protocol{}, ErrUnavailable
	}
	request, err := json.Marshal([]any{receipt.DraftID, receipt.PreviewID, receipt.Fingerprint, receipt.Acknowledgments})
	if err != nil || digest(request) != requestHash {
		return Protocol{}, ErrUnavailable
	}
	for i, code := range receipt.Acknowledgments {
		if code == "" || (i > 0 && receipt.Acknowledgments[i-1] >= code) {
			return Protocol{}, ErrUnavailable
		}
	}
	d, err := readDraft(ctx, tx, draftID, receipt.DraftRevision)
	if err != nil || d.Digest != receipt.DraftDigest || d.State != "confirmed" {
		return Protocol{}, ErrUnavailable
	}
	var previewData []byte
	var previewHash, previewActor, previewDraft, previewDigest, templateID, templateVersion, compiler, expires string
	var revision int
	err = tx.QueryRowContext(ctx, `SELECT data,data_digest,actor,draft_id,revision,draft_digest,template_id,template_version,compiler_version,expires_at FROM previews WHERE id=?`, previewID).Scan(&previewData, &previewHash, &previewActor, &previewDraft, &revision, &previewDigest, &templateID, &templateVersion, &compiler, &expires)
	var preview Preview
	if err != nil || digest(previewData) != previewHash || json.Unmarshal(previewData, &preview) != nil ||
		preview.ID != previewID || previewActor != receipt.ActorID || previewDraft != draftID || revision != receipt.DraftRevision || previewDigest != receipt.DraftDigest ||
		templateID != d.TemplateID || templateVersion != d.TemplateVersion || compiler != compilerVersion ||
		preview.TemplateID != templateID || preview.TemplateVersion != templateVersion || preview.CompilerVersion != compiler || preview.DraftRevision != revision || preview.ExpiresAt != expires ||
		preview.EncodingProfile != receipt.EncodingProfile || preview.Fingerprint != fingerprint || !bytes.Equal(preview.CanonicalBytes, raw) {
		return Protocol{}, ErrUnavailable
	}
	required := append([]string{}, preview.RequiredAcknowledgments...)
	sort.Strings(required)
	if len(required) != len(receipt.Acknowledgments) {
		return Protocol{}, ErrUnavailable
	}
	for i := range required {
		if required[i] != receipt.Acknowledgments[i] {
			return Protocol{}, ErrUnavailable
		}
	}
	return Protocol{Confirmation: receipt, CanonicalBytes: raw, Fingerprint: fingerprint, EncodingProfile: receipt.EncodingProfile, Status: inception.PlannedStatus}, nil
}
