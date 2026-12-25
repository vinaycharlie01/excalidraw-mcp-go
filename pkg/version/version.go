// Package version holds build metadata injected via -ldflags.
package version

var (
	// Version is the release version.
	Version = "dev"
	// Commit is the commit hash.
	Commit = "none"
	// BuildDate is the build date.
	BuildDate = "unknown"
)
