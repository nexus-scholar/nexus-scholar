//go:build !windows && !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package instance

import "os"

// lock is a no-op on platforms without an advisory file lock.
func lock(string) (*os.File, error) { return nil, nil }

func unlock(*os.File) error { return nil }
