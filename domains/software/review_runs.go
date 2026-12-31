package software

// Phase 40 step 11 and EB-018: when a review is asked for with a worktree, the
// action makes the runs itself and only then posts, so what the review says ran
// is what ran and the output it quotes is the output it got.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/bsenel/karakuri/internal/core/environment"
)

const (
	reviewBuild     = "go build ./..."
	reviewChangedCh = "go run ./cmd/krk bogus"
	reviewTest      = "go test -count=1"
	reviewOutputMax = 1500

	reviewTimeout = 300 * time.Second
)

// reviewTestTimeout bounds the tests of one package; a variable so that a test can
// shorten it.
var reviewTestTimeout = 540 * time.Second

// reviewTotalTimeout bounds the build and all test runs of one review together.
// The gateway gives a call up after 3600 s by default, and the review would be
// lost with it; a variable so that a test can shorten it.
var reviewTotalTimeout = 40 * time.Minute

var (
	reviewDirChars = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
	reviewReady    = regexp.MustCompile(`(?i)(not\s+)?ready\s+to\s+merge`)
)

type reviewRunResult struct {
	cmd      string
	exitCode int
	// timedOut is a run that did not finish, notStarted one of those that the
	// total limit left no time to start.
	timedOut   bool
	notStarted bool
	failed     bool
	// mustRefuse is the run that passes by exiting non-zero.
	mustRefuse bool
	output     string
}

