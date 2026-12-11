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
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	BackupFormat        = "nexus-workspace-backup"
	BackupFormatVersion = 1

	// MaxBackupSnapshotBytes bounds the copied SQLite database.
	MaxBackupSnapshotBytes = 64 << 20
	// MaxBackupPackageBytes bounds the generated zip archive.
	MaxBackupPackageBytes = 96 << 20
	// MaxRestorePackageBytes bounds an uploaded restore package.
	MaxRestorePackageBytes = 96 << 20
)

var (
	ErrInvalidPackage      = errors.New("invalid workspace backup package")
	ErrUnsupportedPackage  = errors.New("unsupported workspace backup package")
	ErrActiveWorkspace     = errors.New("workspace is already active")
	ErrRestoreNotConfirmed = errors.New("restore has not been confirmed")
)

// BackupManifest describes one self-contained workspace backup. The listed
// files are the only members of the package; anything else is rejected.
type BackupManifest struct {
	Format              string       `json:"format"`
	FormatVersion       int          `json:"format_version"`
	WorkspaceID         string       `json:"workspace_id"`
	WorkspaceName       string       `json:"workspace_name"`
	CreatedAt           string       `json:"created_at"`
	CreatedByActor      string       `json:"created_by_actor"`
	CreationOperationID string       `json:"creation_operation_id"`
	SchemaVersion       int          `json:"schema_version"`
	AuditTailSequence   int64        `json:"audit_tail_sequence"`
	AuditTailHash       string       `json:"audit_tail_hash"`
	Files               []BackupFile `json:"files"`
	Excludes            []string     `json:"excludes,omitempty"`
}

type BackupFile struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type BackupPackage struct {
	Name string
	Data []byte
}

// Backup writes a consistent, verified snapshot of one active workspace. The
// package contains only workspace data: the device catalog, local sessions and
// launcher secrets are never included.
func (s *Store) Backup(ctx context.Context, actor, workspaceID string) (BackupPackage, error) {
	w, err := s.Get(ctx, actor, workspaceID)
	if err != nil {
		return BackupPackage{}, err
	}
	var catalogOperation string
	if err := s.db.QueryRowContext(ctx, `SELECT operation_id FROM workspace_catalog WHERE id=? AND actor=? AND state='active'`, workspaceID, actor).Scan(&catalogOperation); err != nil {
		return BackupPackage{}, ErrUnavailable
	}
	dir, err := s.directory(ctx, workspaceID)
	if err != nil {
		return BackupPackage{}, err
	}
	source := filepath.Join(dir, "workspace.sqlite")
	temp, err := os.MkdirTemp(s.root, "backup-")
	if err != nil {
		return BackupPackage{}, err
	}
	defer os.RemoveAll(temp)
	if err = markStaging(temp); err != nil {
		return BackupPackage{}, err
	}
	snapshotPath := filepath.Join(temp, "workspace.sqlite")
	db, err := openDB(source, true)
	if err != nil {
		return BackupPackage{}, err
	}
	_, err = db.ExecContext(ctx, `VACUUM INTO `+sqliteString(filepath.ToSlash(snapshotPath)))
	db.Close()
	if err != nil {
		return BackupPackage{}, fmt.Errorf("%w: snapshot: %v", ErrUnavailable, err)
	}
	fileInfo, err := os.Lstat(snapshotPath)
	if err != nil || !fileInfo.Mode().IsRegular() || fileInfo.Mode()&os.ModeSymlink != 0 {
		return BackupPackage{}, ErrUnavailable
	}
	if fileInfo.Size() > MaxBackupSnapshotBytes {
		return BackupPackage{}, fmt.Errorf("%w: snapshot exceeds %d bytes", ErrUnavailable, MaxBackupSnapshotBytes)
	}
	raw, err := os.ReadFile(snapshotPath)
	if err != nil {
		return BackupPackage{}, err
	}
	hash := digestBytes(raw)
	snapshot, err := inspectSnapshot(ctx, snapshotPath, workspaceID, w.Name, catalogOperation)
	if err != nil {
		return BackupPackage{}, fmt.Errorf("%w: snapshot verification: %v", ErrUnavailable, err)
	}
	manifest := BackupManifest{
		Format:              BackupFormat,
		FormatVersion:       BackupFormatVersion,
		WorkspaceID:         workspaceID,
		WorkspaceName:       w.Name,
		CreatedAt:           time.Now().UTC().Format(time.RFC3339Nano),
		CreatedByActor:      snapshot.creationActor,
		CreationOperationID: catalogOperation,
		SchemaVersion:       snapshot.schemaVersion,
		AuditTailSequence:   snapshot.tailSequence,
		AuditTailHash:       snapshot.tailHash,
		Files: []BackupFile{{
			Path:   "workspace.sqlite",
			Size:   int64(len(raw)),
			SHA256: hash,
		}},
		Excludes: []string{
			"device catalog",
			"local sessions and launcher secrets",
			"credentials",
		},
	}
	manifestRaw, err := json.Marshal(manifest)
	if err != nil {
		return BackupPackage{}, err
	}
	var archive bytes.Buffer
	zw := zip.NewWriter(&archive)
	if err = addZipFile(zw, "manifest.json", manifestRaw); err != nil {
		return BackupPackage{}, err
	}
	if err = addZipFile(zw, "workspace.sqlite", raw); err != nil {
		return BackupPackage{}, err
	}
	if err = zw.Close(); err != nil {
		return BackupPackage{}, err
	}
	if archive.Len() > MaxBackupPackageBytes {
		return BackupPackage{}, fmt.Errorf("%w: backup exceeds %d bytes", ErrUnavailable, MaxBackupPackageBytes)
	}
	name := fmt.Sprintf("nexus-workspace-%s-%s.zip", workspaceID, time.Now().UTC().Format("20060102-150405"))
	return BackupPackage{Name: name, Data: archive.Bytes()}, nil
}

