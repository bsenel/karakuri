package software

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/platform/tools/cliagent"
	"github.com/bsenel/karakuri/internal/platform/tools/messaging"
	"github.com/bsenel/karakuri/internal/platform/tools/projectmgmt"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// Phase 55 step 2: a write whose call ended by deadline or cancellation after
// it may have been sent says its outcome is unknown; one certainly not made
// does not.

// cutWrite is what a write adapter returns: the context's own error when it
// had ended, as an HTTP client's request would, else err.
type cutWrite struct {
	err   error
	calls int
}

func (w *cutWrite) do(ctx context.Context) error {
	w.calls++
	if ctx.Err() != nil {
		return fmt.Errorf("request: %w", ctx.Err())
	}
	return w.err
}

// cutForge is fakeForge whose writes end as cutWrite says.
type cutForge struct {
	*fakeForge
	write *cutWrite
}

func (f cutForge) CreatePR(ctx context.Context, _ versioncontrol.PullRequest) (string, error) {
	return "", f.write.do(ctx)
}

func (f cutForge) PostReview(ctx context.Context, _, _, _, _ string, _ []versioncontrol.ReviewComment) error {
	return f.write.do(ctx)
}

func (f cutForge) MarkReady(ctx context.Context, _, _ string) error { return f.write.do(ctx) }

type cutMessaging struct{ write *cutWrite }

func (cutMessaging) Name() string { return "cut-messaging" }
func (cutMessaging) Active() bool { return true }
func (cutMessaging) GetMessages(context.Context, string, time.Time) ([]messaging.Message, error) {
	return nil, nil
}
func (m cutMessaging) PostMessage(ctx context.Context, _, _ string) error { return m.write.do(ctx) }

type cutTickets struct {
	*ticketStub
	write *cutWrite
}

func (s cutTickets) CreateTicket(ctx context.Context, _ projectmgmt.Ticket) (string, error) {
	return "", s.write.do(ctx)
}

// adapterWrites are the four writes a cut adapter call is pinned on, and
// mark_ready, which the phase's table also marks.
var adapterWrites = []struct {
	cap    capability.CapabilityID
	env    func(*cutWrite) environment.Environment
	params map[string]any
}{
	{"software.act.create_pr",
		func(w *cutWrite) environment.Environment {
			return &gitEnv{id: EnvGit, vc: cutForge{&fakeForge{}, w}}
		},
		map[string]any{"title": "feat: x", "branch": streamBranch}},
	{capPostReview,
		func(w *cutWrite) environment.Environment {
			return &gitEnv{id: EnvGit, vc: cutForge{&fakeForge{prs: []versioncontrol.PRSummary{draftPR("body")}}, w}}
		},
		map[string]any{"branch": streamBranch, "body": reviewBody, "head_sha": reviewedHead}},
	{capMarkReady,
		func(w *cutWrite) environment.Environment {
			return &gitEnv{id: EnvGit, vc: cutForge{&fakeForge{prs: []versioncontrol.PRSummary{draftPR(groupBody)}, checks: greenChecks()}, w}}
		},
		map[string]any{"branch": streamBranch}},
	{"software.act.create_ticket",
		func(w *cutWrite) environment.Environment {
			return &ticketEnv{id: "software.env.ticket", pm: cutTickets{&ticketStub{}, w}}
		},
		map[string]any{"title": "t", "body": "b"}},
	{"software.act.send_message",
		func(w *cutWrite) environment.Environment {
			return &commsEnv{id: "software.env.communication", msg: cutMessaging{w}}
		},
		map[string]any{"channel": "c", "text": "hello"}},
}

func actOutcome(t *testing.T, ctx context.Context, env environment.Environment, capID capability.CapabilityID, params map[string]any) environment.ActionResult {
	t.Helper()
	res, err := env.Act(ctx, environment.Action{CapabilityID: capID, Params: params})
	if err != nil {
		t.Fatalf("act %s: %v", capID, err)
	}
	return res
}

func requireOutcome(t *testing.T, res environment.ActionResult, unknown bool) {
	t.Helper()
	if res.Success {
		t.Error("Success = true, want a failure")
	}
	if res.OutcomeUnknown != unknown {
		t.Errorf("OutcomeUnknown = %v, want %v (error %q)", res.OutcomeUnknown, unknown, res.Error)
	}
}

