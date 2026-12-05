// Package decoupling is the test of the decoupling of Phase 39 step 8
// (docs/roadmap.md, ADR 028): the orchestrator's packages import no pack
// package and name no software-domain noun outside test files.
//
// There is deliberately no allow-list. A hit is removed by moving or renaming
// what it found, not by teaching this search to skip it.
package decoupling

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

const packImportPrefix = "github.com/bsenel/karakuri/domains/"

var orchestratorDirs = []string{"cmd", "internal/api", "internal/feature", "internal/core"}

// The order nouns are reported in for one line.
var nouns = []string{"worktree", "branch", "repository", "pull request"}

var nounOfWord = map[string]string{
	"worktree": "worktree", "worktrees": "worktree",
	"branch": "branch", "branches": "branch", "branched": "branch", "branching": "branch",
	"repo": "repository", "repos": "repository", "repository": "repository", "repositories": "repository",
	"pullrequest": "pull request", "pullrequests": "pull request",
}

type sourceFile struct {
	path string // relative to the repository root, slash separated
	full string
}

func TestOrchestratorImportsNoPackPackage(t *testing.T) {
	var hits []string
	fset := token.NewFileSet()
	for _, f := range orchestratorFiles(t) {
		parsed, err := parser.ParseFile(fset, f.full, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", f.path, err)
		}
		for _, spec := range parsed.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatalf("%s: import %s: %v", f.path, spec.Path.Value, err)
			}
			if strings.HasPrefix(imported, packImportPrefix) {
				hits = append(hits, fmt.Sprintf("%s:%d: %s", f.path, fset.Position(spec.Pos()).Line, imported))
			}
		}
	}
	if len(hits) > 0 {
		t.Errorf("%d imports of a pack package in the orchestrator:\n%s", len(hits), strings.Join(hits, "\n"))
	}
}

func TestOrchestratorNamesNoSoftwareNounOutsideTests(t *testing.T) {
	var hits []string
	byDir, byNoun := map[string]int{}, map[string]int{}
	for _, f := range orchestratorFiles(t) {
		data, err := os.ReadFile(f.full)
		if err != nil {
			t.Fatalf("read %s: %v", f.path, err)
		}
		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			next := ""
			if i+1 < len(lines) {
				next = lines[i+1]
			}
			for _, noun := range nounsOn(line, next) {
				hits = append(hits, fmt.Sprintf("%s:%d: %s: %s", f.path, i+1, noun, strings.TrimSpace(line)))
				byNoun[noun]++
				for _, dir := range orchestratorDirs {
					if strings.HasPrefix(f.path, dir+"/") {
						byDir[dir]++
					}
				}
			}
		}
	}
	if len(hits) > 0 {
		t.Errorf("%d software-domain nouns in the orchestrator (by directory: %v; by noun: %v):\n%s",
			len(hits), byDir, byNoun, strings.Join(hits, "\n"))
	}
}

// The search is only worth its empty result if it sees the forms a noun takes.
func TestNounsAreFoundInProseAndIdentifiers(t *testing.T) {
	cases := []struct {
		line, next string
		want       []string
	}{
		{line: "// the Worktree is removed", want: []string{"worktree"}},
		{line: "mgr git.WorktreeManager", want: []string{"worktree"}},
		{line: "BaseBranch string `json:\"base_branch\"`", want: []string{"branch"}},
		{line: "// both branches of the switch", want: []string{"branch"}},
		{line: "RepoURL, repositories := x, y", want: []string{"repository"}},
		{line: "// opens a Pull Request", want: []string{"pull request"}},
		{line: "kind := \"pull_request\"", want: []string{"pull request"}},
		{line: "func OpenPullRequests()", want: []string{"pull request"}},
		{line: "PRNumber int", want: []string{"pull request"}},
		{line: "openPRs := 0", want: []string{"pull request"}},
		{line: "// waits for the pull", next: "\t// request to merge", want: []string{"pull request"}},
		{line: "worktree, branch", want: []string{"worktree", "branch"}},
		{line: "report := reprocess(pr, Prepare, PROPOSE)"},
		{line: "// pull the next request"},
	}
	for _, c := range cases {
		if got := nounsOn(c.line, c.next); !slices.Equal(got, c.want) {
			t.Errorf("nounsOn(%q, %q) = %v, want %v", c.line, c.next, got, c.want)
		}
	}
}

// nounsOn names each noun found on line, once. next is the following line, so
// that "pull request" wrapped across two lines is still found.
func nounsOn(line, next string) []string {
	found := map[string]bool{}
	words := splitWords(line)
	following := splitWords(next)
	for i, w := range words {
		lower := strings.ToLower(w)
		if noun, ok := nounOfWord[lower]; ok {
			found[noun] = true
		}
		// "PR" only in capitals: a lower-case "pr" is any short variable name.
		if w == "PR" || w == "PRs" {
			found["pull request"] = true
		}
		if lower != "pull" {
			continue
		}
		after := ""
		if i+1 < len(words) {
			after = words[i+1]
		} else if len(following) > 0 {
			after = following[0]
		}
		if after = strings.ToLower(after); after == "request" || after == "requests" {
			found["pull request"] = true
		}
	}
	var out []string
	for _, noun := range nouns {
		if found[noun] {
			out = append(out, noun)
		}
	}
	return out
}

// splitWords breaks text into words, splitting identifiers at underscores,
// digits and changes of case: "BaseBranch" is Base, Branch and "PRNumber" is
// PR, Number. A plural initialism ("PRs") stays one word.
func splitWords(text string) []string {
	var out []string
	for _, run := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) }) {
		r := []rune(run)
		start := 0
		for i := 1; i < len(r); i++ {
			if !unicode.IsUpper(r[i]) {
				continue
			}
			lowerToUpper := !unicode.IsUpper(r[i-1])
			endOfInitialism := unicode.IsUpper(r[i-1]) && i+1 < len(r) && unicode.IsLower(r[i+1]) &&
				(r[i+1] != 's' || (i+2 != len(r) && !unicode.IsUpper(r[i+2])))
			if lowerToUpper || endOfInitialism {
				out = append(out, string(r[start:i]))
				start = i
			}
		}
		out = append(out, string(r[start:]))
	}
	return out
}

// orchestratorFiles returns every non-test Go file of the orchestrator, sorted
// by path.
func orchestratorFiles(t *testing.T) []sourceFile {
	t.Helper()
	root := repositoryRoot(t)
	var files []sourceFile
	for _, dir := range orchestratorDirs {
		before := len(files)
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			files = append(files, sourceFile{path: filepath.ToSlash(rel), full: path})
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
		// A directory that moved must not turn the search green by being empty.
		if len(files) == before {
			t.Fatalf("no Go files under %s", dir)
		}
	}
	slices.SortFunc(files, func(a, b sourceFile) int { return strings.Compare(a.path, b.path) })
	return files
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("working directory: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the working directory")
		}
		dir = parent
	}
}
