package software

// Phase 39 step 4, the remove half: a write the plan names a branch for runs
// on that branch. The loop used to check its worktree out on params.branch;
// now the pack's server keeps the worktrees, so it does:
//
//   - a write tool call whose params.branch names a branch runs in a worktree of
//     that pass and that branch, checked out on it, started from origin's tip
//     when origin has the branch and from the base when it does not;
//   - later calls of the pass naming that branch get the same tree;
//   - a write naming no branch, in a pass with no other tree, runs in the
//     pass's karakuri-pack/ tree;
//   - a call naming no branch, a verifier included, runs in the tree the pass
//     used last;
//   - a verifier naming a branch runs in the pass's tree for it, or in the tree
//     last used when the pass has none, and never makes one;
//   - two branches of one pass get two trees, and two passes on one branch get
//     two trees, the second from origin's tip;
//   - the signals and age expiry remove planned-branch trees as they remove the
//     pass's own, and delete only karakuri-pack/ branches;
//   - a branch outside karakuri/, or main, fails the action before the agent
//     runs;
//   - no path and no planned_branch goes back to the orchestrator.
//
// The trees are seen through what the fake agent was handed, Workspaces.For
// and git; nothing here reaches into the keeper.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/platform/tools"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// Two planned branches of one delivery, both under karakuri/.
const (
	plannedOne = "karakuri/phase-39-step-04-planned-one"
	plannedTwo = "karakuri/phase-39-step-04-planned-two"
)

// scriptedPackFixture is newPackActingFixture whose agent runs steps[i] on its
// i-th delegation; a nil step, or a delegation past the last, does nothing.
func scriptedPackFixture(t *testing.T, steps ...func(t *testing.T, wt string)) packActingFixture {
	t.Helper()
	var mu sync.Mutex
	n := 0
	return newPackActingFixture(t, func(t *testing.T, wt string) {
		mu.Lock()
		i := n
		n++
		mu.Unlock()
		if i < len(steps) && steps[i] != nil {
			steps[i](t, wt)
		}
	})
}

// writeOn is a plan's write_code params naming branch, or naming none when
// branch is empty.
func writeOn(branch string) map[string]any {
	p := writeCodeParams()
	delete(p, "branch")
	if branch != "" {
		p["branch"] = branch
	}
	return p
}

// mustWrite runs write_code through the pack's server and fails the test
// unless it succeeded.
func mustWrite(t *testing.T, f packActingFixture, call domain.CallContract, branch string) environment.ActionResult {
	t.Helper()
	res, err := f.srv.CallTool(context.Background(), call, "software.act.write_code", writeOn(branch))
	if err != nil {
		t.Fatalf("write_code on %q through the pack's server: %v", branch, err)
	}
	if !res.Success {
		t.Fatalf("write_code on %q through the pack's server failed: %s", branch, res.Error)
	}
	return res
}

// ranIn is where the agent's i-th delegation ran.
func ranIn(t *testing.T, f packActingFixture, i int) string {
	t.Helper()
	runs := f.agent.delegations()
	if len(runs) <= i {
		t.Fatalf("the coding agent ran %d times, want at least %d", len(runs), i+1)
	}
	return filepath.Clean(runs[i].WorktreePath)
}

// headOf is the branch checked out in dir.
func headOf(t *testing.T, dir string) string {
	t.Helper()
	return gitIn(t, dir, "rev-parse", "--abbrev-ref", "HEAD")
}

// measureOn runs the web-bundle verifier on dist, naming branch when it is not
// empty, and reports whether it found the bundle.
func measureOn(t *testing.T, srv *MCPServer, call domain.CallContract, branch string) (string, bool) {
	t.Helper()
	params := map[string]any{"dir": "dist"}
	if branch != "" {
		params["branch"] = branch
	}
	res, err := srv.CallTool(context.Background(), call, capability.CapabilityID(capWebBundle), params)
	if err != nil {
		t.Fatalf("call %s on %q: %v", capWebBundle, branch, err)
	}
	return fmt.Sprintf("%+v", res), res.Success
}

