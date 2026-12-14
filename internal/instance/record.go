package instance

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// RecordFile is the name of the running instance's contact record inside the
// data root. The lock stays authoritative: the record only lets a second
// launch reach the UI of the process that already holds the lock.
const RecordFile = "instance.json"

var (
	// ErrNoRecord reports that the data root has no readable instance record.
	ErrNoRecord = errors.New("no running instance record")
	// ErrInvalidRecord reports a record with missing or unusable fields.
	ErrInvalidRecord = errors.New("invalid running instance record")
	// ErrStaleRecord reports a record whose process has exited.
	ErrStaleRecord = errors.New("stale running instance record")
)

// Record describes the instance that holds a data root's lock. URL is the
// local address that reopens its UI; StartedAt distinguishes a reused PID.
type Record struct {
	PID       int       `json:"pid"`
	URL       string    `json:"url"`
	StartedAt time.Time `json:"started_at"`
}

// Validate reports whether the record can still reach its instance. The URL
// must be a loopback HTTP origin with a port and a path, and the process must
// be alive.
func (r Record) Validate() error {
	return r.validate(processAlive)
}

func (r Record) validate(alive func(int) bool) error {
	if r.PID <= 0 || r.URL == "" || r.StartedAt.IsZero() {
		return ErrInvalidRecord
	}
	u, err := url.Parse(r.URL)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Hostname() != "127.0.0.1" || u.Path == "" {
		return ErrInvalidRecord
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 || strconv.Itoa(port) != u.Port() {
		return ErrInvalidRecord
	}
	if alive == nil || !alive(r.PID) {
		return ErrStaleRecord
	}

	return nil
}

// WriteRecord replaces dir's instance record atomically.
func WriteRecord(dir string, rec Record) error {
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".instance-*.tmp")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	if _, err := file.Write(data); err != nil {
		file.Close()

		return err
	}
	if err := file.Close(); err != nil {
		return err
	}

	return os.Rename(name, filepath.Join(dir, RecordFile))
}

// ReadRecord loads dir's instance record.
func ReadRecord(dir string) (Record, error) {
	data, err := os.ReadFile(filepath.Join(dir, RecordFile))
	if errors.Is(err, os.ErrNotExist) {
		return Record{}, ErrNoRecord
	}
	if err != nil {
		return Record{}, err
	}
	var rec Record
	if err := json.Unmarshal(data, &rec); err != nil {
		return Record{}, fmt.Errorf("%w: %v", ErrInvalidRecord, err)
	}

	return rec, nil
}

// RemoveRecord deletes dir's instance record. It is safe when none exists.
func RemoveRecord(dir string) error {
	err := os.Remove(filepath.Join(dir, RecordFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return err
}
