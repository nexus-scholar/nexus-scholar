//go:build windows

package instance

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// sharingViolation is ERROR_SHARING_VIOLATION, returned when another process
// holds the file without sharing.
const sharingViolation syscall.Errno = 32

// lock opens the data root's lock file without sharing, so the handle itself
// is the lock: Windows refuses a second open until this process exits.
func lock(dir string) (*os.File, error) {
	name := filepath.Join(dir, "nexus.lock")
	path, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	handle, err := syscall.CreateFile(path,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		0,
		nil,
		syscall.OPEN_ALWAYS,
		syscall.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		if errors.Is(err, sharingViolation) {
			return nil, ErrAlreadyRunning
		}

		return nil, err
	}

	return os.NewFile(uintptr(handle), name), nil
}

// unlock does nothing: closing the handle releases the lock.
func unlock(*os.File) error { return nil }
