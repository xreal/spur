// Package release names the build both binaries come from.
package release

// Version is set at build time:
//
//	go build -ldflags "-X app/pkg/release.Version=1.2.3"
var Version = "dev"
