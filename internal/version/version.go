// Package version holds the build version of Sparck. The release workflow
// overrides Version at link time:
//
//	go build -ldflags "-X github.com/dduyn/sparck/internal/version.Version=v1.0.0"
package version

// Version is the release tag of the binary, or "dev" for a local build.
var Version = "dev"
