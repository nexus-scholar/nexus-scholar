package workspace

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"app/internal/assistance"
	"app/internal/discovery"

	_ "modernc.org/sqlite"
)

var (
	ErrNotFound    = errors.New("workspace not found")
	ErrUnavailable = errors.New("workspace unavailable")
	ErrConflict    = errors.New("idempotency key reused")
)

type Workspace struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
}

type Store struct {
	root        string
	db          *sql.DB
	afterCommit func(string) error

	mu          sync.Mutex
	verified    map[string]verificationEntry
	checkpoints map[string]auditCheckpoint

	assistanceMu       sync.Mutex
	assistanceProvider assistance.Provider
	assistanceWG       sync.WaitGroup
	assistanceCancels  map[string]context.CancelFunc

	discoveryMu       sync.RWMutex
	discoveryRegistry *discovery.Registry
	discoveryActive   map[string]bool
	discoveryCancels  map[string]context.CancelFunc
	discoveryWG       sync.WaitGroup

	chaseMu      sync.RWMutex
	chaseActive  map[string]bool
	chaseCancels map[string]context.CancelFunc
	chaseWG      sync.WaitGroup
}

// verificationEntry binds a cached verification to the exact catalog row, file
// identity and marker content it verified.
type verificationEntry struct {
	identity string
	size     int64
	modTime  time.Time
	file     os.FileInfo
	marker   [32]byte
	header   [32]byte
}

// fileHeader fingerprints the SQLite header, including its change counter and
// schema metadata. It is cheap and catches replacements that preserve size and
// timestamps; it is not a substitute for full verification.
func fileHeader(path string) ([32]byte, error) {
	var empty [32]byte
	file, err := os.Open(path)
	if err != nil {
		return empty, err
	}
	defer file.Close()
	buffer := make([]byte, 100)
	n, err := io.ReadFull(file, buffer)
	if err != nil && err != io.ErrUnexpectedEOF {
		return empty, err
	}
	return sha256.Sum256(buffer[:n]), nil
}

