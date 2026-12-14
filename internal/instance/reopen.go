package instance

// Reopen opens the UI of the instance holding dir's lock by handing the
// recorded URL to open. It never takes or bypasses the lock; callers use it
// only after Acquire reported ErrAlreadyRunning. When the record is missing,
// malformed or stale, Reopen returns ErrAlreadyRunning so the caller can keep
// reporting the original lock error.
func Reopen(dir string, open func(string) error) error {
	rec, err := ReadRecord(dir)
	if err != nil {
		return ErrAlreadyRunning
	}
	if err := rec.Validate(); err != nil {
		return ErrAlreadyRunning
	}

	return open(rec.URL)
}
