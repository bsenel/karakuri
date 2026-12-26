package software

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// EB-018 slice 2: with params.workdir, software.act.post_review makes the runs
// itself and only then posts. A plan cannot hand one action's result to the
// next, so a body written in the plan was written before anything had run.

// runsBase is a tiny module that needs no network. untouched has a failing
// test, so a run that tests more than the packages touched fails.
var runsBase = map[string]string{
	"go.mod":          reviewFixtureGoMod,
	"cmd/krk/main.go": reviewFixtureMain,
	"lib/lib.go":      "package lib\n\nfunc Two() int { return 2 }\n",
	"lib/lib_test.go": "package lib\n\nimport \"testing\"\n\nfunc TestTwo(t *testing.T) {\n\tif Two() != 2 {\n\t\tt.Fatal(\"not two\")\n\t}\n}\n",
	"gone/gone.go":    "package gone\n",
	"docs/notes.md":   "notes\n",
	"untouched/u.go":  "package untouched\n",
	"untouched/u_test.go": "package untouched\n\nimport \"testing\"\n\n" +
		"func TestUntouched(t *testing.T) { t.Fatal(\"not this pull request's\") }\n",
}

// runsPR is one pull request: the worktree at its head and what the forge says
// about it.
type runsPR struct {
	root, tree string
	forge      *fakeForge
	head       string
	goLog      string
}

// newRunsPR commits runsBase and then change on the branch; an empty content
// deletes the file. The forge lists change's paths as the changed files. Every
// go command run afterwards is recorded in goLog.
func newRunsPR(t *testing.T, change map[string]string) runsPR {
	t.Helper()
	isolateGit(t)
	root := t.TempDir()
	tree := filepath.Join(root, "repo")
	write := func(files map[string]string) {
		for name, content := range files {
			path := filepath.Join(tree, name)
			if content == "" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				// Drop the directory too when that was its last file.
				_ = os.Remove(filepath.Dir(path))
				continue
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				t.Fatal(err)
			}
			writeFile(t, path, content)
		}
	}
	write(runsBase)
	gitIn(t, tree, "init", "-q", "-b", "main")
	gitIn(t, tree, "add", ".")
	gitIn(t, tree, "commit", "-q", "-m", "base")
	gitIn(t, tree, "checkout", "-q", "-b", streamBranch)
	write(change)
	gitIn(t, tree, "add", "-A")
	gitIn(t, tree, "commit", "-q", "-m", "change")

	files := make([]string, 0, len(change))
	for name := range change {
		files = append(files, name)
	}
	slices.Sort(files)
	head := gitIn(t, tree, "rev-parse", "HEAD")
	pr := draftPR("body")
	pr.HeadSHA = head
	return runsPR{root: root, tree: tree, head: head, goLog: recordGo(t),
		forge: &fakeForge{prs: []versioncontrol.PRSummary{pr}, files: files}}
}

