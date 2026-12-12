package software

import (
	"context"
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
