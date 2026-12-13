package workspace

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	restoreStateStaged    = "staged"
	restoreStateGranting  = "granting"
	restoreStateGranted   = "granted"
	restoreStatePublished = "published"

	RestoreConfirmation = "RESTORE_AND_TAKE_OWNERSHIP"
	maxManifestBytes    = 1 << 20
)

var (
	ErrRestoreInProgress = errors.New("workspace restore already in progress")
	ErrRestoreMismatch   = errors.New("restore confirmation does not match inspected package")
)

type RestoreInspection struct {
	RestoreID          string `json:"restore_id"`
	WorkspaceID        string `json:"workspace_id"`
	WorkspaceName      string `json:"workspace_name"`
	SnapshotAt         string `json:"snapshot_at"`
	SchemaVersion      int    `json:"schema_version"`
	CreatedByActor     string `json:"created_by_actor"`
	PreviousOwner      string `json:"previous_owner"`
	ManifestDigest     string `json:"manifest_digest"`
	PackageDigest      string `json:"package_digest"`
	SnapshotDigest     string `json:"snapshot_digest"`
	AuditTailSequence  int64  `json:"audit_tail_sequence"`
	AuditTailHash      string `json:"audit_tail_hash"`
	Recovery           bool   `json:"recovery"`
	ReceivingActor     string `json:"receiving_actor"`
	Requires           string `json:"requires"`
	AccessGrantedLabel string `json:"access_granted_label"`
}

type RestoreStatus struct {
	RestoreInspection
	State           string    `json:"state"`
	Workspace       Workspace `json:"workspace"`
	RecoveryEventID string    `json:"recovery_event_id"`
	GrantedTo       string    `json:"granted_to"`
}

type restoreRow struct {
	id, actor, workspaceID, workspaceName, originalOperationID string
	manifestDigest, packageDigest, snapshotDigest              string
	snapshotAt, auditTailHash, createdByActor                  string
	schemaVersion                                              int
	auditTailSequence                                          int64
	recovery                                                   bool
	stagedDirectory, previousDirectory, previousOwner          string
	recoveryEventID, state                                     string
	response                                                   []byte
	createdAt, updatedAt                                       string
}

func (row restoreRow) inspection() RestoreInspection {
	return RestoreInspection{
		RestoreID:          row.id,
		WorkspaceID:        row.workspaceID,
		WorkspaceName:      row.workspaceName,
		SnapshotAt:         row.snapshotAt,
		SchemaVersion:      row.schemaVersion,
		CreatedByActor:     row.createdByActor,
		PreviousOwner:      row.previousOwner,
		ManifestDigest:     row.manifestDigest,
		PackageDigest:      row.packageDigest,
		SnapshotDigest:     row.snapshotDigest,
		AuditTailSequence:  row.auditTailSequence,
		AuditTailHash:      row.auditTailHash,
		Recovery:           row.recovery,
		ReceivingActor:     row.actor,
		Requires:           RestoreConfirmation,
		AccessGrantedLabel: "Local ownership: " + row.actor,
	}
}

const restoreColumns = `id,actor,workspace_id,workspace_name,original_operation_id,manifest_digest,package_digest,snapshot_digest,snapshot_at,schema_version,audit_tail_sequence,audit_tail_hash,created_by_actor,recovery,staged_directory,previous_directory,previous_owner,recovery_event_id,state,response,created_at,updated_at`

func scanRestoreRow(scanner interface{ Scan(...any) error }) (restoreRow, error) {
	var row restoreRow
	err := scanner.Scan(&row.id, &row.actor, &row.workspaceID, &row.workspaceName, &row.originalOperationID, &row.manifestDigest, &row.packageDigest, &row.snapshotDigest, &row.snapshotAt, &row.schemaVersion, &row.auditTailSequence, &row.auditTailHash, &row.createdByActor, &row.recovery, &row.stagedDirectory, &row.previousDirectory, &row.previousOwner, &row.recoveryEventID, &row.state, &row.response, &row.createdAt, &row.updatedAt)
	return row, err
}