// checkReviewWorktree requires workdir to be the root of a worktree holding
// head and nothing else; otherwise the runs would be about other code than the
// review is posted on.
func checkReviewWorktree(ctx context.Context, workdir, head string) error {
	prefix, err := gitOutput(ctx, workdir, nil, "rev-parse", "--show-prefix")
	if err != nil {
		return err
	}
	if prefix != "" {
		return errors.New("it is a subdirectory, not the root of the worktree")
	}
	at, err := gitOutput(ctx, workdir, nil, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if at != head {
		return fmt.Errorf("its HEAD is %s and the pull request's head is %s", at, head)
	}
	status, err := gitOutput(ctx, workdir, nil, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return err
	}
	if status != "" {
		return errors.New("it has modified or untracked files")
	}
	return nil
}

// reviewTestCmd tests dir, one of reviewTestDirs, from the directory of its
// nearest go.mod: from the root, go refuses a package of a nested module. The
// go.mod is looked for inside workdir only, never above it.
func reviewTestCmd(workdir, dir string) string {
	clean := path.Clean(dir)
	for module := clean; module != "."; module = path.Dir(module) {
		if _, err := os.Stat(filepath.Join(workdir, module, "go.mod")); err != nil {
			continue
		}
		rel := "."
		if clean != module {
			rel = "./" + strings.TrimPrefix(clean, module+"/")
		}
		return "cd ./" + module + " && " + reviewTest + " " + rel
	}
	return reviewTest + " " + dir
}

// reviewTestDirs is the directories of the changed .go files that still hold Go
// files in workdir, sorted and once each. The paths are the pull request
// author's text and reach a shell, so one that is not plainly a relative path
// is an error.
func reviewTestDirs(workdir string, files []string) ([]string, error) {
	var dirs []string
	for _, file := range files {
		if !strings.HasSuffix(file, ".go") {
			continue
		}
		dir := path.Dir(file)
		if !reviewDirChars.MatchString(dir) || path.IsAbs(file) || slices.Contains(strings.Split(file, "/"), "..") {
			return nil, fmt.Errorf("changed file %q is in a directory that cannot be passed to a shell", file)
		}
		found, err := filepath.Glob(filepath.Join(workdir, dir, "*.go"))
		if err != nil {
			return nil, fmt.Errorf("list %q: %w", dir, err)
		}
		if len(found) == 0 {
			continue
		}
		if dir != "." {
			dir = "./" + dir
		}
		dirs = append(dirs, dir)
	}
	slices.Sort(dirs)
	return slices.Compact(dirs), nil
}

func runReviewCommand(ctx context.Context, workdir, cmd string, timeout time.Duration) (reviewRunResult, error) {
	res, err := newShellEnv("review-shell", workdir, 0).Act(ctx, environment.Action{
		CapabilityID: "software.act.shell_exec",
		Params:       map[string]any{"cmd": cmd, "workdir": workdir, "timeout_sec": int(timeout / time.Second)},
	})
	if err != nil {
		return reviewRunResult{}, fmt.Errorf("run %q: %w", cmd, err)
	}
	// A command that was rejected or never started has no exit code, and must
	// not read as one that exited 0.
	code, ran := res.StateDelta["exit_code"].(int)
	if !ran {
		return reviewRunResult{}, fmt.Errorf("run %q: %s", cmd, res.Error)
	}
	timedOut, _ := res.StateDelta["timed_out"].(bool)
	out, _ := res.StateDelta["stdout"].(string)
	errOut, _ := res.StateDelta["stderr"].(string)
	out = strings.TrimSpace(out + errOut)
	if len(out) > reviewOutputMax {
		out = out[:reviewOutputMax] + "\n..."
	}
	return reviewRunResult{cmd: cmd, exitCode: code, timedOut: timedOut, failed: !timedOut && code != 0, output: out}, nil
}

// runReviewCommandBy gives cmd the smaller of its own limit and what remains
// until deadline. The shell takes whole seconds and reads none as its default,
// so under a second left is nothing left.
func runReviewCommandBy(ctx context.Context, deadline time.Time, workdir, cmd string, limit time.Duration) (reviewRunResult, error) {
	limit = min(limit, time.Until(deadline))
	if limit < time.Second {
		return reviewRunResult{cmd: cmd, timedOut: true, notStarted: true}, nil
	}
	return runReviewCommand(ctx, workdir, cmd, limit)
}

func (r reviewRunResult) outcome() string {
	if r.notStarted {
		return "did not finish: it was not started, the total limit of the review's runs was spent"
	}
	if r.timedOut {
		return fmt.Sprintf("did not finish: it timed out (exit %d)", r.exitCode)
	}
	if r.mustRefuse && r.failed {
		return fmt.Sprintf("exited %d, but an unknown command has to be refused", r.exitCode)
	}
	if r.mustRefuse {
		return fmt.Sprintf("exited %d, as it has to: it checks that an unknown command is refused", r.exitCode)
	}
	return fmt.Sprintf("exited %d", r.exitCode)
}

// result is what the run says of the change, which the exit code alone does not
// for a run that has to be refused.
func (r reviewRunResult) result() string {
	switch {
	case r.timedOut:
		return "did not finish"
	case r.failed:
		return "failed"
	}
	return "passed"
}

func (r reviewRunResult) section() string {
	if r.notStarted {
		return fmt.Sprintf("- `%s` %s\n", r.cmd, r.outcome())
	}
	return fmt.Sprintf("- `%s` %s\n\n```\n%s\n```\n", r.cmd, r.outcome(), r.output)
}

// runReview builds the branch in workdir, runs one krk command that must be
// refused (an unknown command has to exit non-zero) when the branch builds and
// has one, and tests each of dirs on its own limit, so that one that does not
// finish hides the result of no other. All of them share reviewTotalTimeout.
func runReview(ctx context.Context, workdir string, dirs []string) ([]reviewRunResult, error) {
	deadline := time.Now().Add(reviewTotalTimeout)
	build, err := runReviewCommandBy(ctx, deadline, workdir, reviewBuild, reviewTimeout)
	if err != nil {
		return nil, err
	}
	runs := []reviewRunResult{build}
	if info, statErr := os.Stat(filepath.Join(workdir, "cmd", "krk")); !build.failed && !build.timedOut && statErr == nil && info.IsDir() {
		bogus, err := runReviewCommandBy(ctx, deadline, workdir, reviewChangedCh, reviewTimeout)
		if err != nil {
			return nil, err
		}
		bogus.mustRefuse = true
		bogus.failed = !bogus.timedOut && bogus.exitCode == 0
		runs = append(runs, bogus)
	}
	for _, dir := range dirs {
		test, err := runReviewCommandBy(ctx, deadline, workdir, reviewTestCmd(workdir, dir), reviewTestTimeout)
		if err != nil {
			return nil, err
		}
		runs = append(runs, test)
	}
	return runs, nil
}

// composeReviewBody is the review of a call that was given no body. It reports
// the runs and never says the change is ready to merge, since nothing here
// judged it, and a run that did not finish is neither a pass nor a failure. It
// says what it did not run, since the rest is not verifiable here.
func composeReviewBody(runs []reviewRunResult, files []string, tested bool) string {
	var changed, ran, problems, unfinished strings.Builder
	for _, f := range files {
		changed.WriteString("- `" + f + "`\n")
	}
	for _, r := range runs {
		ran.WriteString(r.section())
		if r.timedOut {
			fmt.Fprintf(&unfinished, "- `%s` did not finish, so there is no verdict on what it checks\n", r.cmd)
		}
		if r.failed {
			fmt.Fprintf(&problems, "- Not ready to merge: `%s` failed, it %s\n", r.cmd, r.outcome())
		}
	}

	notRan := []string{"lint and any binary other than the unknown-command check", "behaviour against a system that is not installed here", "how a web page looks"}
	if tested {
		notRan = append(notRan, "tests outside the directories of the changed .go files")
	} else {
		notRan = append(notRan, "tests, since no Go package was touched")
	}
	if runs[0].failed {
		notRan = append(notRan, "the binaries, since the build failed")
	} else if runs[0].timedOut {
		notRan = append(notRan, "the binaries, since the build did not finish")
	}

	var b strings.Builder
	b.WriteString("## Changed files\n\n" + changed.String())
	b.WriteString("\n## What was run\n\n" + ran.String())
	b.WriteString("\n## What was not run\n\n")
	for _, n := range notRan {
		b.WriteString("- " + n + "\n")
	}
	switch {
	case problems.Len() > 0:
		b.WriteString("\n## Findings\n\n" + problems.String() + unfinished.String())
	case unfinished.Len() > 0:
		b.WriteString("\n## Verdict\n\n" + unfinished.String())
	default:
		b.WriteString("\n## Verdict\n\nThe runs passed. The design of the change was not judged.\n")
	}
	return b.String()
}

// appendReviewRuns holds a given body to what the runs showed, and returns it
// with the runs after it. A run that did not finish has to be named, and rules
// out 'Ready to merge' unless ciPassed: the forge's checks at the head then
// answer what a slow host could not.
func appendReviewRuns(body string, runs []reviewRunResult, files []string, ciPassed bool) (string, error) {
	if !slices.ContainsFunc(files, func(f string) bool { return strings.Contains(body, f) }) {
		return "", errors.New("the review names none of the changed files")
	}
	var ran strings.Builder
	blocked, excused := false, false
	for _, r := range runs {
		ran.WriteString(r.section())
		if !r.failed && !r.timedOut {
			continue
		}
		if r.failed || !ciPassed {
			blocked = true
		} else {
			excused = true
		}
		if !namesRun(body, r.cmd, runs) {
			return "", fmt.Errorf("the review leaves out `%s`: it %s", r.cmd, r.outcome())
		}
	}
	for _, verdict := range reviewReady.FindAllStringSubmatch(body, -1) {
		if blocked && verdict[1] == "" {
			return "", errors.New("the review says 'Ready to merge' and a run failed or did not finish")
		}
	}
	if excused {
		ran.WriteString("\nThe forge's checks at this head passed, so a run that did not finish does not count against the change.\n")
	}
	return body + "\n\n## Runs made before posting\n\n" + ran.String(), nil
}

// namesRun says whether body names cmd. The command of one package can be part
// of another's, as ./lib is of ./lib/sub, so naming only the longer one does
// not count.
func namesRun(body, cmd string, runs []reviewRunResult) bool {
	for _, r := range runs {
		if r.cmd != cmd && strings.Contains(r.cmd, cmd) {
			body = strings.ReplaceAll(body, r.cmd, "")
		}
	}
	return strings.Contains(body, cmd)
}
