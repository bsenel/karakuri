// Package version holds the one string every Karakuri binary reports as its build.
package version

// Version is "dev" for a build that was not stamped. The Makefile, the Dockerfile
// and the release workflow set it with
// -ldflags "-X github.com/bsenel/karakuri/internal/version.Version=<git describe>".
var Version = "dev"