func writesBundle(t *testing.T, wt string) { writeWork(t, wt, "dist/app.js", "console.log(1)\n") }

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// localBranch reports whether the repository has the branch.
func localBranch(t *testing.T, repo, branch string) bool {
	t.Helper()
	return strings.TrimSpace(gitIn(t, repo, "branch", "--list", branch)) != ""
}

func TestPackPlannedBranchAWriteRunsOnTheBranchThePlanNames(t *testing.T) {
	f := scriptedPackFixture(t)
	mustWrite(t, f, passCall("obj-1", 1, "write-code"), plannedOne)

	if n := len(f.agent.delegations()); n != 1 {
		t.Fatalf("the coding agent ran %d times, want once", n)
	}
	wt := ranIn(t, f, 0)
	if got := headOf(t, wt); got != plannedOne {
		t.Errorf("the write ran on %q, want the branch the plan named %q", got, plannedOne)
	}
	// origin has no such branch: the tree starts from the base.
	if got, want := gitIn(t, wt, "rev-parse", "HEAD"), gitIn(t, f.repo, "rev-parse", "main"); got != want {
		t.Errorf("a planned branch origin does not have starts at %s, want the base %s", got, want)
	}
}

func TestPackPlannedBranchStartsAtOriginsTipNotAStaleLocalCopy(t *testing.T) {
	f := scriptedPackFixture(t)
	other := filepath.Join(t.TempDir(), "other")
	gitIn(t, filepath.Dir(other), "clone", f.origin, other)
	gitIn(t, other, "checkout", "-b", plannedOne)
	writeFile(t, filepath.Join(other, "old.txt"), "old\n")
	gitIn(t, other, "add", "old.txt")
	gitIn(t, other, "commit", "-m", "old tip")
	gitIn(t, other, "push", "origin", plannedOne)

	// The pack's clone learns of the branch and keeps a local copy of it...
	gitIn(t, f.repo, "fetch", "origin")
	gitIn(t, f.repo, "branch", plannedOne, "origin/"+plannedOne)
	stale := gitIn(t, f.repo, "rev-parse", plannedOne)
	// ...which another actor's push then leaves behind.
	writeFile(t, filepath.Join(other, "tip.txt"), "tip\n")
	gitIn(t, other, "add", "tip.txt")
	gitIn(t, other, "commit", "-m", "new tip")
	gitIn(t, other, "push", "origin", plannedOne)
	tip := gitIn(t, other, "rev-parse", "HEAD")
	if tip == stale {
		t.Fatal("fixture: the local copy is not stale")
	}

	mustWrite(t, f, passCall("obj-1", 1, "write-code"), plannedOne)
	wt := ranIn(t, f, 0)
	if got := headOf(t, wt); got != plannedOne {
		t.Errorf("the write ran on %q, want %q", got, plannedOne)
	}
	if got := gitIn(t, wt, "rev-parse", "HEAD"); got != tip {
		t.Errorf("the planned branch's tree starts at %s, want origin's tip %s (the local copy was %s)", got, tip, stale)
	}
	if !exists(filepath.Join(wt, "tip.txt")) {
		t.Error("the tree does not have the file of origin's tip")
	}
}

func TestPackPlannedBranchLaterCallsOfThePassNamingItShareTheTree(t *testing.T) {
	f := scriptedPackFixture(t,
		func(t *testing.T, wt string) { writeWork(t, wt, "first.txt", "uncommitted\n") },
		func(t *testing.T, wt string) {
			if !exists(filepath.Join(wt, "first.txt")) {
				t.Error("the second write of the pass on the branch does not see the first one's uncommitted file")
			}
		},
	)
	mustWrite(t, f, passCall("obj-1", 1, "write-code"), plannedOne)
	mustWrite(t, f, passCall("obj-1", 1, "write-test"), plannedOne)

	first, second := ranIn(t, f, 0), ranIn(t, f, 1)
	if first != second {
		t.Errorf("two calls of one pass on %s ran in %s and %s, want one tree", plannedOne, first, second)
	}
	if got := headOf(t, second); got != plannedOne {
		t.Errorf("the shared tree is on %q, want %q", got, plannedOne)
	}
}