// StageRestore stores an uploaded package in the managed data root, inspects
// it without publishing anything, and records a durable staged operation.
func (s *Store) StageRestore(ctx context.Context, actor string, packageReader io.Reader, size int64) (RestoreInspection, error) {
	if actor == "" || size <= 0 || size > MaxRestorePackageBytes {
		return RestoreInspection{}, ErrInvalidPackage
	}
	id, err := newID("OP-")
	if err != nil {
		return RestoreInspection{}, err
	}
	dir, err := os.MkdirTemp(s.root, "restore-")
	if err != nil {
		return RestoreInspection{}, err
	}
	if err = markStaging(dir); err != nil {
		_ = os.RemoveAll(dir)
		return RestoreInspection{}, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(dir)
		}
	}()
	packagePath := filepath.Join(dir, "package.zip")
	file, err := os.OpenFile(packagePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return RestoreInspection{}, err
	}
	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(file, hasher), io.LimitReader(packageReader, MaxRestorePackageBytes+1))
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil || written != size || written > MaxRestorePackageBytes {
		return RestoreInspection{}, ErrInvalidPackage
	}
	packageDigest := hex.EncodeToString(hasher.Sum(nil))
	manifest, manifestRaw, snapshot, err := inspectPackage(ctx, dir, packagePath)
	if err != nil {
		return RestoreInspection{}, err
	}
	if err = os.WriteFile(filepath.Join(dir, "manifest.json"), manifestRaw, 0600); err != nil {
		return RestoreInspection{}, err
	}
	if err = os.WriteFile(filepath.Join(dir, "operation"), []byte(manifest.CreationOperationID), 0600); err != nil {
		return RestoreInspection{}, err
	}
	if err = os.Remove(packagePath); err != nil {
		return RestoreInspection{}, err
	}
	previousDirectory, recovery, err := s.restoreTarget(ctx, actor, manifest)
	if err != nil {
		return RestoreInspection{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.db.ExecContext(ctx, `INSERT INTO restore_operations(`+restoreColumns+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,'','staged',NULL,?,?)`,
		id, actor, manifest.WorkspaceID, manifest.WorkspaceName, manifest.CreationOperationID, manifest.Digest, packageDigest, snapshot.digest,
		manifest.CreatedAt, manifest.SchemaVersion, manifest.AuditTailSequence, manifest.AuditTailHash, manifest.CreatedByActor, boolInt(recovery),
		filepath.Base(dir), previousDirectory, snapshot.owner, now, now)
	if err != nil {
		return RestoreInspection{}, err
	}
	cleanup = false
	return RestoreInspection{
		RestoreID:          id,
		WorkspaceID:        manifest.WorkspaceID,
		WorkspaceName:      manifest.WorkspaceName,
		SnapshotAt:         manifest.CreatedAt,
		SchemaVersion:      manifest.SchemaVersion,
		CreatedByActor:     manifest.CreatedByActor,
		PreviousOwner:      snapshot.owner,
		ManifestDigest:     manifest.Digest,
		PackageDigest:      packageDigest,
		SnapshotDigest:     snapshot.digest,
		AuditTailSequence:  manifest.AuditTailSequence,
		AuditTailHash:      manifest.AuditTailHash,
		Recovery:           recovery,
		ReceivingActor:     actor,
		Requires:           RestoreConfirmation,
		AccessGrantedLabel: "Local ownership: " + actor,
	}, nil
}

type manifestResult struct {
	BackupManifest
	Digest string
}

type packageSnapshot struct {
	digest string
	owner  string
	info   snapshotInfo
}

func inspectPackage(ctx context.Context, dir, packagePath string) (manifestResult, []byte, packageSnapshot, error) {
	reader, err := zip.OpenReader(packagePath)
	if err != nil {
		return manifestResult{}, nil, packageSnapshot{}, ErrInvalidPackage
	}
	defer reader.Close()
	expected := map[string]bool{"manifest.json": true, "workspace.sqlite": true}
	seen := map[string]bool{}
	var manifestFile, snapshotFile *zip.File
	for _, file := range reader.File {
		name := file.Name
		if name == "" || strings.ContainsAny(name, `/\\`) || name == "." || name == ".." || filepath.Base(name) != name || !expected[name] {
			return manifestResult{}, nil, packageSnapshot{}, ErrInvalidPackage
		}
		if seen[name] || file.FileInfo().IsDir() || file.Flags&0x1 != 0 {
			return manifestResult{}, nil, packageSnapshot{}, ErrInvalidPackage
		}
		seen[name] = true
		if file.UncompressedSize64 > MaxBackupSnapshotBytes+maxManifestBytes {
			return manifestResult{}, nil, packageSnapshot{}, ErrInvalidPackage
		}
		switch name {
		case "manifest.json":
			manifestFile = file
		case "workspace.sqlite":
			snapshotFile = file
		}
	}
	if manifestFile == nil || snapshotFile == nil {
		return manifestResult{}, nil, packageSnapshot{}, ErrInvalidPackage
	}
	manifestRaw, err := readZipFile(manifestFile, maxManifestBytes)
	if err != nil || len(manifestRaw) > maxManifestBytes {
		return manifestResult{}, nil, packageSnapshot{}, ErrInvalidPackage
	}
	manifest, err := decodeManifest(manifestRaw)
	if err != nil {
		return manifestResult{}, nil, packageSnapshot{}, err
	}
	if len(manifest.Files) != 1 || manifest.Files[0].Path != "workspace.sqlite" || manifest.Files[0].Size <= 0 || manifest.Files[0].Size > MaxBackupSnapshotBytes {
		return manifestResult{}, nil, packageSnapshot{}, ErrInvalidPackage
	}
	snapshotPath := filepath.Join(dir, "workspace.sqlite")
	snapshotFileHandle, err := os.OpenFile(snapshotPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return manifestResult{}, nil, packageSnapshot{}, err
	}
	zipReader, err := snapshotFile.Open()
	if err != nil {
		snapshotFileHandle.Close()
		return manifestResult{}, nil, packageSnapshot{}, ErrInvalidPackage
	}
	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(snapshotFileHandle, hasher), io.LimitReader(zipReader, MaxBackupSnapshotBytes+1))
	zipCloseErr := zipReader.Close()
	fileCloseErr := snapshotFileHandle.Close()
	if copyErr != nil || zipCloseErr != nil || fileCloseErr != nil || written > MaxBackupSnapshotBytes || written != manifest.Files[0].Size {
		return manifestResult{}, nil, packageSnapshot{}, ErrInvalidPackage
	}
	snapshotDigest := hex.EncodeToString(hasher.Sum(nil))
	if snapshotDigest != manifest.Files[0].SHA256 || written != int64(snapshotFile.UncompressedSize64) {
		return manifestResult{}, nil, packageSnapshot{}, ErrInvalidPackage
	}
	info, err := inspectSnapshot(ctx, snapshotPath, manifest.WorkspaceID, manifest.WorkspaceName, manifest.CreationOperationID)
	if err != nil {
		return manifestResult{}, nil, packageSnapshot{}, fmt.Errorf("%w: %v", ErrInvalidPackage, err)
	}
	if info.schemaVersion != manifest.SchemaVersion || info.tailSequence != manifest.AuditTailSequence || info.tailHash != manifest.AuditTailHash || info.creationActor != manifest.CreatedByActor {
		return manifestResult{}, nil, packageSnapshot{}, ErrInvalidPackage
	}
	return manifest, manifestRaw, packageSnapshot{digest: snapshotDigest, owner: info.owner, info: info}, nil
}

func decodeManifest(raw []byte) (manifestResult, error) {
	var decoded BackupManifest
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return manifestResult{}, ErrInvalidPackage
	}
	if decoded.Format != BackupFormat {
		return manifestResult{}, ErrInvalidPackage
	}
	if decoded.FormatVersion != BackupFormatVersion {
		return manifestResult{}, ErrUnsupportedPackage
	}
	if !validWorkspaceID(decoded.WorkspaceID) || !validPrefixedID(decoded.CreationOperationID, "OP-") || !validPrefixedID(decoded.CreatedByActor, "ACT-") {
		return manifestResult{}, ErrInvalidPackage
	}
	if !utf8.ValidString(decoded.WorkspaceName) || len(decoded.WorkspaceName) == 0 || utf8.RuneCountInString(decoded.WorkspaceName) > 200 {
		return manifestResult{}, ErrInvalidPackage
	}
	if _, err := time.Parse(time.RFC3339Nano, decoded.CreatedAt); err != nil {
		return manifestResult{}, ErrInvalidPackage
	}
	if decoded.SchemaVersion < workspaceSchemaV1 || decoded.SchemaVersion > workspaceSchemaScreening || decoded.AuditTailSequence < 1 || !validHex(decoded.AuditTailHash, 64) {
		return manifestResult{}, ErrInvalidPackage
	}
	return manifestResult{BackupManifest: decoded, Digest: digestBytes(raw)}, nil
}

func (s *Store) restoreTarget(ctx context.Context, actor string, manifest manifestResult) (string, bool, error) {
	var existingActor, state, operationID, requestKey, path string
	err := s.db.QueryRowContext(ctx, `SELECT actor,state,operation_id,request_key,coalesce(path,'') FROM workspace_catalog WHERE id=?`, manifest.WorkspaceID).Scan(&existingActor, &state, &operationID, &requestKey, &path)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", false, err
	}
	var inProgress int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM restore_operations WHERE workspace_id=? AND actor=? AND state<>'published'`, manifest.WorkspaceID, actor).Scan(&inProgress); err != nil {
		return "", false, err
	}
	if inProgress > 0 {
		return "", false, ErrRestoreInProgress
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if existingActor != actor || operationID != manifest.CreationOperationID || state != "active" {
		return "", false, ErrActiveWorkspace
	}
	if s.verifyFresh(ctx, manifest.WorkspaceID) == nil {
		return "", false, ErrActiveWorkspace
	}
	if path == "" {
		path = manifest.WorkspaceID
	}
	return path, true, nil
}

func (s *Store) ConfirmRestore(ctx context.Context, actor, restoreID, manifestDigest string) (RestoreStatus, error) {
	row, err := s.restoreRow(ctx, actor, restoreID)
	if err != nil {
		return RestoreStatus{}, err
	}
	if manifestDigest == "" || manifestDigest != row.manifestDigest {
		return RestoreStatus{}, ErrRestoreMismatch
	}
	if row.state == restoreStatePublished {
		return restoreStatusFromRow(row)
	}
	if row.state != restoreStateStaged && row.state != restoreStateGranting && row.state != restoreStateGranted {
		return RestoreStatus{}, ErrRestoreNotConfirmed
	}
	if err = s.prepareRestore(ctx, row); err != nil {
		return RestoreStatus{}, err
	}
	eventID, err := s.grantOwnership(ctx, row)
	if err != nil {
		return RestoreStatus{}, err
	}
	if err = s.markGranted(ctx, row, eventID); err != nil {
		return RestoreStatus{}, err
	}
	return s.publishRestore(ctx, row, eventID)
}

func (s *Store) RestoreStatus(ctx context.Context, actor, restoreID string) (RestoreStatus, error) {
	row, err := s.restoreRow(ctx, actor, restoreID)
	if err != nil {
		return RestoreStatus{}, err
	}
	return restoreStatusFromRow(row)
}

func (s *Store) restoreRow(ctx context.Context, actor, id string) (restoreRow, error) {
	row, err := scanRestoreRow(s.db.QueryRowContext(ctx, `SELECT `+restoreColumns+` FROM restore_operations WHERE id=? AND actor=?`, id, actor))
	if errors.Is(err, sql.ErrNoRows) {
		return restoreRow{}, ErrNotFound
	}
	if err != nil {
		return restoreRow{}, err
	}
	return row, nil
}

func restoreStatusFromRow(row restoreRow) (RestoreStatus, error) {
	if len(row.response) > 0 {
		var result RestoreStatus
		if err := json.Unmarshal(row.response, &result); err != nil {
			return RestoreStatus{}, ErrUnavailable
		}
		return result, nil
	}
	return RestoreStatus{
		RestoreInspection: row.inspection(),
		State:             row.state,
		Workspace:         Workspace{ID: row.workspaceID, Name: row.workspaceName, State: "pending"},
		RecoveryEventID:   row.recoveryEventID,
		GrantedTo:         row.actor,
	}, nil
}

func (s *Store) prepareRestore(ctx context.Context, row restoreRow) error {
	var state, operationID, requestKey string
	err := s.db.QueryRowContext(ctx, `SELECT state,operation_id,request_key FROM workspace_catalog WHERE id=?`, row.workspaceID).Scan(&state, &operationID, &requestKey)
	existing := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if existing {
		if operationID != row.originalOperationID || (state == "pending" && requestKey != "restore:"+row.id) {
			return ErrActiveWorkspace
		}
		if state == "active" && s.verifyFresh(ctx, row.workspaceID) == nil {
			return ErrActiveWorkspace
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if existing {
		if _, err = tx.ExecContext(ctx, `UPDATE workspace_catalog SET actor=? WHERE id=? AND operation_id=?`, row.actor, row.workspaceID, row.originalOperationID); err != nil {
			return err
		}
	} else {
		if _, err = tx.ExecContext(ctx, `INSERT INTO provisioning_claims(operation_id) VALUES(?) ON CONFLICT DO NOTHING`, row.originalOperationID); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO workspace_catalog(id,name,actor,operation_id,request_key,state,path) VALUES(?,?,?,?,?,'pending',?)`, row.workspaceID, row.workspaceName, row.actor, row.originalOperationID, "restore:"+row.id, row.stagedDirectory); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE restore_operations SET state=?,updated_at=? WHERE id=? AND actor=? AND state<>'published'`, restoreStateGranting, time.Now().UTC().Format(time.RFC3339Nano), row.id, row.actor); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) grantOwnership(ctx context.Context, row restoreRow) (string, error) {
	if !validManagedDirectory(row.stagedDirectory) {
		return "", ErrUnavailable
	}
	dir := filepath.Join(s.root, row.stagedDirectory)
	db, err := openDB(filepath.Join(dir, "workspace.sqlite"), true)
	if err != nil {
		return "", err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id, name, owner, operationID string
	if err := tx.QueryRowContext(ctx, `SELECT id,name,owner,operation_id FROM workspace_metadata`).Scan(&id, &name, &owner, &operationID); err != nil {
		return "", ErrUnavailable
	}
	if id != row.workspaceID || name != row.workspaceName || operationID != row.originalOperationID {
		return "", ErrUnavailable
	}
	var creationActor string
	if err := tx.QueryRowContext(ctx, `SELECT actor_id FROM creation_receipt`).Scan(&creationActor); err != nil || creationActor == "" {
		return "", ErrUnavailable
	}
	eventID := recoveryEventID(row.id)
	var envelope []byte
	var eventHash string
	err = tx.QueryRowContext(ctx, `SELECT envelope,event_hash FROM audit_events WHERE event_id=?`, eventID).Scan(&envelope, &eventHash)
	switch {
	case err == nil:
		if owner != row.actor {
			return "", ErrUnavailable
		}
		if err = validateRecoveryEvent(envelope, row, eventID); err != nil {
			return "", err
		}
	case errors.Is(err, sql.ErrNoRows):
		if owner == row.actor {
			return "", ErrUnavailable
		}
		if _, err = tx.ExecContext(ctx, `UPDATE workspace_metadata SET owner=? WHERE id=? AND owner=?`, row.actor, row.workspaceID, owner); err != nil {
			return "", err
		}
		var sequence int64
		var previous string
		if err = tx.QueryRowContext(ctx, `SELECT sequence,event_hash FROM audit_events ORDER BY sequence DESC LIMIT 1`).Scan(&sequence, &previous); err != nil {
			return "", err
		}
		event := map[string]any{
			"action":       "ownership_recovered",
			"actor_id":     row.actor,
			"actor_kind":   "local",
			"event_id":     eventID,
			"object_id":    row.workspaceID,
			"object_kind":  "workspace",
			"operation_id": row.id,
			"payload": map[string]any{
				"manifest_digest":      row.manifestDigest,
				"prior_owner":          row.previousOwner,
				"recipient_actor":      row.actor,
				"restore_operation_id": row.id,
			},
			"payload_version": 1,
			"previous_hash":   previous,
			"sequence":        sequence + 1,
			"timestamp":       time.Now().UTC().Format(time.RFC3339Nano),
			"workspace_id":    row.workspaceID,
		}
		envelope, err = canonicalCreationJSON(event)
		if err != nil {
			return "", err
		}
		eventHash = digestBytes(envelope)
		if _, err = tx.ExecContext(ctx, `INSERT INTO audit_events(sequence,event_id,encoding,envelope,event_hash) VALUES(?,?,'contract-v1',?,?)`, sequence+1, eventID, envelope, eventHash); err != nil {
			return "", err
		}
	default:
		return "", err
	}
	if _, err = VerifyAuditSnapshot(ctx, tx, row.workspaceID); err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return eventID, nil
}

func validateRecoveryEvent(envelope []byte, row restoreRow, eventID string) error {
	var event struct {
		WorkspaceID string `json:"workspace_id"`
		EventID     string `json:"event_id"`
		ActorID     string `json:"actor_id"`
		Action      string `json:"action"`
		ObjectID    string `json:"object_id"`
		ObjectKind  string `json:"object_kind"`
		OperationID string `json:"operation_id"`
		Payload     struct {
			ManifestDigest     string `json:"manifest_digest"`
			PriorOwner         string `json:"prior_owner"`
			RecipientActor     string `json:"recipient_actor"`
			RestoreOperationID string `json:"restore_operation_id"`
		} `json:"payload"`
	}
	if json.Unmarshal(envelope, &event) != nil || event.WorkspaceID != row.workspaceID || event.EventID != eventID || event.ActorID != row.actor || event.Action != "ownership_recovered" || event.ObjectID != row.workspaceID || event.ObjectKind != "workspace" || event.OperationID != row.id || event.Payload.ManifestDigest != row.manifestDigest || event.Payload.PriorOwner != row.previousOwner || event.Payload.RecipientActor != row.actor || event.Payload.RestoreOperationID != row.id {
		return ErrUnavailable
	}
	return nil
}

func (s *Store) markGranted(ctx context.Context, row restoreRow, eventID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE restore_operations SET state=?,recovery_event_id=?,updated_at=? WHERE id=? AND actor=? AND state IN (?,?,?)`, restoreStateGranted, eventID, time.Now().UTC().Format(time.RFC3339Nano), row.id, row.actor, restoreStateStaged, restoreStateGranting, restoreStateGranted)
	return err
}

func (s *Store) publishRestore(ctx context.Context, row restoreRow, eventID string) (RestoreStatus, error) {
	snapshotPath := filepath.Join(s.root, row.stagedDirectory, "workspace.sqlite")
	if !validManagedDirectory(row.stagedDirectory) {
		return RestoreStatus{}, ErrUnavailable
	}
	info, err := inspectSnapshot(ctx, snapshotPath, row.workspaceID, row.workspaceName, row.originalOperationID)
	if err != nil || info.owner != row.actor {
		return RestoreStatus{}, ErrUnavailable
	}
	stagedDB, err := openDB(snapshotPath, true)
	if err != nil {
		return RestoreStatus{}, err
	}
	var eventCount int
	if err = stagedDB.QueryRowContext(ctx, `SELECT count(*) FROM audit_events WHERE event_id=?`, eventID).Scan(&eventCount); err != nil || eventCount != 1 {
		stagedDB.Close()
		return RestoreStatus{}, ErrUnavailable
	}
	stagedDB.Close()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return RestoreStatus{}, err
	}
	defer tx.Rollback()
	if row.previousDirectory != "" {
		result, err := tx.ExecContext(ctx, `UPDATE workspace_catalog SET state='active',path=?,actor=?,name=? WHERE id=? AND operation_id=? AND state='active'`, row.stagedDirectory, row.actor, row.workspaceName, row.workspaceID, row.originalOperationID)
		if err != nil {
			return RestoreStatus{}, err
		}
		if affected, err := result.RowsAffected(); err != nil || affected != 1 {
			return RestoreStatus{}, ErrUnavailable
		}
	} else {
		result, err := tx.ExecContext(ctx, `UPDATE workspace_catalog SET state='active',path=?,actor=?,name=? WHERE id=? AND operation_id=? AND actor=? AND state='pending'`, row.stagedDirectory, row.actor, row.workspaceName, row.workspaceID, row.originalOperationID, row.actor)
		if err != nil {
			return RestoreStatus{}, err
		}
		if affected, err := result.RowsAffected(); err != nil || affected != 1 {
			return RestoreStatus{}, ErrUnavailable
		}
	}
	status := RestoreStatus{
		RestoreInspection: RestoreInspection{
			RestoreID:          row.id,
			WorkspaceID:        row.workspaceID,
			WorkspaceName:      row.workspaceName,
			SnapshotAt:         row.snapshotAt,
			SchemaVersion:      row.schemaVersion,
			CreatedByActor:     row.createdByActor,
			PreviousOwner:      row.previousOwner,
			ManifestDigest:     row.manifestDigest,
			PackageDigest:      row.packageDigest,
			SnapshotDigest:     row.snapshotDigest,
			AuditTailSequence:  row.auditTailSequence,
			AuditTailHash:      row.auditTailHash,
			Recovery:           row.previousDirectory != "",
			ReceivingActor:     row.actor,
			Requires:           RestoreConfirmation,
			AccessGrantedLabel: "Local ownership: " + row.actor,
		},
		State:           restoreStatePublished,
		Workspace:       Workspace{ID: row.workspaceID, Name: row.workspaceName, State: "active"},
		RecoveryEventID: eventID,
		GrantedTo:       row.actor,
	}
	result, err := json.Marshal(status)
	if err != nil {
		return RestoreStatus{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE restore_operations SET state=?,recovery_event_id=?,response=?,updated_at=? WHERE id=? AND actor=?`, restoreStatePublished, eventID, result, time.Now().UTC().Format(time.RFC3339Nano), row.id, row.actor); err != nil {
		return RestoreStatus{}, err
	}
	if err = tx.Commit(); err != nil {
		return RestoreStatus{}, err
	}
	return status, nil
}

func (s *Store) reconcileRestores(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT `+restoreColumns+` FROM restore_operations WHERE state IN (?,?) ORDER BY created_at`, restoreStateGranting, restoreStateGranted)
	if err != nil {
		return err
	}
	defer rows.Close()
	var pending []restoreRow
	for rows.Next() {
		row, err := scanRestoreRow(rows)
		if err != nil {
			return err
		}
		pending = append(pending, row)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, row := range pending {
		eventID, err := s.grantOwnership(ctx, row)
		if err != nil {
			continue
		}
		if err = s.markGranted(ctx, row, eventID); err != nil {
			continue
		}
		_, _ = s.publishRestore(ctx, row, eventID)
	}
	return nil
}

func recoveryEventID(restoreID string) string {
	sum := sha256.Sum256([]byte(restoreID))
	return "EVT-" + hex.EncodeToString(sum[:])[:32]
}

func readZipFile(file *zip.File, limit int64) ([]byte, error) {
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(io.LimitReader(reader, limit+1))
}

func validHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func validPrefixedID(value, prefix string) bool {
	if !strings.HasPrefix(value, prefix) || len(value) != len(prefix)+32 {
		return false
	}
	_, err := hex.DecodeString(value[len(prefix):])
	return err == nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