func Open(root string) (*Store, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	db, err := openDB(filepath.Join(resolved, "catalog.sqlite"), false)
	if err != nil {
		return nil, err
	}
	if err = migrate(db, catalogSchema, 5); err != nil {
		db.Close()
		return nil, err
	}
	if err = migrateClaims(db); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{root: resolved, db: db, assistanceProvider: assistance.NewFake(), assistanceCancels: map[string]context.CancelFunc{}, discoveryActive: map[string]bool{}, discoveryCancels: map[string]context.CancelFunc{}, chaseActive: map[string]bool{}, chaseCancels: map[string]context.CancelFunc{}}
	if err = s.reconcileRestores(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	if err = s.Reconcile(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	s.cleanup(context.Background(), time.Now())
	return s, nil
}

func (s *Store) Close() error {
	s.cancelDiscoveryRuns()
	s.discoveryWG.Wait()
	s.cancelChaseRuns()
	s.chaseWG.Wait()
	return s.db.Close()
}

func (s *Store) Create(ctx context.Context, actor, key, name string) (Workspace, error) {
	if actor == "" || key == "" || strings.TrimSpace(name) == "" {
		return Workspace{}, errors.New("actor, key and name required")
	}
	id, err := newID("WSP-")
	if err != nil {
		return Workspace{}, err
	}
	op, err := newID("OP-")
	if err != nil {
		return Workspace{}, err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO workspace_catalog(id,name,actor,operation_id,request_key,state) VALUES(?,?,?,?,?,'pending') ON CONFLICT(actor,request_key) DO NOTHING`, id, name, actor, op, key)
	if err != nil {
		return Workspace{}, err
	}
	var storedActor, storedOp, storedName, state string
	err = s.db.QueryRowContext(ctx, `SELECT id,name,actor,operation_id,state FROM workspace_catalog WHERE actor=? AND request_key=?`, actor, key).Scan(&id, &storedName, &storedActor, &storedOp, &state)
	if err != nil {
		return Workspace{}, err
	}
	if storedName != name {
		return Workspace{}, ErrConflict
	}
	if state == "pending" {
		if s.afterCommit != nil {
			if err = s.afterCommit("catalog"); err != nil {
				return Workspace{}, err
			}
		}
		if err = s.provision(ctx, id, storedName, storedActor, storedOp); err != nil {
			return Workspace{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
	}
	return s.Get(ctx, actor, id)
}

func (s *Store) List(ctx context.Context, actor string) ([]Workspace, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,name,state FROM workspace_catalog WHERE actor=? AND NOT EXISTS (SELECT 1 FROM restore_operations r WHERE r.workspace_id=workspace_catalog.id AND r.actor=? AND r.state<>'published') ORDER BY name,id`, actor, actor)
	if err != nil {
		return nil, err
	}
	result := []Workspace{}
	for rows.Next() {
		var w Workspace
		if err = rows.Scan(&w.ID, &w.Name, &w.State); err != nil {
			return nil, err
		}
		result = append(result, w)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range result {
		w := &result[i]
		if w.State == "active" {
			if s.verify(ctx, w.ID) != nil {
				w.State = "unavailable"
			}
		} else {
			var claimed int
			if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM provisioning_claims p JOIN workspace_catalog c ON c.operation_id=p.operation_id WHERE c.id=?)`, w.ID).Scan(&claimed); err != nil {
				return nil, err
			}
			if claimed == 1 && s.verify(ctx, w.ID) != nil {
				w.State = "unavailable"
			}
		}
	}
	return result, nil
}

func (s *Store) Get(ctx context.Context, actor, id string) (Workspace, error) {
	var w Workspace
	err := s.db.QueryRowContext(ctx, `SELECT id,name,state FROM workspace_catalog WHERE id=? AND actor=?`, id, actor).Scan(&w.ID, &w.Name, &w.State)
	if errors.Is(err, sql.ErrNoRows) {
		return Workspace{}, ErrNotFound
	}
	if err != nil {
		return Workspace{}, err
	}
	if w.State != "active" || s.verify(ctx, id) != nil {
		return Workspace{}, ErrUnavailable
	}
	dir, err := s.directory(ctx, id)
	if err != nil {
		return Workspace{}, err
	}
	db, err := openDB(filepath.Join(dir, "workspace.sqlite"), true)
	if err != nil {
		return Workspace{}, err
	}
	err = migrateDrafts(ctx, db)
	db.Close()
	if err != nil {
		return Workspace{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return w, nil
}

func (s *Store) Reconcile(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id,name,actor,operation_id FROM workspace_catalog c WHERE state='pending' AND NOT EXISTS (SELECT 1 FROM restore_operations r WHERE r.workspace_id=c.id AND r.state<>'published')`)
	if err != nil {
		return err
	}
	type entry struct{ id, name, actor, op string }
	var entries []entry
	for rows.Next() {
		var e entry
		if err = rows.Scan(&e.id, &e.name, &e.actor, &e.op); err != nil {
			rows.Close()
			return err
		}
		entries = append(entries, e)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, e := range entries {
		_ = s.provision(ctx, e.id, e.name, e.actor, e.op)
	}
	return nil
}

func (s *Store) provision(ctx context.Context, id, name, actor, op string) error {
	dir, err := s.directory(ctx, id)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO provisioning_claims(operation_id) VALUES(?) ON CONFLICT DO NOTHING`, op)
	if err != nil {
		return err
	}
	claimed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if claimed == 0 {
		if err := s.verify(ctx, id); err != nil {
			return err
		}
		_, err = s.db.ExecContext(ctx, `UPDATE workspace_catalog SET state='active' WHERE id=? AND operation_id=? AND state='pending'`, id, op)
		return err
	}
	err = os.Mkdir(dir, 0700)
	if err == nil {
		if err = os.WriteFile(filepath.Join(dir, "operation"), []byte(op), 0600); err != nil {
			return err
		}
	} else {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return ErrUnavailable
	}
	markerPath := filepath.Join(dir, "operation")
	markerInfo, err := os.Lstat(markerPath)
	if err != nil || !markerInfo.Mode().IsRegular() || markerInfo.Mode()&os.ModeSymlink != 0 {
		return ErrUnavailable
	}
	marker, err := os.ReadFile(markerPath)
	if err != nil || string(marker) != op {
		return ErrUnavailable
	}
	path := filepath.Join(dir, "workspace.sqlite")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	db, err := openDB(path, true)
	if err != nil {
		return err
	}
	defer db.Close()
	if err = migrate(db, workspaceSchema, 3); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var count int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM workspace_metadata`).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		eventID, e := newID("EVT-")
		if e != nil {
			return e
		}
		payload := map[string]any{"action": "created", "actor_id": actor, "actor_kind": "local", "event_id": eventID, "object_id": id, "object_kind": "workspace", "operation_id": op, "payload": map[string]any{"name": name}, "payload_version": 1, "previous_hash": strings.Repeat("0", 64), "sequence": 1, "timestamp": time.Now().UTC().Format(time.RFC3339Nano), "workspace_id": id}
		raw, e := canonicalCreationJSON(payload)
		if e != nil {
			return e
		}
		hash := sha256.Sum256(raw)
		if _, e = tx.ExecContext(ctx, `INSERT INTO workspace_metadata(id,name,owner,operation_id) VALUES(?,?,?,?)`, id, name, actor, op); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO audit_events(sequence,event_id,encoding,envelope,event_hash) VALUES(1,?,'contract-v1',?,?)`, eventID, raw, hex.EncodeToString(hash[:])); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO creation_receipt(workspace_id,name,actor_id,operation_id,event_id,event_hash) VALUES(?,?,?,?,?,?)`, id, name, actor, op, eventID, hex.EncodeToString(hash[:])); e != nil {
			return e
		}
	}
	if err = checkReceipt(ctx, tx, id, name, actor, op); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if s.afterCommit != nil {
		if err = s.afterCommit("workspace"); err != nil {
			return err
		}
	}
	_, err = s.db.ExecContext(ctx, `UPDATE workspace_catalog SET state='active' WHERE id=? AND operation_id=? AND state='pending'`, id, op)
	return err
}

type queryRow interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// checkReceipt checks the immutable creation receipt and creation event while
// binding the workspace to its current owner. The historical creation actor in
// the receipt and genesis event must not change when local ownership is
// recovered.
func checkReceipt(ctx context.Context, db queryRow, id, name, owner, op string) error {
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM workspace_metadata`).Scan(&count); err != nil || count != 1 {
		return ErrUnavailable
	}
	var foundID, foundName, foundOwner, foundOp string
	if err := db.QueryRowContext(ctx, `SELECT id,name,owner,operation_id FROM workspace_metadata`).Scan(&foundID, &foundName, &foundOwner, &foundOp); err != nil {
		return err
	}
	if foundID != id || foundName != name || foundOwner != owner || owner == "" || foundOp != op {
		return ErrUnavailable
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM creation_receipt`).Scan(&count); err != nil || count != 1 {
		return ErrUnavailable
	}
	var receiptID, receiptName, receiptActor, receiptOp, receiptEvent, receiptHash string
	if err := db.QueryRowContext(ctx, `SELECT workspace_id,name,actor_id,operation_id,event_id,event_hash FROM creation_receipt`).Scan(&receiptID, &receiptName, &receiptActor, &receiptOp, &receiptEvent, &receiptHash); err != nil {
		return err
	}
	if receiptID != id || receiptName != name || receiptActor == "" || receiptOp != op {
		return ErrUnavailable
	}
	var raw []byte
	var hash, eventID, encoding string
	if err := db.QueryRowContext(ctx, `SELECT envelope,event_hash,event_id,encoding FROM audit_events WHERE sequence=1`).Scan(&raw, &hash, &eventID, &encoding); err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != hash || hash != receiptHash || eventID != receiptEvent || encoding != "contract-v1" {
		return ErrUnavailable
	}
	var event struct {
		WorkspaceID string `json:"workspace_id"`
		ActorID     string `json:"actor_id"`
		ActorKind   string `json:"actor_kind"`
		OperationID string `json:"operation_id"`
		Action      string `json:"action"`
		EventID     string `json:"event_id"`
		ObjectID    string `json:"object_id"`
		ObjectKind  string `json:"object_kind"`
		Payload     struct {
			Name string `json:"name"`
		} `json:"payload"`
		PayloadVersion int    `json:"payload_version"`
		PreviousHash   string `json:"previous_hash"`
		Sequence       int    `json:"sequence"`
		Timestamp      string `json:"timestamp"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&event) != nil || event.WorkspaceID != id || event.ActorID != receiptActor || event.ActorKind != "local" || event.OperationID != op || event.Action != "created" || event.EventID != eventID || event.ObjectID != id || event.ObjectKind != "workspace" || event.Payload.Name != name || event.PayloadVersion != 1 || event.PreviousHash != strings.Repeat("0", 64) || event.Sequence != 1 {
		return ErrUnavailable
	}
	timestamp, err := time.Parse(time.RFC3339Nano, event.Timestamp)
	if err != nil || timestamp.Location() != time.UTC || event.Timestamp == "" {
		return ErrUnavailable
	}
	var fields map[string]any
	if json.Unmarshal(raw, &fields) != nil {
		return ErrUnavailable
	}
	canonical, err := canonicalCreationJSON(fields)
	if err != nil || !bytes.Equal(raw, canonical) {
		return ErrUnavailable
	}
	return nil
}

func canonicalCreationJSON(value any) ([]byte, error) {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	source := bytes.TrimSuffix(b.Bytes(), []byte("\n"))
	result := make([]byte, 0, len(source))
	for i := 0; i < len(source); {
		if source[i] == '\\' && i+1 < len(source) {
			if len(source)-i >= 6 && (string(source[i:i+6]) == `\u2028` || string(source[i:i+6]) == `\u2029`) {
				result = append(result, 0xe2, 0x80, 0xa8+(source[i+5]-'8'))
				i += 6
			} else {
				result = append(result, source[i], source[i+1])
				i += 2
			}
		} else {
			result = append(result, source[i])
			i++
		}
	}
	return result, nil
}

func (s *Store) verify(ctx context.Context, id string) error {
	return s.verifyWorkspace(ctx, id, false)
}

// verifyFresh bypasses the in-process cache. Restore decisions use it so a
// metadata-preserving replacement can never be mistaken for a healthy entry.
func (s *Store) verifyFresh(ctx context.Context, id string) error {
	return s.verifyWorkspace(ctx, id, true)
}

func (s *Store) verifyWorkspace(ctx context.Context, id string, fresh bool) error {
	var name, actor, op string
	if err := s.db.QueryRowContext(ctx, `SELECT name,actor,operation_id FROM workspace_catalog WHERE id=?`, id).Scan(&name, &actor, &op); err != nil {
		return err
	}
	dir, err := s.directory(ctx, id)
	if err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return ErrUnavailable
	}
	markerPath := filepath.Join(dir, "operation")
	markerInfo, err := os.Lstat(markerPath)
	if err != nil || !markerInfo.Mode().IsRegular() || markerInfo.Mode()&os.ModeSymlink != 0 {
		return ErrUnavailable
	}
	marker, err := os.ReadFile(markerPath)
	if err != nil || string(marker) != op {
		return ErrUnavailable
	}
	path := filepath.Join(dir, "workspace.sqlite")
	info, err = os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return ErrUnavailable
	}
	header, err := fileHeader(path)
	if err != nil {
		return ErrUnavailable
	}
	entry := verificationEntry{
		identity: fmt.Sprintf("%s|%s|%s|%s", dir, name, actor, op),
		size:     info.Size(),
		modTime:  info.ModTime(),
		file:     info,
		marker:   sha256.Sum256(marker),
		header:   header,
	}
	if !fresh && s.isVerified(id, entry) {
		return nil
	}
	db, err := openDB(path, true)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil || (version != workspaceSchemaV1 && version != workspaceSchemaDrafts && version != workspaceSchemaProtocols && version != workspaceSchemaAssistance && version != workspaceSchemaCorpus && version != workspaceSchemaScreening && version != workspaceSchemaDiscovery && version != workspaceSchemaHandoff && version != workspaceSchemaRecon && version != workspaceSchemaBindings && version != workspaceSchemaChases) {
		return ErrUnavailable
	}
	if err = checkReceipt(ctx, tx, id, name, actor, op); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.setVerified(id, entry)
	return nil
}

// isVerified reports whether this workspace was already verified at exactly
// this catalog identity, file identity, size, modification time and marker
// content. A replacement file has a different identity even when its size and
// timestamps are preserved.
func (s *Store) isVerified(id string, want verificationEntry) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	cached, ok := s.verified[id]
	if !ok || cached.identity != want.identity || cached.size != want.size || !cached.modTime.Equal(want.modTime) ||
		cached.marker != want.marker || cached.header != want.header {
		return false
	}
	return os.SameFile(cached.file, want.file)
}

func (s *Store) setVerified(id string, entry verificationEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.verified == nil {
		s.verified = map[string]verificationEntry{}
	}
	s.verified[id] = entry
}

func (s *Store) directory(ctx context.Context, id string) (string, error) {
	if !validWorkspaceID(id) {
		return "", ErrUnavailable
	}
	var path string
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(path,'') FROM workspace_catalog WHERE id=?`, id).Scan(&path); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrUnavailable
		}
		return "", err
	}
	if path == "" {
		path = id
	}
	if !validManagedDirectory(path) {
		return "", ErrUnavailable
	}
	return filepath.Join(s.root, path), nil
}

