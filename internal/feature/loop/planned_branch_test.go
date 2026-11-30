package loop

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/platform/storage"
)

// Phase 39 step 4: a write action the plan names a karakuri/ branch for runs on
// that branch, and the loop, which provisions no worktree, neither rewrites the
// branch nor names a workspace. The audit row carries the plan's params.branch
// as the plan wrote it, and no planned_branch or worktree_path, as
// no_provisioning_test.go and pack_signals_test.go require of every row; the
// pack's server checks its own worktree out on the branch and hands the agent
// that tree.
//
// The old loop kept the plan's branch as planned_branch so the pushed-refs
// check (Phase 40 step 3) declared it. That declaration now happens in the
// pack, and stays covered there by domains/software/planned_branch_test.go and
// TestAWriteThroughThePacksServerDeclaresThePlansBranchForThePushedRefsCheck.
func TestWriteActionKeepsItsPlannedBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	const planned = "karakuri/phase-99-step-01-planned"

	repo := scratchRepo(t)
	cli := &scriptedCLI{}
	sc := writePathContext(t, repo, cli, &recordingVC{})
	results := stepAct(context.Background(), sc, plan{
		Confidence: 0.9,
		Actions: []plannedAction{{CapabilityID: "software.act.write_code", Params: map[string]any{
			"prompt": "make the router resolve by declaration",
			"branch": planned,
		}}},
	})
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}

	rows, err := sc.svc.store.ListToolEvents(context.Background(), storage.ToolEventFilter{ObjectiveID: string(sc.obj.ID)})
	if err != nil {
		t.Fatalf("list tool events: %v", err)
	}
	var params map[string]any
	for _, r := range rows {
		if r.Capability != "software.act.write_code" {
			continue
		}
		var p struct {
			Params map[string]any `json:"params"`
		}
		if err := json.Unmarshal([]byte(r.PayloadJSON), &p); err == nil && p.Params != nil {
			params = p.Params
		}
	}
	if params == nil {
		t.Fatal("no write_code audit row with params")
	}
	if got := params["branch"]; got != planned {
		t.Errorf("the audit row's params.branch = %v, want the plan's branch %q", got, planned)
	}
	for _, key := range []string{"planned_branch", "worktree_path"} {
		if v, ok := params[key]; ok {
			t.Errorf("the audit row carries %s = %v; no audit row names a workspace", key, v)
		}
	}

	if len(cli.calls) != 1 {
		t.Fatalf("the coding agent ran %d times, want once", len(cli.calls))
	}
	wt := cli.calls[0].WorktreePath
	if wt == "" {
		t.Fatal("the coding agent was handed no worktree")
	}
	out, err := exec.Command("git", "-C", wt, "rev-parse", "--abbrev-ref", "HEAD").CombinedOutput() // #nosec G204 -- fixed binary, test path
	if err != nil {
		t.Fatalf("read the branch of the agent's worktree %s: %v: %s", wt, err, out)
	}
	if got := strings.TrimSpace(string(out)); got != planned {
		t.Errorf("the coding agent's worktree is on %q, want the plan's branch %q", got, planned)
	}
}
