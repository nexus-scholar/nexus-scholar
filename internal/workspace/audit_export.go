package workspace

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
)

const MaxAuditExportBytes = 8 << 20
const MaxAuditExportEvents = 10000

var ErrAuditExportTooLarge = errors.New("audit export exceeds limit")

type AuditExportManifest struct {
	WorkspaceID          string `json:"workspace_id"`
	Encoding             string `json:"encoding"`
	FirstSequence        int64  `json:"first_sequence"`
	FirstHash            string `json:"first_hash"`
	LastSequence         int64  `json:"last_sequence"`
	TailHash             string `json:"tail_hash"`
	CheckpointStatus     string `json:"checkpoint_status"`
	Scope                string `json:"scope"`
	Label                string `json:"label"`
	CheckpointLimitation string `json:"checkpoint_limitation"`
	PrivacyWarning       string `json:"privacy_warning"`
}

type AuditExport struct {
	Manifest AuditExportManifest `json:"manifest"`
	Events   []AuditEvent        `json:"events"`
}

func (s *Store) ExportAudit(ctx context.Context, actor, workspaceID string) (AuditExport, error) {
	var result AuditExport
	db, err := s.auditDB(ctx, actor, workspaceID)
	if err != nil {
		return result, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	if err = s.auditIdentity(ctx, tx, actor, workspaceID, true); err != nil {
		return result, err
	}
	var count, size int64
	err = tx.QueryRowContext(ctx, `SELECT count(*),coalesce(sum(length(CAST(envelope AS BLOB))+length(CAST(event_id AS BLOB))+length(CAST(encoding AS BLOB))+length(CAST(event_hash AS BLOB))),0) FROM audit_events`).Scan(&count, &size)
	if err != nil {
		return result, err
	}
	if count > MaxAuditExportEvents || size > MaxAuditExportBytes {
		return result, ErrAuditExportTooLarge
	}
	verification, err := verifyAuditSnapshot(ctx, tx, workspaceID, false, nil)
	if err != nil {
		return result, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT sequence,event_id,encoding,envelope,event_hash FROM audit_events ORDER BY sequence`)
	if err != nil {
		return result, err
	}
	result.Events = make([]AuditEvent, 0, int(count))
	for rows.Next() {
		var e AuditEvent
		if err = rows.Scan(&e.Sequence, &e.EventID, &e.Encoding, &e.Envelope, &e.Hash); err != nil {
			rows.Close()
			return AuditExport{}, err
		}
		result.Events = append(result.Events, e)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return AuditExport{}, err
	}
	result.Manifest = AuditExportManifest{
		WorkspaceID: workspaceID, Encoding: "contract-v1", FirstSequence: 1,
		FirstHash:    result.Events[0].Hash,
		LastSequence: verification.TailSequence, TailHash: verification.TailHash,
		CheckpointStatus: verification.CheckpointStatus, Scope: "event_chain",
		Label:                "Event chain checked",
		CheckpointLimitation: "Without an independent checkpoint, replacement or truncation of a consistent chain cannot be detected and authorship cannot be established.",
		PrivacyWarning:       "Genesis event bytes include receipt identifiers and approval details. This is not a full verification bundle.",
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return AuditExport{}, err
	}
	if len(encoded) > MaxAuditExportBytes {
		return AuditExport{}, ErrAuditExportTooLarge
	}
	if err = tx.Commit(); err != nil {
		return AuditExport{}, err
	}
	return result, nil
}
