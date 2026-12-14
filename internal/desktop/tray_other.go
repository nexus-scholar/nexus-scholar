//go:build !windows

package desktop

import "context"

// run has no tray outside Windows; the caller keeps its console-blocking path.
func run(context.Context, string, Actions) error { return ErrUnavailable }
