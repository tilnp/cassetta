// Package version holds the build version, set at link time:
//
//	go build -ldflags "-X github.com/tilnp/cassetta/internal/version.version=v1.2.3"
package version

var version = "dev"

// String returns the build version, or "dev" for builds without one.
func String() string { return version }
