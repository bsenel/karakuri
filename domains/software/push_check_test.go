package software

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/platform/tools/cliagent"
)

// Phase 45 step 5: the repository's own check runs before a delegated push.
// With a push_check declared on the cli_agents instance, the CLI may edit and
// commit but not push (step 2); after it exits, Karakuri runs the check in the
// worktree and pushes HEAD to refs/heads/<params.branch> only on exit 0
// (step 3), and the result records the command, exit code and duration
// (step 4). These tests are written red, ahead of steps 2 to 4.

const pushCheckDenyEntry = "Bash(git push:*)"

// pushCheckCLI is a wired coding agent that records the input it is given and
// then runs the test's function in the worktree.
type pushCheckCLI struct {
	t     *testing.T
	run   func(t *testing.T, worktree string)
	calls []cliagent.DelegateInput
}

func (*pushCheckCLI) Name() string { return "pushcheck" }
func (*pushCheckCLI) Active() bool { return true }
func (c *pushCheckCLI) Delegate(_ context.Context, in cliagent.DelegateInput) (cliagent.DelegateOutput, error) {
	c.calls = append(c.calls, in)
	if c.run != nil {
		withEnv(in.WorktreePath, in.Env, func() { c.run(c.t, in.WorktreePath) })
	}
	return cliagent.DelegateOutput{Summary: "ran", RawOutput: "ran"}, nil
}

func (*pushCheckCLI) Stream(context.Context, cliagent.DelegateInput) (<-chan cliagent.DelegateChunk, error) {
	ch := make(chan cliagent.DelegateChunk)
	close(ch)
	return ch, nil
}

func actPushCheck(t *testing.T, f salvageFixture, check pushCheck, run func(t *testing.T, wt string)) (environment.ActionResult, *pushCheckCLI) {
	t.Helper()
	cli := &pushCheckCLI{t: t, run: run}
	env := &cliEnv{id: "software.env.cli_agent", cli: cli, pushCheck: check}
	res, err := env.Act(context.Background(), salvageAction(f.worktree))
	if err != nil {
		t.Fatalf("act returned an error instead of a result: %v", err)
	}
	return res, cli
}

func TestCliEnvPushCheck_Passes(t *testing.T) {
	f := newSalvageFixture(t)
	var sha string
	res, cli := actPushCheck(t, f, pushCheck{Cmd: "true"}, func(t *testing.T, wt string) {
		sha = commitIn(t, wt, "checked.txt") // commits, does not push
	})

	if len(cli.calls) != 1 {
		t.Fatalf("adapter calls = %d, want 1", len(cli.calls))
	}
	if !res.Success {
		t.Fatalf("a passing check failed the action: %q (delta %v)", res.Error, res.StateDelta)
	}
	if got := f.originRefs(t)[salvageItemBranch]; got != sha {
		t.Errorf("origin %s = %q, want the committed %s pushed by Karakuri", salvageItemBranch, got, sha)
	}
	if res.BoundsViolation != nil {
		t.Errorf("BoundsViolation = %+v, want none for Karakuri's own push to the declared branch", res.BoundsViolation)
	}
	if got := res.StateDelta["push_check_cmd"]; got != "true" {
		t.Errorf("push_check_cmd = %v, want %q (delta %v)", got, "true", res.StateDelta)
	}
	if got := res.StateDelta["push_check_exit_code"]; got != 0 {
		t.Errorf("push_check_exit_code = %v (%T), want int 0", got, got)
	}
	if got, ok := res.StateDelta["push_check_duration_ms"].(int64); !ok || got < 0 {
		t.Errorf("push_check_duration_ms = %v (%T), want a non-negative int64", res.StateDelta["push_check_duration_ms"], res.StateDelta["push_check_duration_ms"])
	}
}