// Today's behaviour, kept: no branch named and no other tree in the pass.
func TestPackPlannedBranchAWriteNamingNoBranchRunsInThePassesOwnTree(t *testing.T) {
	f := scriptedPackFixture(t)
	call := passCall("obj-1", 1, "write-code")
	mustWrite(t, f, call, "")

	wt := ranIn(t, f, 0)
	if want := filepath.Clean(workspaceFor(t, f.ws, call)); wt != want {
		t.Errorf("a write naming no branch ran in %s, want the pass's tree %s", wt, want)
	}
	if got := headOf(t, wt); !strings.HasPrefix(got, packBranchPrefix+"/") {
		t.Errorf("a write naming no branch ran on %q, want a %s/ branch", got, packBranchPrefix)
	}
}

func TestPackPlannedBranchACallNamingNoBranchRunsInTheTreeThePassUsedLast(t *testing.T) {
	f := scriptedPackFixture(t,
		func(t *testing.T, wt string) { writeWork(t, wt, "planned.txt", "uncommitted\n") },
		func(t *testing.T, wt string) {
			if !exists(filepath.Join(wt, "planned.txt")) {
				t.Error("a write naming no branch does not see the uncommitted file the pass's planned write left")
			}
		},
	)
	mustWrite(t, f, passCall("obj-1", 1, "write-code"), plannedOne)
	mustWrite(t, f, passCall("obj-1", 1, "write-more"), "")

	if first, second := ranIn(t, f, 0), ranIn(t, f, 1); first != second {
		t.Errorf("a write naming no branch ran in %s, want the tree the pass used last %s", second, first)
	}
	if got := headOf(t, ranIn(t, f, 1)); got != plannedOne {
		t.Errorf("a write naming no branch after one on %s ran on %q", plannedOne, got)
	}
}

// write_code on a planned branch, then a verifier with no params.branch: the
// verifier measures what the write left, with nothing passed between them.
func TestPackPlannedBranchAVerifierNamingNoBranchSeesThePlannedWrite(t *testing.T) {
	f := scriptedPackFixture(t, writesBundle)
	mustWrite(t, f, passCall("obj-1", 1, "write-code"), plannedOne)

	if got := headOf(t, ranIn(t, f, 0)); got != plannedOne {
		t.Errorf("the write ran on %q, want %q", got, plannedOne)
	}
	if text, ok := measureOn(t, f.srv, passCall("obj-1", 1, "measure"), ""); !ok {
		t.Errorf("the verifier of the pass does not see what the planned write left: %s", text)
	}
}

// Two writes on two branches, then verifiers: one naming the earlier branch
// runs in its tree, one naming the later runs in the later's, and one naming
// none runs in the tree used last, the later's.
func TestPackPlannedBranchAVerifierNamingABranchRunsInThatBranchesTree(t *testing.T) {
	f := scriptedPackFixture(t, writesBundle, nil)
	mustWrite(t, f, passCall("obj-1", 1, "write-one"), plannedOne)
	mustWrite(t, f, passCall("obj-1", 1, "write-two"), plannedTwo)

	if text, ok := measureOn(t, f.srv, passCall("obj-1", 1, "measure-one"), plannedOne); !ok {
		t.Errorf("a verifier naming the earlier branch %s does not see its tree's bundle: %s", plannedOne, text)
	}
	if text, ok := measureOn(t, f.srv, passCall("obj-1", 1, "measure-two"), plannedTwo); ok {
		t.Errorf("a verifier naming %s measured the bundle written on %s: %s", plannedTwo, plannedOne, text)
	}
	if text, ok := measureOn(t, f.srv, passCall("obj-1", 1, "measure-last"), ""); ok {
		t.Errorf("a verifier naming no branch measured %s's bundle, not the tree used last (%s): %s", plannedOne, plannedTwo, text)
	}
}