func TestAnAdapterWriteThatWasCutHasAnUnknownOutcome(t *testing.T) {
	for _, w := range adapterWrites {
		for _, tc := range []struct {
			name    string
			err     error
			unknown bool
		}{
			{"deadline", fmt.Errorf("post: %w", context.DeadlineExceeded), true},
			{"cancelled", fmt.Errorf("post: %w", context.Canceled), true},
			{"ordinary error", errors.New("422 unprocessable"), false},
		} {
			t.Run(string(w.cap)+"/"+tc.name, func(t *testing.T) {
				write := &cutWrite{err: tc.err}
				res := actOutcome(t, context.Background(), w.env(write), w.cap, w.params)
				if write.calls != 1 {
					t.Fatalf("the adapter's write was called %d times, want once (error %q)", write.calls, res.Error)
				}
				requireOutcome(t, res, tc.unknown)
			})
		}
	}
}

// ended is a context that ended before anything was asked of an adapter.
func ended() map[string]context.Context {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, cancel2 := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	cancel2()
	return map[string]context.Context{"cancelled": cancelled, "expired": expired}
}

func TestAnAdapterWriteUnderAnEndedContextHasAKnownOutcome(t *testing.T) {
	for _, w := range adapterWrites {
		for name, ctx := range ended() {
			t.Run(string(w.cap)+"/"+name, func(t *testing.T) {
				requireOutcome(t, actOutcome(t, ctx, w.env(&cutWrite{}), w.cap, w.params), false)
			})
		}
	}
}

func TestAWriteRefusedBeforeItsAdapterHasAKnownOutcome(t *testing.T) {
	t.Run("post_review without a branch", func(t *testing.T) {
		write := &cutWrite{err: context.DeadlineExceeded}
		env := &gitEnv{id: EnvGit, vc: cutForge{&fakeForge{}, write}}
		res := actOutcome(t, context.Background(), env, capPostReview, map[string]any{"body": reviewBody, "head_sha": reviewedHead})
		requireOutcome(t, res, false)
		if write.calls != 0 {
			t.Errorf("the adapter was called %d times", write.calls)
		}
	})
	unbound := map[capability.CapabilityID]environment.Environment{
		"software.act.create_pr":     &gitEnv{id: EnvGit},
		capPostReview:                &gitEnv{id: EnvGit},
		"software.act.create_ticket": &ticketEnv{id: "software.env.ticket"},
		"software.act.send_message":  &commsEnv{id: "software.env.communication"},
	}
	for capID, env := range unbound {
		t.Run("no adapter for "+string(capID), func(t *testing.T) {
			requireOutcome(t, actOutcome(t, context.Background(), env, capID, map[string]any{"branch": streamBranch}), false)
		})
	}
}

// The judge posts through the same call as post_review; its agent run posts
// nothing, so a cut one leaves nothing unknown.
func TestOnlyTheJudgesPostCanEndUnknown(t *testing.T) {
	cut := fmt.Errorf("post: %w", context.DeadlineExceeded)
	t.Run("the post was cut", func(t *testing.T) {
		p := newJudgePack(t)
		p.forge.postReviewErr = cut
		res, _ := p.run(nil)
		if len(p.forge.reviews) != 1 {
			t.Fatalf("PostReview calls = %d, want 1 (error %q)", len(p.forge.reviews), res.Error)
		}
		requireOutcome(t, res, true)
	})
	t.Run("the agent run was cut", func(t *testing.T) {
		p := newJudgePack(t)
		p.judge.fail = func(cliagent.DelegateInput) error { return cut }
		res, _ := p.run(nil)
		if len(p.judge.runs) != 1 {
			t.Fatalf("agent runs = %d, want 1 (error %q)", len(p.judge.runs), res.Error)
		}
		requireOutcome(t, res, false)
	})
}

// ── the shell ────────────────────────────────────────────────────────────────

const capShellExec capability.CapabilityID = "software.act.shell_exec"

