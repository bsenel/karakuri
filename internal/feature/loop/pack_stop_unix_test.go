//go:build unix

// Process groups are a Unix feature; the delegated agent's stop holds there
// only (docs/roadmap.md, Phase 37 step 2).

package loop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	"github.com/bsenel/karakuri/internal/platform/tools/cliagent"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// Phase 39 step 6: a stop reaches a coding agent a pack runs inside a routed
// call, on a gateway with a call timeout and credentials. The loop's stop
// cancels the action's context; the gateway must pass that cancel on to the
// pack, whose agent's process ends then, not at the timeout.

// packCallTimeout is far above every bound asserted below, so a child that
// ends only at the pack's deadline fails the test.
const packCallTimeout = 60 * time.Second

// agentPack is a pack's server whose one acting tool delegates to a coding
// agent through cliagent, as the software pack does, and reports when the
// delegation returned.
type agentPack struct {
	agent    cliagent.CLIAgentAdapter
	workdir  string
	returned chan struct{}
}

func (p *agentPack) ListTools(context.Context) ([]capability.CapabilityID, error) {
	return []capability.CapabilityID{toolWrite}, nil
}

func (p *agentPack) CallTool(ctx context.Context, _ domain.CallContract, tool capability.CapabilityID, _ map[string]any) (environment.ActionResult, error) {
	if tool == domain.ToolPassEnded || tool == domain.ToolObjectiveEnded {
		return environment.ActionResult{Success: true}, nil
	}
	defer close(p.returned)
	_, err := p.agent.Delegate(ctx, cliagent.DelegateInput{Prompt: "write the file", WorktreePath: p.workdir})
	if err != nil {
		return environment.ActionResult{Success: false, Error: err.Error()}, err
	}
	return environment.ActionResult{Success: true}, nil
}

// sleepingAgent writes a coding agent that records its PID and then sleeps,
// honouring SIGTERM, so it ends only when somebody ends it.
func sleepingAgent(t *testing.T, pidFile string) string {
	t.Helper()
	script := "#!/bin/sh\necho $$ > \"" + pidFile + ".tmp\"\nmv \"" + pidFile + ".tmp\" \"" + pidFile + "\"\nexec sleep 300\n"
	bin := filepath.Join(t.TempDir(), "sleeping-agent")
	if err := os.WriteFile(bin, []byte(script), 0o600); err != nil {
		t.Fatalf("write script: %v", err)
	}
	if err := os.Chmod(bin, 0o700); err != nil { // #nosec G302 -- the script must be executable
		t.Fatalf("chmod script: %v", err)
	}
	return bin
}

func waitForAgentPID(t *testing.T, pidFile string) int {
	t.Helper()
	deadline := time.Now().Add(stopBound)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(pidFile) // #nosec G304 -- the path is under t.TempDir()
		if err == nil {
			pid, convErr := strconv.Atoi(strings.TrimSpace(string(raw)))
			if convErr != nil {
				t.Fatalf("pid file holds %q", raw)
			}
			return pid
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the coding agent did not start within %s", stopBound)
	return 0
}

func TestStopEndsACodingAgentAPackRunsInsideARoutedCall(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "agent.pid")
	pack := &agentPack{agent: cliagent.NewClaudeCode(sleepingAgent(t, pidFile)), workdir: dir, returned: make(chan struct{})}

	svc, req, _ := packLoopFixture(t, signalPlan(plannedTool(toolWrite)), newLifecyclePack(toolWrite))
	gw := gateway.New(svc.store, karakuriquota.Deps{}, svc.costs)
	gw.WithCredentials(&countingIssuer{}, packCallTimeout)
	if err := gw.ServePack(context.Background(), "agent", pack); err != nil {
		t.Fatalf("serve the pack: %v", err)
	}
	svc.gateway = gw

	ctx := context.Background()
	run, err := svc.Run(ctx, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	pid := waitForAgentPID(t, pidFile)
	// A red run leaves no process behind.
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })

	if _, err := svc.Stop(ctx, run.LoopID, stopPrincipal, stopReason); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	stoppedAt := time.Now()

	// The agent honours SIGTERM, so it ends at once; stopBound is the phase's
	// bound and far below the pack's deadline of nearly a minute.
	for !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		if time.Since(stoppedAt) > stopBound {
			t.Fatalf("the coding agent (pid %d) was still running %s after the stop; the stop must reach the pack's call, not wait for its %s timeout", pid, stopBound, packCallTimeout)
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case <-pack.returned:
	case <-time.After(stopBound - time.Since(stoppedAt)):
		t.Fatalf("the pack's call had not returned %s after the stop", stopBound)
	}
	st := waitStoredCompleted(t, svc.store, run.LoopID)
	if elapsed := time.Since(stoppedAt); elapsed > stopBound {
		t.Errorf("the loop ended %s after the stop, want within %s", elapsed, stopBound)
	}
	assertStoppedRow(t, st, "after the agent ended")
}