func TestPackPlannedBranchAVerifierNamingABranchThePassHasNoTreeForMakesNone(t *testing.T) {
	const unseen = "karakuri/phase-39-step-04-never-written"
	f := scriptedPackFixture(t, writesBundle)
	mustWrite(t, f, passCall("obj-1", 1, "write-code"), plannedOne)

	if text, ok := measureOn(t, f.srv, passCall("obj-1", 1, "measure"), unseen); !ok {
		t.Errorf("a verifier naming a branch the pass has no tree for did not run in the tree used last: %s", text)
	}
	if out := gitIn(t, f.repo, "worktree", "list", "--porcelain"); strings.Contains(out, "refs/heads/"+unseen) {
		t.Errorf("a verifier made a tree on %s: %s", unseen, out)
	}
	if localBranch(t, f.repo, unseen) {
		t.Errorf("a verifier made the branch %s", unseen)
	}
}

func TestPackPlannedBranchTwoBranchesOfOnePassGetTwoTrees(t *testing.T) {
	f := scriptedPackFixture(t,
		func(t *testing.T, wt string) { writeWork(t, wt, "one.txt", "uncommitted\n") },
		func(t *testing.T, wt string) {
			if exists(filepath.Join(wt, "one.txt")) {
				t.Errorf("the write on %s sees the uncommitted file of the write on %s", plannedTwo, plannedOne)
			}
			writeWork(t, wt, "two.txt", "uncommitted\n")
		},
	)
	mustWrite(t, f, passCall("obj-1", 1, "write-one"), plannedOne)
	mustWrite(t, f, passCall("obj-1", 1, "write-two"), plannedTwo)

	one, two := ranIn(t, f, 0), ranIn(t, f, 1)
	if one == two {
		t.Fatalf("writes on %s and %s ran in one tree %s", plannedOne, plannedTwo, one)
	}
	if got := headOf(t, one); got != plannedOne {
		t.Errorf("the first tree is on %q, want %q", got, plannedOne)
	}
	if got := headOf(t, two); got != plannedTwo {
		t.Errorf("the second tree is on %q, want %q", got, plannedTwo)
	}
	if exists(filepath.Join(one, "two.txt")) {
		t.Errorf("the tree of %s sees the uncommitted file of %s", plannedOne, plannedTwo)
	}
}

func TestPackPlannedBranchTwoPassesOnOneBranchGetTwoTreesFromOriginsTip(t *testing.T) {
	f := scriptedPackFixture(t,
		func(t *testing.T, wt string) {
			commitIn(t, wt, "pushed.txt")
			gitIn(t, wt, "push", "origin", "HEAD:refs/heads/"+plannedOne)
			writeWork(t, wt, "uncommitted.txt", "pass 1\n")
		},
		func(t *testing.T, wt string) {
			if !exists(filepath.Join(wt, "pushed.txt")) {
				t.Error("the second pass's tree does not start at origin's tip: the first pass's pushed commit is missing")
			}
			if exists(filepath.Join(wt, "uncommitted.txt")) {
				t.Error("the second pass's tree sees the first pass's uncommitted file")
			}
		},
	)
	mustWrite(t, f, passCall("obj-1", 1, "write-code"), plannedOne)
	mustWrite(t, f, passCall("obj-1", 2, "write-code"), plannedOne)

	first, second := ranIn(t, f, 0), ranIn(t, f, 1)
	if first == second {
		t.Fatalf("two passes on %s ran in one tree %s", plannedOne, first)
	}
	if got := headOf(t, second); got != plannedOne {
		t.Errorf("the second pass's tree is on %q, want %q", got, plannedOne)
	}
	if got, want := gitIn(t, second, "rev-parse", "HEAD"), gitIn(t, f.repo, "ls-remote", f.origin, "refs/heads/"+plannedOne); !strings.HasPrefix(want, got) {
		t.Errorf("the second pass's tree starts at %s, want origin's tip (%s)", got, want)
	}
}

