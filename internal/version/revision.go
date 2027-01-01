package version

import "runtime/debug"

// Revision is the commit the running binary was built from, as the Go
// toolchain stamped it, or "" when that is unknown (a test binary, a build
// without the git directory).
func Revision() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return revisionOf(info)
}

// revisionOf reads the vcs.revision setting of info.
// Scaffold: not read yet.
func revisionOf(*debug.BuildInfo) string { return "" }