func TestCliEnvPushCheck_Fails(t *testing.T) {
	const known = "lint: bad import in foo.go"
	f := newSalvageFixture(t)
	res, _ := actPushCheck(t, f, pushCheck{Cmd: "echo '" + known + "'; exit 3"}, func(t *testing.T, wt string) {
		commitIn(t, wt, "unchecked.txt")
	})

	if res.Success {
		t.Fatalf("a failing check passed the action (delta %v)", res.StateDelta)
	}
	if got := f.originRefs(t)[salvageItemBranch]; got != f.itemSHA {
		t.Errorf("origin %s = %q, want it unchanged at %s when the check failed", salvageItemBranch, got, f.itemSHA)
	}
	if got := res.StateDelta["push_check_exit_code"]; got != 3 {
		t.Errorf("push_check_exit_code = %v (%T), want int 3", got, got)
	}
	if got := asString(res.StateDelta, "push_check_cmd"); got == "" {
		t.Errorf("push_check_cmd is empty, want the command recorded on a failure too (delta %v)", res.StateDelta)
	}
	carried := res.Error + " " + asString(res.StateDelta, "push_check_output")
	if !strings.Contains(carried, known) {
		t.Errorf("neither Error nor push_check_output carries the check's output %q: error %q, delta %v", known, res.Error, res.StateDelta)
	}
}

func TestCliEnvPushCheck_NotDeclared(t *testing.T) {
	f := newSalvageFixture(t)
	var sha string
	res, _ := actPushCheck(t, f, pushCheck{}, func(t *testing.T, wt string) {
		sha = commitIn(t, wt, "own-push.txt")
		gitIn(t, wt, "push", "origin", "HEAD:refs/heads/"+salvageItemBranch)
	})

	if !res.Success {
		t.Fatalf("no check declared changed today's behaviour: %q (delta %v)", res.Error, res.StateDelta)
	}
	if got := f.originRefs(t)[salvageItemBranch]; got != sha {
		t.Errorf("origin %s = %q, want the CLI's own push %s", salvageItemBranch, got, sha)
	}
	if got, ok := res.StateDelta["push_check_declared"].(bool); !ok || got {
		t.Errorf("push_check_declared = %v, want false recorded, not silence (delta %v)", res.StateDelta["push_check_declared"], res.StateDelta)
	}
	if _, ok := res.StateDelta["push_check_exit_code"]; ok {
		t.Errorf("push_check_exit_code recorded although no check ran: %v", res.StateDelta)
	}
}

func TestCliEnvPushCheck_DisallowsPush(t *testing.T) {
	cases := []struct {
		name  string
		check pushCheck
		want  bool
	}{
		{"declared", pushCheck{Cmd: "true"}, true},
		{"not declared", pushCheck{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newSalvageFixture(t)
			_, cli := actPushCheck(t, f, tc.check, nil)
			if len(cli.calls) != 1 {
				t.Fatalf("adapter calls = %d, want 1", len(cli.calls))
			}
			if got := slices.Contains(cli.calls[0].DisallowedTools, pushCheckDenyEntry); got != tc.want {
				t.Errorf("DisallowedTools has %q = %v, want %v: %q", pushCheckDenyEntry, got, tc.want, cli.calls[0].DisallowedTools)
			}
		})
	}
}

// agentPush is the agent's own `git push` to the action's branch, run in the
// worktree with the environment the delegation handed the agent (so the run's
// pre-push hook applies). It returns the push's error instead of failing the
// test: a refused push is the expected outcome in one of the tests.
func agentPush(t *testing.T, wt string, extra ...string) error {
	t.Helper()
	args := append([]string{"push"}, extra...)
	args = append(args, "origin", "HEAD:refs/heads/"+salvageItemBranch)
	cmd := exec.Command("git", args...)
	cmd.Dir = wt
	cmd.Env = os.Environ()
	for k, v := range agentRun.env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	out, err := cmd.CombinedOutput()
	t.Logf("agent git %s: err=%v\n%s", strings.Join(args, " "), err, out)
	return err
}

// A CLI that ignores DisallowedTools (gemini, copilot) can still run
// `git push` itself. With a push_check declared the run's pre-push hook must
// refuse it, so the unchecked commit never reaches origin.
func TestCliEnvPushCheck_AgentPushRefused(t *testing.T) {
	f := newSalvageFixture(t)
	var pushErr error
	res, _ := actPushCheck(t, f, pushCheck{Cmd: "exit 1"}, func(t *testing.T, wt string) {
		commitIn(t, wt, "agent-push.txt")
		pushErr = agentPush(t, wt)
	})

	if pushErr == nil {
		t.Errorf("the agent's own git push succeeded although a push_check is declared; the hook must refuse it")
	}
	if got := f.originRefs(t)[salvageItemBranch]; got != f.itemSHA {
		t.Errorf("origin %s = %q, want it unchanged at %s: the agent pushed an unchecked commit", salvageItemBranch, got, f.itemSHA)
	}
	if res.Success {
		t.Errorf("a failing check passed the action (delta %v)", res.StateDelta)
	}
}