func TestPackPlannedBranchPassEndedRemovesEveryTreeOfThePassAndKeepsThePlannedBranches(t *testing.T) {
	f := scriptedPackFixture(t)
	ended := passCall("obj-1", 1, "write-one")
	kept := passCall("obj-1", 2, "write-code")
	mustWrite(t, f, ended, plannedOne)
	mustWrite(t, f, passCall("obj-1", 1, "write-two"), plannedTwo)
	mustWrite(t, f, kept, plannedOne)
	one, two, other := ranIn(t, f, 0), ranIn(t, f, 1), ranIn(t, f, 2)

	if err := f.ws.PassEnded(context.Background(), ended); err != nil {
		t.Fatalf("pass ended: %v", err)
	}
	if !gone(t, one) || !gone(t, two) {
		t.Errorf("pass 1 ended and a tree of it remains: %s gone=%v, %s gone=%v", plannedOne, gone(t, one), plannedTwo, gone(t, two))
	}
	if gone(t, other) {
		t.Error("ending pass 1 removed pass 2's tree")
	}
	for _, b := range []string{plannedOne, plannedTwo} {
		if !localBranch(t, f.repo, b) {
			t.Errorf("the planned branch %s was deleted; only %s/ branches may be", b, packBranchPrefix)
		}
	}
}

func TestPackPlannedBranchObjectiveEndedRemovesEveryTreeOfTheObjective(t *testing.T) {
	f := scriptedPackFixture(t)
	mustWrite(t, f, passCall("obj-1", 1, "write-code"), plannedOne)
	mustWrite(t, f, passCall("obj-1", 2, "write-code"), plannedTwo)
	mustWrite(t, f, passCall("obj-2", 1, "write-code"), plannedOne)
	p1, p2, other := ranIn(t, f, 0), ranIn(t, f, 1), ranIn(t, f, 2)

	if err := f.ws.ObjectiveEnded(context.Background(), passCall("obj-1", 0, "")); err != nil {
		t.Fatalf("objective ended: %v", err)
	}
	if !gone(t, p1) || !gone(t, p2) {
		t.Errorf("objective obj-1 ended and a planned-branch tree remains: pass 1 gone=%v, pass 2 gone=%v", gone(t, p1), gone(t, p2))
	}
	if gone(t, other) {
		t.Error("ending objective obj-1 removed objective obj-2's tree")
	}
	for _, b := range []string{plannedOne, plannedTwo} {
		if !localBranch(t, f.repo, b) {
			t.Errorf("the planned branch %s was deleted", b)
		}
	}
}

func TestPackPlannedBranchALeftoverPlannedTreeOfAnEarlierProcessExpiresByAge(t *testing.T) {
	f := scriptedPackFixture(t, func(t *testing.T, wt string) { commitIn(t, wt, "work.txt") })
	mustWrite(t, f, passCall("obj-1", 1, "write-code"), plannedOne)
	left := ranIn(t, f, 0)
	if got := headOf(t, left); got != plannedOne {
		t.Fatalf("the earlier process's write ran on %q, want %q", got, plannedOne)
	}

	clock := &packClock{t: time.Now().Add(workspaceAgeBound + time.Minute)}
	later := NewWorkspaces(f.repo, workspaceAgeBound, clock.now)
	if err := later.Expire(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !gone(t, left) {
		t.Fatalf("a planned-branch tree an earlier process left, older than %s, is still on disk", workspaceAgeBound)
	}
	if out := gitIn(t, f.repo, "worktree", "list", "--porcelain"); strings.Contains(out, left) {
		t.Errorf("git still lists the expired leftover: %s", out)
	}
	if !localBranch(t, f.repo, plannedOne) {
		t.Errorf("expiry deleted the planned branch %s; only %s/ branches may be", plannedOne, packBranchPrefix)
	}
	if out := gitIn(t, f.repo, "branch", "--list", packBranchPrefix+"/*"); out != "" {
		t.Errorf("a %s/ branch of the expired leftover survives: %s", packBranchPrefix, out)
	}
}

func TestPackPlannedBranchOutsideKarakuriOrMainFailsBeforeTheAgentRuns(t *testing.T) {
	for _, branch := range []string{"main", "feature/other", packBranchPrefix + "/obj-1/someone-elses"} {
		t.Run(branch, func(t *testing.T) {
			f := scriptedPackFixture(t)
			res, err := f.srv.CallTool(context.Background(), passCall("obj-1", 1, "write-code"), "software.act.write_code", writeOn(branch))
			if err == nil && res.Success {
				t.Fatalf("a write planned on %q succeeded", branch)
			}
			said := res.Error
			if err != nil {
				said = err.Error()
			}
			if !strings.Contains(said, branch) {
				t.Errorf("the failure does not name the branch %q: %q", branch, said)
			}
			if n := len(f.agent.delegations()); n != 0 {
				t.Errorf("the coding agent ran %d times for a write planned on %q", n, branch)
			}
		})
	}
}

func TestPackPlannedBranchTheResultNamesNoPathAndNoPlannedBranch(t *testing.T) {
	f := scriptedPackFixture(t, func(t *testing.T, wt string) { writeWork(t, wt, "feature.go", "package feature\n") })
	res := mustWrite(t, f, passCall("obj-1", 1, "write-code"), plannedOne)
	wt := ranIn(t, f, 0)

	for _, key := range []string{"workdir", "worktree_path", "worktree", "workspace", "path", "planned_branch"} {
		if _, ok := res.StateDelta[key]; ok {
			t.Errorf("the result's state carries %q", key)
		}
	}
	text := fmt.Sprintf("%+v", res)
	for _, ref := range []string{wt, f.repo, filepath.Join(f.repo, packWorktreeBase)} {
		if strings.Contains(text, ref) {
			t.Errorf("the result names the pack's filesystem %q: %s", ref, text)
		}
	}
	if strings.Contains(text, "planned_branch") {
		t.Errorf("the result carries planned_branch: %s", text)
	}
}

// recordingForge is a forge that records the pull requests it is asked to open.
type recordingForge struct {
	*vcStub
	mu     sync.Mutex
	opened []versioncontrol.PullRequest
}

func (r *recordingForge) CreatePR(_ context.Context, pr versioncontrol.PullRequest) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.opened = append(r.opened, pr)
	return "https://forge.invalid/pr/1", nil
}

