// Package desktop hosts the operating-system integration that keeps a running
// Nexus instance reachable from the desktop: the notification-area icon with
// its Open and Quit actions. Platforms without a tray report ErrUnavailable so
// the caller can fall back to the console-blocking behavior.
package desktop

import (
	"context"
	"errors"
)

// ErrUnavailable reports that this platform has no tray implementation.
var ErrUnavailable = errors.New("desktop tray is unavailable on this platform")

// Actions are the application callbacks the tray drives.
type Actions struct {
	// Open brings the research UI up in the browser.
	Open func() error
	// Quit requests the same graceful shutdown as an interrupt.
	Quit func()
}

// Run shows the notification-area icon and blocks in its message loop on the
// calling OS thread until ctx is canceled or the user quits. Call it from the
// main goroutine; the Windows implementation pins the thread for the life of
// the message loop.
func Run(ctx context.Context, title string, actions Actions) error {
	return run(ctx, title, actions)
}
