package main

import (
	"bytes"
	"strings"
	"testing"
)

func indexOf(t *testing.T, notes, needle string) int {
	t.Helper()
	i := strings.Index(notes, needle)
	if i < 0 {
		t.Fatalf("notes lack %q:\n%s", needle, notes)
	}
	return i
}

func TestRenderHeadingOrder(t *testing.T) {
	notes := render("v1.2.0", "v1.1.0", []string{
		"chore: tidy",
		"perf(storage): batch writes",
		"fix(api): reject empty id",
		"feat(mcp): send progress",
	})
	order := []string{"Features", "Fixes", "Performance", "Other changes"}
	last := -1
	for _, h := range order {
		i := indexOf(t, notes, h)
		if i <= last {
			t.Errorf("heading %q is out of order:\n%s", h, notes)
		}
		last = i
	}
}

func TestRenderOtherTypesShareOneHeading(t *testing.T) {
	subjects := []string{
		"docs: alpha", "refactor: bravo", "test: charlie", "build: delta",
		"ci: echo", "chore: foxtrot", "wibble: golf",
	}
	notes := render("v1.2.0", "v1.1.0", subjects)
	if n := strings.Count(notes, "Other changes"); n != 1 {
		t.Errorf("Other changes appears %d times, want 1:\n%s", n, notes)
	}
	for _, word := range []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf"} {
		indexOf(t, notes, word)
	}
	for _, h := range []string{"Features", "Fixes", "Performance"} {
		if strings.Contains(notes, h) {
			t.Errorf("empty heading %q printed:\n%s", h, notes)
		}
	}
}

func TestRenderBreakingChange(t *testing.T) {
	notes := render("v2.0.0", "v1.0.0", []string{
		"feat: add thing",
		"feat(api)!: lock down anonymous access",
	})
	b := indexOf(t, notes, "Breaking changes")
	if f := indexOf(t, notes, "Features"); b > f {
		t.Errorf("Breaking changes must come first:\n%s", notes)
	}
	if n := strings.Count(notes, "lock down anonymous access"); n != 2 {
		t.Errorf("breaking change listed %d times, want 2 (breaking and its type):\n%s", n, notes)
	}
}

func TestRenderNoBreakingSectionWithoutBreaking(t *testing.T) {
	notes := render("v1.0.1", "v1.0.0", []string{"fix: a"})
	if strings.Contains(notes, "Breaking changes") {
		t.Errorf("empty Breaking changes printed:\n%s", notes)
	}
}

func TestRenderNonConventionalSubjectIsKept(t *testing.T) {
	notes := render("v1.0.1", "v1.0.0", []string{"Merge origin/main into x"})
	o := indexOf(t, notes, "Other changes")
	if m := indexOf(t, notes, "Merge origin/main into x"); m < o {
		t.Errorf("subject listed before Other changes:\n%s", notes)
	}
}

func TestRenderKeepsInputOrderWithinHeading(t *testing.T) {
	notes := render("v1.1.0", "v1.0.0", []string{"fix: zebra", "fix: apple", "fix: mango"})
	z, a, m := indexOf(t, notes, "zebra"), indexOf(t, notes, "apple"), indexOf(t, notes, "mango")
	if !(z < a && a < m) {
		t.Errorf("input order lost:\n%s", notes)
	}
}

func TestRenderKeepsScopeAndPullRequestNumber(t *testing.T) {
	notes := render("v1.1.0", "v1.0.0", []string{"feat(mcp): send progress (#123)"})
	for _, want := range []string{"**mcp:**", "send progress", "(#123)"} {
		indexOf(t, notes, want)
	}
}

func TestRenderTitleCarriesVersion(t *testing.T) {
	tests := []struct {
		version string
		pre     bool
	}{
		{"v1.2.0", false},
		{"v0.1.0-alpha.1", true},
	}
	for _, tt := range tests {
		t.Run(tt.version, func(t *testing.T) {
			notes := render(tt.version, "", []string{"feat: a"})
			title := strings.SplitN(strings.TrimLeft(notes, "\n"), "\n", 2)[0]
			if !strings.Contains(title, tt.version) {
				t.Errorf("title %q lacks the version", title)
			}
			if got := strings.Contains(title, "pre-release"); got != tt.pre {
				t.Errorf("title %q: pre-release = %v, want %v", title, got, tt.pre)
			}
		})
	}
}

func TestRenderFirstRelease(t *testing.T) {
	first := render("v0.1.0", "", []string{"feat: a"})
	if !strings.Contains(strings.ToLower(first), "first release") {
		t.Errorf("empty previous must say first release:\n%s", first)
	}
	later := render("v0.2.0", "v0.1.0", []string{"feat: a"})
	if strings.Contains(strings.ToLower(later), "first release") {
		t.Errorf("later release says first release:\n%s", later)
	}
	indexOf(t, later, "v0.1.0")
}

func TestRunRendersStdin(t *testing.T) {
	var out, errw bytes.Buffer
	in := strings.NewReader("feat(mcp): send progress (#1)\n\nfix: a\n")
	if code := run([]string{"-version", "v1.0.0", "-previous", "v0.9.0"}, in, &out, &errw); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errw.String())
	}
	notes := out.String()
	for _, want := range []string{"v1.0.0", "Features", "Fixes", "send progress"} {
		indexOf(t, notes, want)
	}
	if strings.Contains(notes, "Other changes") {
		t.Errorf("blank stdin line became a change:\n%s", notes)
	}
}

func TestRunRequiresVersion(t *testing.T) {
	var out, errw bytes.Buffer
	code := run(nil, strings.NewReader("feat: a\n"), &out, &errw)
	if code == 0 {
		t.Error("exit 0 without -version")
	}
	if !strings.Contains(errw.String(), "version") {
		t.Errorf("stderr %q does not name the missing flag", errw.String())
	}
	if out.Len() != 0 {
		t.Errorf("stdout not empty: %q", out.String())
	}
}
