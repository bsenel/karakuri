package software

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/platform/tools/cliagent"
)

// Phase 54 step 1b: a result carries one entry for each coding agent run the
// action started. The pack records nothing itself.

// usageCLI is a coding agent that reports usage and keeps the prompt it got.
type usageCLI struct {
	usage  environment.TokenUsage
	err    error
	name   string
	prompt string
}

func (c *usageCLI) Name() string {
	if c.name != "" {
		return c.name
	}
	return "usage_cli"
}
func (*usageCLI) Active() bool { return true }
func (c *usageCLI) Delegate(_ context.Context, in cliagent.DelegateInput) (cliagent.DelegateOutput, error) {
	c.prompt = in.Prompt
	return cliagent.DelegateOutput{Summary: "done", Usage: c.usage}, c.err
}
func (*usageCLI) Stream(context.Context, cliagent.DelegateInput) (<-chan cliagent.DelegateChunk, error) {
	return nil, errors.New("delegated to, not streamed")
}

// reportedUsage has a count of each sort: reported, zero and unknown.
func reportedUsage() environment.TokenUsage {
	input, zero, output := 7321, 0, 6210
	return environment.TokenUsage{InputTokens: &input, CacheReadTokens: &zero, OutputTokens: &output}
}

func usageDelegation(t *testing.T, cli *usageCLI) environment.ActionResult {
	t.Helper()
	env := &cliEnv{id: "software.env.cli_agent", cli: cli, model: "sonnet"}
	a := delegateAction(t)
	// Two bytes to the é, so bytes and characters differ.
	a.Params["prompt"] = "résumé the audit log"
	res, err := env.Act(context.Background(), a)
	if err != nil {
		t.Fatalf("act: %v", err)
	}
	return res
}

func wantOneAgentRun(t *testing.T, res environment.ActionResult, want environment.CodingAgentRun) {
	t.Helper()
	if len(res.AgentRuns) != 1 {
		t.Fatalf("the result carries %d coding agent runs, want one (success %t, error %q)",
			len(res.AgentRuns), res.Success, res.Error)
	}
	if got := res.AgentRuns[0]; !reflect.DeepEqual(got, want) {
		t.Errorf("coding agent run = %+v, want %+v", got, want)
	}
}

func TestUsageOfADelegatedActionIsOneEntry(t *testing.T) {
	for name, usage := range map[string]environment.TokenUsage{
		"reported": reportedUsage(),
		"unknown":  {},
	} {
		t.Run(name, func(t *testing.T) {
			cli := &usageCLI{usage: usage}
			res := usageDelegation(t, cli)
			if !res.Success {
				t.Fatalf("delegation failed: %s", res.Error)
			}
			wantOneAgentRun(t, res, environment.CodingAgentRun{
				Adapter: "usage_cli", Model: "sonnet", PromptBytes: len(cli.prompt), Usage: usage,
			})
		})
	}
}

func TestUsageOfAFailedRunIsStillCarried(t *testing.T) {
	cli := &usageCLI{usage: reportedUsage(), err: errors.New("usage_cli: exit 1")}
	res := usageDelegation(t, cli)
	if res.Success {
		t.Fatal("the run failed, and the action did not")
	}
	wantOneAgentRun(t, res, environment.CodingAgentRun{
		Adapter: "usage_cli", Model: "sonnet", PromptBytes: len(cli.prompt), Failed: true, Usage: reportedUsage(),
	})
}

func TestUsageIsNotCarriedForAnActionRefusedBeforeTheAgentStarted(t *testing.T) {
	// With no allowed_tools claude_code could only read, so the action is refused.
	cli := &usageCLI{name: "claude_code", usage: reportedUsage()}
	res := usageDelegation(t, cli)
	if res.Success || cli.prompt != "" {
		t.Fatalf("success %t, prompt %q: want the action refused before the agent", res.Success, cli.prompt)
	}
	if len(res.AgentRuns) != 0 {
		t.Errorf("a refused action carries %+v, want no run", res.AgentRuns)
	}
}

// judge_diff is the other place an agent is started. The result crosses the
// pack's server, which cleans and redacts it.
func TestUsageOfJudgeDiffCrossesThePacksServer(t *testing.T) {
	for name, fails := range map[string]bool{"posted": false, "the agent failed": true} {
		t.Run(name, func(t *testing.T) {
			p := newJudgePack(t)
			p.judge.usage = reportedUsage()
			if fails {
				p.judge.fail = func(cliagent.DelegateInput) error { return errors.New("the judge gave out") }
			}
			res, err := p.run(nil)
			if err != nil {
				t.Fatalf("judge_diff: %v", err)
			}
			if res.Success == fails || len(p.judge.runs) != 1 {
				t.Fatalf("success %t after %d runs, error %q", res.Success, len(p.judge.runs), res.Error)
			}
			in := p.judge.runs[0].in
			wantOneAgentRun(t, res, environment.CodingAgentRun{
				Adapter: "claude_code", Model: in.Model, PromptBytes: len(in.Prompt), Failed: fails, Usage: reportedUsage(),
			})
		})
	}
}
