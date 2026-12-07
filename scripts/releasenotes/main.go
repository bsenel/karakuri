// Command releasenotes turns commit subjects, one per line on stdin, into
// Markdown release notes on stdout (Phase 47 step 6).
package main

import (
	"io"
	"os"
	"regexp"
)

// headerPattern models prTitlePattern in domains/software/pr_title.go; it is
// kept here so the release tooling exports nothing new from that package.
var headerPattern = regexp.MustCompile(`^([A-Za-z]+)(?:\(([^()]*)\))?(!?): (.*)$`)

var _ = headerPattern

// render returns the Markdown release notes for version.
func render(version, previous string, subjects []string) string {
	return ""
}

// run is main's logic: it returns the process exit code.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
