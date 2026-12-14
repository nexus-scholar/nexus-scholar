//go:build !windows && !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package instance

// processAlive cannot inspect processes on platforms without the lock, so a
// record there always falls back to the lock error.
func processAlive(int) bool { return false }
