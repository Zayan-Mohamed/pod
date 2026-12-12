// Package version holds build information, set at link time:
//
//	go build -ldflags "-X github.com/Zayan-Mohamed/pod/internal/version.Commit=$(git rev-parse --short HEAD)"
package version

var (
	Version = "0.1.1"
	Commit  = "unknown"
	Date    = "unknown"
)