func validWorkspaceID(id string) bool {
	if len(id) != 36 || !strings.HasPrefix(id, "WSP-") {
		return false
	}
	_, err := hex.DecodeString(id[4:])
	return err == nil
}

func validManagedDirectory(name string) bool {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\:`) || strings.ContainsRune(name, 0) {
		return false
	}
	return filepath.Base(name) == name
}

func newID(prefix string) (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b[:]), nil
}

func openDB(path string, existing bool) (*sql.DB, error) {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p}
	q := u.Query()
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "busy_timeout(5000)")
	if existing {
		q.Set("mode", "rw")
	}
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err = db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func migrate(db *sql.DB, schema string, maxVersion int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > maxVersion {
		return errors.New("unsupported database schema")
	}
	if version == 0 {
		if _, err = tx.Exec(schema); err != nil {
			return err
		}
		if _, err = tx.Exec("PRAGMA user_version=1"); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func migrateClaims(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version == 1 {
		if _, err = tx.Exec(`CREATE TABLE provisioning_claims(operation_id TEXT PRIMARY KEY)`); err != nil {
			return err
		}
		if _, err = tx.Exec(`PRAGMA user_version=2`); err != nil {
			return err
		}
		version = 2
	}
	if version == 2 {
		if _, err = tx.Exec(`CREATE TABLE IF NOT EXISTS local_actor (singleton INTEGER PRIMARY KEY CHECK(singleton=1), id TEXT NOT NULL UNIQUE)`); err != nil {
			return err
		}
		if _, err = tx.Exec(`PRAGMA user_version=3`); err != nil {
			return err
		}
		version = 3
	}
	if version == 3 {
		if _, err = tx.Exec(`ALTER TABLE workspace_catalog ADD COLUMN path TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
		if _, err = tx.Exec(`CREATE TABLE IF NOT EXISTS restore_operations (
			id TEXT PRIMARY KEY,
			actor TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			workspace_name TEXT NOT NULL,
			original_operation_id TEXT NOT NULL,
			manifest_digest TEXT NOT NULL,
			package_digest TEXT NOT NULL,
			snapshot_digest TEXT NOT NULL,
			snapshot_at TEXT NOT NULL DEFAULT '',
			schema_version INTEGER NOT NULL DEFAULT 0,
			audit_tail_sequence INTEGER NOT NULL DEFAULT 0,
			audit_tail_hash TEXT NOT NULL DEFAULT '',
			created_by_actor TEXT NOT NULL DEFAULT '',
			recovery INTEGER NOT NULL DEFAULT 0,
			staged_directory TEXT NOT NULL,
			previous_directory TEXT NOT NULL DEFAULT '',
			previous_owner TEXT NOT NULL DEFAULT '',
			recovery_event_id TEXT NOT NULL DEFAULT '',
			state TEXT NOT NULL,
			response BLOB,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`); err != nil {
			return err
		}
		if _, err = tx.Exec(`CREATE INDEX IF NOT EXISTS restore_operations_actor_workspace ON restore_operations(actor,workspace_id)`); err != nil {
			return err
		}
		if _, err = tx.Exec(`PRAGMA user_version=4`); err != nil {
			return err
		}
		version = 4
	}
	if version == 4 {
		if _, err = tx.Exec(`CREATE TABLE IF NOT EXISTS installation_settings (key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at TEXT NOT NULL)`); err != nil {
			return err
		}
		if _, err = tx.Exec(`PRAGMA user_version=5`); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const catalogSchema = `CREATE TABLE workspace_catalog (id TEXT PRIMARY KEY, name TEXT NOT NULL, actor TEXT NOT NULL, operation_id TEXT NOT NULL UNIQUE, request_key TEXT NOT NULL, state TEXT NOT NULL CHECK(state IN ('pending','active')), UNIQUE(actor,request_key));`
const workspaceSchema = `CREATE TABLE workspace_metadata (id TEXT PRIMARY KEY, name TEXT NOT NULL, owner TEXT NOT NULL, operation_id TEXT NOT NULL UNIQUE); CREATE TABLE audit_events (sequence INTEGER PRIMARY KEY, event_id TEXT NOT NULL UNIQUE, encoding TEXT NOT NULL, envelope BLOB NOT NULL, event_hash TEXT NOT NULL); CREATE TABLE creation_receipt(workspace_id TEXT PRIMARY KEY, name TEXT NOT NULL, actor_id TEXT NOT NULL, operation_id TEXT NOT NULL UNIQUE, event_id TEXT NOT NULL UNIQUE, event_hash TEXT NOT NULL, FOREIGN KEY(event_id) REFERENCES audit_events(event_id));`