type snapshotInfo struct {
	creationActor string
	owner         string
	schemaVersion int
	tailSequence  int64
	tailHash      string
}

func inspectSnapshot(ctx context.Context, path, workspaceID, name, operationID string) (snapshotInfo, error) {
	db, err := openDB(path, true)
	if err != nil {
		return snapshotInfo{}, err
	}
	defer db.Close()
	var integrity string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&integrity); err != nil || integrity != "ok" {
		return snapshotInfo{}, ErrUnavailable
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return snapshotInfo{}, err
	}
	defer tx.Rollback()
	var info snapshotInfo
	if err := tx.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&info.schemaVersion); err != nil || info.schemaVersion < workspaceSchemaV1 || info.schemaVersion > workspaceSchemaProtocols {
		return snapshotInfo{}, ErrUnavailable
	}
	verification, err := VerifyAuditSnapshot(ctx, tx, workspaceID)
	if err != nil {
		return snapshotInfo{}, err
	}
	var foundID, foundName, owner, foundOperation string
	if err := tx.QueryRowContext(ctx, `SELECT id,name,owner,operation_id FROM workspace_metadata`).Scan(&foundID, &foundName, &owner, &foundOperation); err != nil {
		return snapshotInfo{}, err
	}
	if foundID != workspaceID || foundName != name || owner == "" || foundOperation != operationID {
		return snapshotInfo{}, ErrUnavailable
	}
	info.owner = owner
	if err := tx.QueryRowContext(ctx, `SELECT actor_id FROM creation_receipt`).Scan(&info.creationActor); err != nil || info.creationActor == "" {
		return snapshotInfo{}, ErrUnavailable
	}
	info.tailSequence = verification.TailSequence
	info.tailHash = verification.TailHash
	return info, tx.Commit()
}

func addZipFile(zw *zip.Writer, name string, data []byte) error {
	header := &zip.FileHeader{Name: name, Method: zip.Deflate}
	header.SetMode(0600)
	writer, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = writer.Write(data)
	return err
}

func sqliteString(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func digestBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
