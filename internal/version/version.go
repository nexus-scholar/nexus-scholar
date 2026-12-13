// Package version carries the build's release identity. The values are set at
// build time with -ldflags "-X app/internal/version.Version=..." and default to
// development markers for go run and tests.
package version

var (
	Version = "dev"
	Commit  = "unknown"
	BuiltAt = "unknown"
)