func TestPackPlannedBranchCreatePROpensFromThePlannedBranchAndItsTree(t *testing.T) {
	f := scriptedPackFixture(t, func(t *testing.T, wt string) {
		commitIn(t, wt, "step.txt")
		gitIn(t, wt, "push", "origin", "HEAD:refs/heads/"+plannedOne)
	})
	forge := &recordingForge{vcStub: &vcStub{}}
	reg := tools.NewRegistry()
	reg.CLIAgents.Set("agent", "stub", f.agent)
	reg.VC.Set("forge", "stub", forge)
	srv := NewWithTools(reg).MCPServer(func(context.Context, domain.CallContract) map[string]string {
		return map[string]string{"cli_agents": "agent", "versioncontrol": "forge"}
	}).WithWorkspaces(f.ws)

	write, err := srv.CallTool(context.Background(), passCall("obj-1", 1, "write-code"), "software.act.write_code", writeOn(plannedOne))
	if err != nil || !write.Success {
		t.Fatalf("write_code on %s: err %v, result %+v", plannedOne, err, write)
	}
	res, err := srv.CallTool(context.Background(), passCall("obj-1", 1, "open-pr"), "software.act.create_pr",
		map[string]any{"title": "feat(software): a step", "body": "the step", "branch": plannedOne})
	if err != nil || !res.Success {
		t.Fatalf("create_pr on %s: err %v, result %+v", plannedOne, err, res)
	}
	forge.mu.Lock()
	opened := append([]versioncontrol.PullRequest(nil), forge.opened...)
	forge.mu.Unlock()
	if len(opened) != 1 {
		t.Fatalf("the forge was asked to open %d pull requests, want one", len(opened))
	}
	if opened[0].HeadBranch != plannedOne {
		t.Errorf("the pull request's head is %q, want the planned branch %q", opened[0].HeadBranch, plannedOne)
	}
	wt := filepath.Clean(opened[0].WorktreePath)
	if wt != ranIn(t, f, 0) {
		t.Errorf("create_pr was handed the tree %s, want the planned branch's tree the write ran in %s", wt, ranIn(t, f, 0))
	}
	if wt == "." || wt == "" {
		t.Fatal("create_pr was handed no tree")
	}
	if got := headOf(t, wt); got != plannedOne {
		t.Errorf("create_pr's tree is on %q, want %q", got, plannedOne)
	}
}
