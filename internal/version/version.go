// Package version holds the build-time version string, set via
// -ldflags "-X github.com/jsxcultivator/ferry/internal/version.Version=1.2.3".
package version

// Version is the ferry release version. Overridden at build time.
var Version = "dev"
