// Command releasenotes turns commit subjects, one per line on stdin, into
// Markdown release notes on stdout (Phase 47 step 6).
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

// headerPattern models prTitlePattern in domains/software/pr_title.go; it is
// kept here so the release tooling exports nothing new from that package.
var headerPattern = regexp.MustCompile(`^([A-Za-z]+)(?:\(([^()]*)\))?(!?): (.*)$`)

// headings are the sections printed for a type, in print order; every other
// type, and a subject that is no Conventional Commits header, goes under
// otherHeading.
var headings = []struct{ title, kind string }{
	{"Features", "feat"},
	{"Fixes", "fix"},
	{"Performance", "perf"},
}

const (
	breakingHeading = "Breaking changes"
	otherHeading    = "Other changes"
)

// entry renders one change as a Markdown list item.
func entry(scope, summary string) string {
	if scope == "" {
		return "- " + summary
	}
	return "- **" + scope + ":** " + summary
}

// render returns the Markdown release notes for version.
func render(version, previous string, subjects []string) string {
	var breaking []string
	groups := map[string][]string{}
	for _, subject := range subjects {
		subject = strings.TrimSpace(subject)
		if subject == "" {
			continue
		}
		m := headerPattern.FindStringSubmatch(subject)
		if m == nil {
			groups[otherHeading] = append(groups[otherHeading], "- "+subject)
			continue
		}
		line := entry(m[2], m[4])
		heading := otherHeading
		for _, h := range headings {
			if strings.ToLower(m[1]) == h.kind {
				heading = h.title
			}
		}
		groups[heading] = append(groups[heading], line)
		if m[3] == "!" {
			breaking = append(breaking, line)
		}
	}

	var b strings.Builder
	title := "# karakuri " + version
	if strings.Contains(version, "-") {
		title += " (pre-release)"
	}
	b.WriteString(title + "\n\n")
	if previous == "" {
		b.WriteString("First release.\n\n")
	} else {
		b.WriteString("Changes since " + previous + ".\n\n")
	}
	section := func(heading string, lines []string) {
		if len(lines) == 0 {
			return
		}
		b.WriteString("## " + heading + "\n\n" + strings.Join(lines, "\n") + "\n\n")
	}
	section(breakingHeading, breaking)
	for _, h := range headings {
		section(h.title, groups[h.title])
	}
	section(otherHeading, groups[otherHeading])
	return strings.TrimRight(b.String(), "\n") + "\n"
}

// run is main's logic: it returns the process exit code.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("releasenotes", flag.ContinueOnError)
	fs.SetOutput(stderr)
	version := fs.String("version", "", "the version these notes are for (required)")
	previous := fs.String("previous", "", "the previous version; empty for the first release")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *version == "" {
		fmt.Fprintln(stderr, "releasenotes: -version is required")
		return 2
	}
	var subjects []string
	sc := bufio.NewScanner(stdin)
	for sc.Scan() {
		subjects = append(subjects, sc.Text())
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintln(stderr, "releasenotes: reading subjects:", err)
		return 1
	}
	fmt.Fprint(stdout, render(*version, *previous, subjects))
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
