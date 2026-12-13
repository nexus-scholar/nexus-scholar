// Package instance guards a data root against use by two Nexus processes at
// once. The workspace audit chain assumes a single writer per data root, so a
// second process must fail before it opens the store.
package instance

import (
	"errors"
	"os"
)

// ErrAlreadyRunning reports that another process holds the data root.
var ErrAlreadyRunning = errors.New("another Nexus Scholar instance is already using this data root")

// Lock is a held exclusive lock on a data root.
type Lock struct {
	file *os.File
}

// Acquire takes an exclusive lock on dir, failing with ErrAlreadyRunning when
// another process holds it. The operating system releases the lock when the
// process exits, so a crash never leaves a stale lock behind.
func Acquire(dir string) (*Lock, error) {
	file, err := lock(dir)
	if err != nil {
		return nil, err
	}

	return &Lock{file: file}, nil
}

// Release drops the lock. It is safe to call more than once.
func (l *Lock) Release() error {
	if l == nil || l.file == nil {
		return nil
	}
	file := l.file
	l.file = nil

	return errors.Join(unlock(file), file.Close())
}
