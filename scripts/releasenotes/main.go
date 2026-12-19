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

// section is one heading of the notes with its bullets in input order.
type section struct {
	heading string
	items   []string
}

// line formats one commit as a Markdown bullet, keeping its scope.
func line(scope, summary string) string {
	if scope != "" {
		return fmt.Sprintf("- **%s:** %s", scope, summary)
	}
	return "- " + summary
}

// render returns the Markdown release notes for version.
func render(version, previous string, subjects []string) string {
	breaking := &section{heading: "Breaking changes"}
	features := &section{heading: "Features"}
	fixes := &section{heading: "Fixes"}
	perf := &section{heading: "Performance"}
	other := &section{heading: "Other changes"}

	for _, subject := range subjects {
		subject = strings.TrimSpace(subject)
		if subject == "" {
			continue
		}
		m := headerPattern.FindStringSubmatch(subject)
		if m == nil {
			other.items = append(other.items, line("", subject))
			continue
		}
		scope, bang, summary := m[2], m[3] == "!", m[4]
		entry := line(scope, summary)
		if bang {
			breaking.items = append(breaking.items, entry)
		}
		switch strings.ToLower(m[1]) {
		case "feat":
			features.items = append(features.items, entry)
		case "fix":
			fixes.items = append(fixes.items, entry)
		case "perf":
			perf.items = append(perf.items, entry)
		default:
			other.items = append(other.items, line("", subject))
		}
	}

	var b strings.Builder
	title := "# " + version
	if strings.Contains(version, "-") {
		title += " (pre-release)"
	}
	b.WriteString(title + "\n\n")
	if previous == "" {
		b.WriteString("First release.\n\n")
	} else {
		fmt.Fprintf(&b, "Changes since %s.\n\n", previous)
	}
	for _, s := range []*section{breaking, features, fixes, perf, other} {
		if len(s.items) == 0 {
			continue
		}
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", s.heading, strings.Join(s.items, "\n"))
	}
	return b.String()
}

// run is main's logic: it returns the process exit code.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("releasenotes", flag.ContinueOnError)
	fs.SetOutput(stderr)
	version := fs.String("version", "", "version being released (required)")
	previous := fs.String("previous", "", "previous version; empty for the first release")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *version == "" {
		fmt.Fprintln(stderr, "releasenotes: -version is required")
		return 2
	}
	var subjects []string
	sc := bufio.NewScanner(stdin)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		subjects = append(subjects, sc.Text())
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintf(stderr, "releasenotes: read stdin: %v\n", err)
		return 1
	}
	fmt.Fprint(stdout, render(*version, *previous, subjects))
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
