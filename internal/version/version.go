// Package version describes the running build. Values are set at build time with
// -ldflags "-X yrm_transfer/internal/version.Version=… -X …Commit=…".
package version

var (
	Version = "dev" // latest release tag, e.g. v1.0.0
	Commit  = ""    // short git commit
)

// Short is a one-line label such as "v1.0.0 (0977717)".
func Short() string {
	if Commit == "" {
		return Version
	}
	return Version + " (" + Commit + ")"
}