// pushedMarker is the stable substring of the Error when the agent moved the
// branch itself (a hook bypassed with --no-verify): the Error must say so
// instead of claiming nothing was pushed.
const pushedMarker = "the agent pushed"

func TestCliEnvPushCheck_AgentPushedReported(t *testing.T) {
	f := newSalvageFixture(t)
	res, _ := actPushCheck(t, f, pushCheck{Cmd: "exit 1"}, func(t *testing.T, wt string) {
		commitIn(t, wt, "bypass.txt")
		if err := agentPush(t, wt, "--no-verify"); err != nil {
			t.Fatalf("the --no-verify push should bypass the hook: %v", err)
		}
	})

	if res.Success {
		t.Fatalf("a failing check passed the action (delta %v)", res.StateDelta)
	}
	if got := f.originRefs(t)[salvageItemBranch]; got == f.itemSHA {
		t.Fatalf("origin %s did not move; the fixture's bypass push did not land", salvageItemBranch)
	}
	if strings.Contains(res.Error, "nothing was pushed") {
		t.Errorf("Error claims nothing was pushed although origin moved: %q", res.Error)
	}
	if !strings.Contains(res.Error, pushedMarker) {
		t.Errorf("Error does not name that the agent pushed (want substring %q): %q", pushedMarker, res.Error)
	}
}

// The check runs in the worktree, so it sees files the push will not carry. A
// check that passes on uncommitted work vouches for a commit nobody checked.
func TestCliEnvPushCheck_UncommittedWork(t *testing.T) {
	f := newSalvageFixture(t)
	res, _ := actPushCheck(t, f, pushCheck{Cmd: "test -f fix.txt"}, func(t *testing.T, wt string) {
		commitIn(t, wt, "half.txt") // committed
		writeFile(t, filepath.Join(wt, "fix.txt"), "fix\n")
	})

	if res.Success {
		t.Errorf("the action succeeded although fix.txt was never committed (delta %v)", res.StateDelta)
	}
	if got := f.originRefs(t)[salvageItemBranch]; got != f.itemSHA {
		t.Errorf("origin %s = %q, want it unchanged at %s when the worktree has uncommitted work", salvageItemBranch, got, f.itemSHA)
	}
	if !strings.Contains(res.Error, "uncommitted") || !strings.Contains(res.Error, "fix.txt") {
		t.Errorf("Error = %q, want it to say the worktree has uncommitted changes and name fix.txt", res.Error)
	}
	if strings.Contains(strings.ToLower(res.Error), "check passed") {
		t.Errorf("Error = %q, must not say the check passed", res.Error)
	}
}

// A path is recorded as it is on disk: the first porcelain line keeps its
// status column, a rename names only its new path, and a path with a space is
// not quoted. A name that is wrong cannot be found by the person fixing it.
func TestUncommittedPaths_RealPaths(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "config", "user.name", "Fixture")
	gitIn(t, dir, "config", "user.email", "fixture@example.invalid")
	gitIn(t, dir, "config", "commit.gpgsign", "false")
	for _, name := range []string{"a.go", "old.go", "z.go"} {
		writeFile(t, filepath.Join(dir, name), name+"\n")
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-q", "-m", "base")

	writeFile(t, filepath.Join(dir, "a.go"), "edited\n") // unstaged: the first porcelain line
	gitIn(t, dir, "mv", "old.go", "new.go")              // staged rename
	writeFile(t, filepath.Join(dir, "my file.txt"), "x\n")

	got, err := uncommittedPaths(context.Background(), dir)
	if err != nil {
		t.Fatalf("uncommittedPaths: %v", err)
	}
	want := []string{"a.go", "new.go", "my file.txt"}
	gotSorted := slices.Sorted(slices.Values(got))
	wantSorted := slices.Sorted(slices.Values(want))
	if !slices.Equal(gotSorted, wantSorted) {
		t.Errorf("uncommittedPaths = %q, want exactly %q (no old.go, no \" -> \", no quotes)", got, want)
	}
}