// recordGo puts a go on PATH that logs its arguments and runs the real one.
func recordGo(t *testing.T) string {
	t.Helper()
	pinGoEnv(t) // or a run's HOME asks the shim for them, and that is logged
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "go.log")
	script := "#!/bin/sh\necho \"$*\" >> '" + log + "'\nexec '" + realGo + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte(script), 0o700); err != nil { // #nosec G306 -- it has to be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func (p runsPR) goRuns(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(p.goLog)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// post asks for a review of the worktree; a body that is not empty is sent with
// the head it was written for.
func (p runsPR) post(t *testing.T, body string) environment.ActionResult {
	t.Helper()
	params := map[string]any{"branch": streamBranch, "workdir": p.tree}
	if body != "" {
		params["body"], params["head_sha"] = body, p.head
	}
	return actPostReview(t, p.forge, params)
}

func (p runsPR) posted(t *testing.T, res environment.ActionResult) string {
	t.Helper()
	if !res.Success || len(p.forge.reviews) != 1 {
		t.Fatalf("Success = %v (error %q), reviews = %d, want one posted", res.Success, res.Error, len(p.forge.reviews))
	}
	if got := p.forge.reviews[0].commitID; got != p.head {
		t.Errorf("review is on commit %q, want %q", got, p.head)
	}
	return p.forge.reviews[0].body
}

func (p runsPR) refused(t *testing.T, res environment.ActionResult) {
	t.Helper()
	if res.Success {
		t.Error("Success = true, want the action to fail")
	}
	if len(p.forge.reviews) != 0 {
		t.Errorf("posted %d review(s), want none:\n%s", len(p.forge.reviews), p.forge.reviews[0].body)
	}
}

func (p runsPR) ranNothing(t *testing.T) {
	t.Helper()
	if runs := p.goRuns(t); len(runs) != 0 {
		t.Errorf("go commands run = %q, want none", runs)
	}
}

var libChange = map[string]string{"lib/lib.go": "package lib\n\n// Two is two.\nfunc Two() int { return 2 }\n"}

var brokenLib = map[string]string{"lib/lib.go": "package lib\n\nfunc Two() int { return 3 }\n"}

const (
	libTestCmd  = "go test -count=1 ./lib"
	cleanReview = "lib/lib.go adds a comment.\n\n## What was run\n\n- see below\n\n## What was not run\n\n- a web page"
)

// The worktree has to be the pull request's head and nothing else, or the runs
// are about other code than the review is posted on.
func TestPostReviewRefusesAWorktreeThatIsNotTheHead(t *testing.T) {
	for name, spoil := range map[string]func(t *testing.T, p runsPR){
		"a commit ahead of the head": func(t *testing.T, p runsPR) {
			gitIn(t, p.tree, "commit", "-q", "--allow-empty", "-m", "ahead")
		},
		"a commit behind the head": func(t *testing.T, p runsPR) {
			gitIn(t, p.tree, "checkout", "-q", "main")
		},
		"a modified file": func(t *testing.T, p runsPR) {
			writeFile(t, filepath.Join(p.tree, "lib", "lib.go"), brokenLib["lib/lib.go"])
		},
		"an untracked file": func(t *testing.T, p runsPR) {
			writeFile(t, filepath.Join(p.tree, "lib", "extra.go"), "package lib\n")
		},
		"not a git worktree": func(t *testing.T, p runsPR) {
			if err := os.RemoveAll(filepath.Join(p.tree, ".git")); err != nil {
				t.Fatal(err)
			}
		},
	} {
		for bodyName, body := range map[string]string{"composed": "", "given": cleanReview} {
			t.Run(name+"/"+bodyName, func(t *testing.T) {
				p := newRunsPR(t, libChange)
				spoil(t, p)
				p.refused(t, p.post(t, body))
				p.ranNothing(t)
			})
		}
	}
}

// Without the changed files the action cannot know what to test, and says so.
func TestPostReviewFailsWhenTheChangedFilesCannotBeRead(t *testing.T) {
	for name, body := range map[string]string{"composed": "", "given": cleanReview} {
		t.Run(name, func(t *testing.T) {
			p := newRunsPR(t, libChange)
			p.forge.filesErr = errors.New("forge says: no files today")
			res := p.post(t, body)
			p.refused(t, res)
			if !strings.Contains(res.Error, "no files today") {
				t.Errorf("error %q does not carry the forge's reason", res.Error)
			}
			if res.Trust != environment.TrustThirdParty {
				t.Errorf("trust = %q, want third party: the error holds the forge's text", res.Trust)
			}
		})
	}
}

// The tests run on the directories of the changed .go files that still exist,
// sorted and once each.
func TestPostReviewTestsThePackagesTouched(t *testing.T) {
	p := newRunsPR(t, map[string]string{
		"lib/lib.go":      libChange["lib/lib.go"],
		"lib/lib_test.go": runsBase["lib/lib_test.go"] + "\n// more\n",
		"cmd/krk/main.go": reviewBranches["clean"],
		"gone/gone.go":    "",
		"docs/notes.md":   "more notes\n",
	})
	body := p.posted(t, p.post(t, ""))

	want := []string{"test -count=1 ./cmd/krk", "test -count=1 ./lib"}
	runs := p.goRuns(t)
	for _, cmd := range append([]string{"build ./...", "run ./cmd/krk bogus"}, want...) {
		if !slices.Contains(runs, cmd) {
			t.Errorf("go commands run = %q, want %q among them", runs, cmd)
		}
	}
	if len(runs) != 4 {
		t.Errorf("go commands run = %q, want those four only", runs)
	}
	for _, cmd := range []string{reviewBuildCmd, reviewBogusCmd, "go " + want[0], "go " + want[1]} {
		// `krk bogus` passes by exiting non-zero.
		code := "0"
		if cmd == reviewBogusCmd {
			code = "[1-9]"
		}
		if !exitedWith(body, cmd, code) {
			t.Errorf("the review does not give %q with its exit code:\n%s", cmd, body)
		}
	}
	for _, file := range p.forge.files {
		if !strings.Contains(body, file) {
			t.Errorf("the review does not list the changed file %s:\n%s", file, body)
		}
	}
}

func TestPostReviewWithNoGoPackageTouchedRunsNoTests(t *testing.T) {
	for name, change := range map[string]map[string]string{
		"no go file":           {"docs/notes.md": "more notes\n"},
		"a removed go package": {"gone/gone.go": ""},
	} {
		t.Run(name, func(t *testing.T) {
			p := newRunsPR(t, change)
			body := p.posted(t, p.post(t, ""))
			for _, run := range p.goRuns(t) {
				if strings.HasPrefix(run, "test") {
					t.Errorf("ran %q with no Go package touched", run)
				}
			}
			_, notRun, found := strings.Cut(strings.ToLower(body), "what was not run")
			if !found || !strings.Contains(notRun, "no go package") {
				t.Errorf("'What was not run' does not say no Go package was touched:\n%s", body)
			}
		})
	}
}

// A changed file's path is the pull request author's text, and it reaches a
// shell: a directory that is not plainly a relative path stops the action
// before any command runs.
func TestPostReviewRefusesAnUnsafePackageDirectory(t *testing.T) {
	const src = "package a\n"
	for _, tc := range []struct {
		name string
		// inTree is committed; listed is a file written beside the worktree and
		// added to the forge's list under that name.
		inTree string
		listed func(root string) string
	}{
		{name: "shell metacharacters", inTree: "x;touch pwned/a.go"},
		{name: "command substitution", inTree: "$(touch pwned)/a.go"},
		{name: "a space", inTree: "my pkg/a.go"},
		{name: "absolute", listed: func(root string) string { return filepath.Join(root, "outside", "a.go") }},
		{name: "parent segment", listed: func(string) string { return "../outside/a.go" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			change := map[string]string{"lib/lib.go": libChange["lib/lib.go"]}
			if tc.inTree != "" {
				change[tc.inTree] = src
			}
			p := newRunsPR(t, change)
			if tc.listed != nil {
				if err := os.MkdirAll(filepath.Join(p.root, "outside"), 0o750); err != nil {
					t.Fatal(err)
				}
				writeFile(t, filepath.Join(p.root, "outside", "a.go"), src)
				p.forge.files = append(p.forge.files, tc.listed(p.root))
			}
			p.refused(t, p.post(t, ""))
			p.ranNothing(t)
			err := filepath.WalkDir(p.root, func(path string, d fs.DirEntry, err error) error {
				if err == nil && d.Name() == "pwned" {
					t.Errorf("the path was run by a shell: %s exists", path)
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// exitedWith says whether the review gives cmd with that exit code; code is a
// regular expression.
func exitedWith(body, cmd, code string) bool {
	return regexp.MustCompile(regexp.QuoteMeta("`"+cmd+"`") + ` exited ` + code + `\b`).MatchString(body)
}

func TestPostReviewComposedReviewOfPassingRuns(t *testing.T) {
	p := newRunsPR(t, libChange)
	body := p.posted(t, p.post(t, ""))
	lower := strings.ToLower(body)

	for cmd, code := range map[string]string{reviewBuildCmd: "0", reviewBogusCmd: "[1-9]", libTestCmd: "0"} {
		if !exitedWith(body, cmd, code) {
			t.Errorf("the review does not give %q with its exit code:\n%s", cmd, body)
		}
	}
	for _, want := range []string{"what was run", "what was not run", "lib/lib.go", "runs passed", "design", "not judged"} {
		if !strings.Contains(lower, want) {
			t.Errorf("the review does not say %q:\n%s", want, body)
		}
	}
	if strings.Contains(lower, "ready to merge") {
		t.Errorf("a composed review gives no merge verdict on passing runs:\n%s", body)
	}
}

// runFailures are pull requests with one failed run each, and the command that
// failed. `krk bogus` fails by exiting 0.
var runFailures = []struct {
	name, cmd, code string
	change          map[string]string
}{
	{"a failing test", libTestCmd, "1", brokenLib},
	{"a broken build", reviewBuildCmd, "[1-9]", map[string]string{"lib/lib.go": "package lib\n\nfunc Two() int { return Frobnicate() }\n"}},
	{"an unknown command accepted", reviewBogusCmd, "0", map[string]string{"cmd/krk/main.go": reviewBranches["wrong-exit"]}},
}

func TestPostReviewComposedReviewOfAFailedRun(t *testing.T) {
	for _, tc := range runFailures {
		t.Run(tc.name, func(t *testing.T) {
			p := newRunsPR(t, tc.change)
			body := p.posted(t, p.post(t, ""))

			if !exitedWith(body, tc.cmd, tc.code) {
				t.Errorf("the review does not give %q with its exit code:\n%s", tc.cmd, body)
			}
			named := false
			for _, section := range strings.Split(body, "\n## ") {
				if strings.Contains(section, "Not ready to merge") && strings.Contains(section, tc.cmd) {
					named = true
				}
			}
			if !named {
				t.Errorf("the review does not say 'Not ready to merge' and name %q with it:\n%s", tc.cmd, body)
			}
			lower := strings.ToLower(body)
			if strings.Contains(strings.ReplaceAll(lower, "not ready to merge", ""), "ready to merge") {
				t.Errorf("the review says the change is ready to merge:\n%s", body)
			}
			if strings.Contains(lower, "runs passed") {
				t.Errorf("the review says the runs passed:\n%s", body)
			}
		})
	}
}

// givenReview is a body with both required sections after text.
func givenReview(text string) string {
	return text + "\n\n## What was run\n\n- see below\n\n## What was not run\n\n- a web page"
}

// An accepted body is posted as written, with what this call ran after it.
func TestPostReviewAppendsTheRunsToAnAcceptedBody(t *testing.T) {
	failed := "`" + libTestCmd + "` fails in lib/lib.go."
	for _, tc := range []struct {
		name, body, code string
		change           map[string]string
	}{
		{"passing runs", cleanReview, "0", libChange},
		{"passing runs, ready", givenReview("lib/lib.go is fine. Ready to merge."), "0", libChange},
		{"a failed run named", givenReview(failed), "1", brokenLib},
		{"a failed run, not ready", givenReview(failed + " Not ready to merge."), "1", brokenLib},
		{"a failed run, NOT READY", givenReview(failed + " NOT READY TO MERGE."), "1", brokenLib},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newRunsPR(t, tc.change)
			posted := p.posted(t, p.post(t, tc.body))

			appended, ok := strings.CutPrefix(posted, tc.body)
			if !ok {
				t.Fatalf("the posted review does not start with the given body:\n%s", posted)
			}
			if !exitedWith(appended, reviewBuildCmd, "0") || !exitedWith(appended, libTestCmd, tc.code) {
				t.Errorf("the runs of this call are not appended:\n%s", posted)
			}
		})
	}
}

// A given body is held to what the runs showed. The runs are made before it is
// judged.
func TestPostReviewRefusesABodyTheRunsDoNotBear(t *testing.T) {
	named := "`" + libTestCmd + "` fails in lib/lib.go."
	for _, tc := range []struct {
		name, body string
		change     map[string]string
	}{
		{"names no changed file", givenReview("Looks fine."), libChange},
		{"does not name the failed test", givenReview("lib/lib.go looks fine."), brokenLib},
		{"names another command", givenReview("`go build ./...` passes for lib/lib.go."), brokenLib},
		{"ready despite a failure", givenReview(named + " Ready to merge."), brokenLib},
		{"ready in capitals", givenReview(named + " READY TO MERGE"), brokenLib},
		{"ready after not ready", givenReview(named + " Not ready to merge.\n\nVerdict: ready to merge."), brokenLib},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newRunsPR(t, tc.change)
			p.refused(t, p.post(t, tc.body))
			runs := p.goRuns(t)
			for _, cmd := range []string{"build ./...", "test -count=1 ./lib"} {
				if !slices.Contains(runs, cmd) {
					t.Errorf("go commands run = %q, want %q before the body is judged", runs, cmd)
				}
			}
		})
	}
}