func TestAShellCommandThatWasCutHasAnUnknownOutcome(t *testing.T) {
	t.Run("time limit", func(t *testing.T) {
		env := newShellEnv("software.env.shell", t.TempDir(), 200*time.Millisecond)
		res := actOutcome(t, context.Background(), env, capShellExec, map[string]any{"cmd": "sleep 5"})
		if res.StateDelta["timed_out"] != true {
			t.Fatalf("the command did not time out: %+v", res)
		}
		requireOutcome(t, res, true)
	})
	t.Run("cancelled while running", func(t *testing.T) {
		dir := t.TempDir()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			for ctx.Err() == nil {
				if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
					cancel()
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
		}()
		env := newShellEnv("software.env.shell", dir, 10*time.Second)
		res := actOutcome(t, ctx, env, capShellExec, map[string]any{"cmd": "touch started && sleep 5"})
		if !errors.Is(ctx.Err(), context.Canceled) {
			t.Fatal("the command was not cancelled, so this pins nothing")
		}
		requireOutcome(t, res, true)
	})
	t.Run("run_remediation at its time limit", func(t *testing.T) {
		env := newRemediationEnv("software.env.remediation",
			newShellEnv("software.env.remediation", t.TempDir(), 200*time.Millisecond))
		res := actOutcome(t, context.Background(), env, CapRunRemediation,
			map[string]any{"alert_id": "a1", "rationale": "because", "cmd": "sleep 5"})
		if res.StateDelta["timed_out"] != true {
			t.Fatalf("the command did not time out: %+v", res)
		}
		requireOutcome(t, res, true)
	})
}

func TestAShellCommandThatFailedOrNeverStartedHasAKnownOutcome(t *testing.T) {
	env := newShellEnv("software.env.shell", "", 5*time.Second)
	for name, params := range map[string]map[string]any{
		"missing cmd":     {},
		"blocked pattern": {"cmd": "sudo true"},
		"non-zero exit":   {"cmd": "exit 3"},
	} {
		t.Run(name, func(t *testing.T) {
			requireOutcome(t, actOutcome(t, context.Background(), env, capShellExec, params), false)
		})
	}
	for name, ctx := range ended() {
		t.Run("context already "+name, func(t *testing.T) {
			requireOutcome(t, actOutcome(t, ctx, env, capShellExec, map[string]any{"cmd": "true"}), false)
		})
	}
}

// ── delegated runs ───────────────────────────────────────────────────────────

var delegating = []capability.CapabilityID{
	"software.act.write_code", "software.act.write_test", "software.act.delegate_to_cli",
}

func TestADelegatedRunThatWasCutHasAnUnknownOutcome(t *testing.T) {
	for _, capID := range delegating {
		for _, tc := range []struct {
			name    string
			err     error
			unknown bool
		}{
			{"deadline", fmt.Errorf("run cut: %w", context.DeadlineExceeded), true},
			{"cancelled", fmt.Errorf("run cut: %w", context.Canceled), true},
			{"ordinary error", errors.New("the CLI exited 1"), false},
		} {
			t.Run(string(capID)+"/"+tc.name, func(t *testing.T) {
				runs := 0
				cli := &funcCLI{t: t, run: func(*testing.T, string) error { runs++; return tc.err }}
				env := &cliEnv{id: "software.env.cli_agent", cli: cli}
				res := actOutcome(t, context.Background(), env, capID,
					map[string]any{"prompt": "do it", "worktree_path": t.TempDir()})
				if runs != 1 {
					t.Fatalf("the agent ran %d times, want once (error %q)", runs, res.Error)
				}
				requireOutcome(t, res, tc.unknown)
			})
		}
	}
}

func TestADelegationRefusedBeforeTheAgentStartsHasAKnownOutcome(t *testing.T) {
	for name, tc := range map[string]struct {
		cli    string
		params map[string]any
	}{
		"missing prompt":  {"func", map[string]any{"worktree_path": "/nowhere"}},
		"no worktree":     {"func", map[string]any{"prompt": "do it"}},
		"empty tool list": {"claude_code", map[string]any{"prompt": "do it", "worktree_path": "/nowhere"}},
	} {
		t.Run(name, func(t *testing.T) {
			cli := &namedCLI{name: tc.cli}
			env := &cliEnv{id: "software.env.cli_agent", cli: cli}
			res := actOutcome(t, context.Background(), env, "software.act.write_code", tc.params)
			requireOutcome(t, res, false)
			if cli.runs != 0 {
				t.Errorf("the agent ran %d times", cli.runs)
			}
		})
	}
}

// namedCLI is a coding agent under the given name whose every run is cut.
type namedCLI struct {
	name string
	runs int
}

func (c *namedCLI) Name() string { return c.name }
func (*namedCLI) Active() bool   { return true }
func (c *namedCLI) Delegate(context.Context, cliagent.DelegateInput) (cliagent.DelegateOutput, error) {
	c.runs++
	return cliagent.DelegateOutput{}, context.DeadlineExceeded
}
func (*namedCLI) Stream(context.Context, cliagent.DelegateInput) (<-chan cliagent.DelegateChunk, error) {
	return nil, errors.New("not streamed")
}
