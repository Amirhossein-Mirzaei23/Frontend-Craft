// Package version carries the build identity of the binary.
//
// The values are overridden at link time by the release build:
//
//	-ldflags "-X github.com/amirtlbyn/frontend-craft/internal/version.Version=0.1.0"
//
// A binary built without them reports "dev", and the doctor reports that as a
// mismatch against the manifest version rather than quietly passing.
package version

// Build identity. Overridden by -ldflags at build time.
var (
	// Version is the semantic version of the binary.
	Version = "dev"
	// Commit is the git commit the binary was built from.
	Commit = "none"
	// Date is the build timestamp.
	Date = "unknown"
)

// String renders the full build identity on one line.
func String() string {
	return Version + " (" + Commit + ", " + Date + ")"
}
