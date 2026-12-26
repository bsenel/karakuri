package software

// EB-018 slice 3: post_review makes its runs only in a worktree, and the plan
// cannot name one, so the pack's server has to hand it the keeper's tree of the
// call's objective, pass and branch. post_review writes nothing, so it is not
// one of fileWritingTools, and its tree must leave a delivery's alone.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/platform/tools"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// reviewPack is the pack's server with a fake forge bound and a real origin
// whose streamBranch is one pull request on runsBase.
type reviewPack struct {
	packActingFixture
	forge  *fakeForge
	author string // a clone of origin standing for whoever pushed the branch
	tip    string // origin's tip of streamBranch
	goLog  string
}

func newReviewPack(t *testing.T) *reviewPack {
	t.Helper()
	f := newPackActingFixture(t, nil)
	author := filepath.Join(t.TempDir(), "author")
	gitIn(t, filepath.Dir(author), "clone", f.origin, author)
	for name, content := range runsBase {
		writeWork(t, author, name, content)
	}
	gitIn(t, author, "add", ".")
	gitIn(t, author, "commit", "-m", "module")
	gitIn(t, author, "push", "origin", "HEAD:refs/heads/main")
	gitIn(t, author, "checkout", "-b", streamBranch)

	pr := draftPR("body")
	forge := &fakeForge{prs: []versioncontrol.PRSummary{pr}, files: []string{"lib/lib.go"}}
	p := &reviewPack{packActingFixture: f, forge: forge, author: author}
	p.push(t, libChange["lib/lib.go"])

	reg := tools.NewRegistry()
	reg.VC.Set("forge", "stub", forge)
	reg.CLIAgents.Set("agent", "stub", f.agent)
	bindings := func(context.Context, domain.CallContract) map[string]string {
		return map[string]string{"versioncontrol": "forge", "cli_agents": "agent"}
	}
	p.srv = NewWithTools(reg).MCPServer(bindings).WithWorkspaces(f.ws).WithCredentials(f.creds)
	p.goLog = recordGoWhere(t)
	return p
}

// push commits content as lib/lib.go on streamBranch and pushes it, which the
// forge then reports as the pull request's head.
func (p *reviewPack) push(t *testing.T, content string) {
	t.Helper()
	writeWork(t, p.author, "lib/lib.go", content)
	gitIn(t, p.author, "add", "lib/lib.go")
	gitIn(t, p.author, "commit", "-m", "change")
	gitIn(t, p.author, "push", "origin", streamBranch)
	p.tip = gitIn(t, p.author, "rev-parse", "HEAD")
	p.forge.prs[0].HeadSHA = p.tip
}

// recordGoWhere puts a go on PATH that logs where it ran, the HEAD there and
// its arguments, and runs the real one.
func recordGoWhere(t *testing.T) string {
	t.Helper()
	pinGoEnv(t) // or a run's HOME asks the shim for them, and that is logged
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "go.log")
	script := "#!/bin/sh\necho \"$(pwd -P)|$(git rev-parse HEAD)|$*\" >> '" + log + "'\nexec '" + realGo + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte(script), 0o700); err != nil { // #nosec G306 -- it has to be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

type goRun struct{ dir, head, args string }

func (p *reviewPack) runs(t *testing.T) []goRun {
	t.Helper()
	b, err := os.ReadFile(p.goLog)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var runs []goRun
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		parts := strings.SplitN(line, "|", 3)
		if len(parts) != 3 {
			t.Fatalf("unreadable go log line %q", line)
		}
		runs = append(runs, goRun{parts[0], parts[1], parts[2]})
	}
	return runs
}

// review calls post_review as the reviewer's plan does: the branch and the
// listed head, no body, and whatever extra adds.
func (p *reviewPack) review(call domain.CallContract, extra map[string]any) (environment.ActionResult, error) {
	params := map[string]any{"branch": streamBranch, "head_sha": p.tip}
	for k, v := range extra {
		params[k] = v
	}
	return p.act(call, CapPostReview, params)
}

func (p *reviewPack) mustReview(t *testing.T, call domain.CallContract, extra map[string]any) environment.ActionResult {
	t.Helper()
	res, err := p.review(call, extra)
	if err != nil {
		t.Fatalf("post_review through the pack's server: %v", err)
	}
	if !res.Success {
		t.Fatalf("post_review through the pack's server failed: %s", res.Error)
	}
	if len(p.forge.reviews) != 1 {
		t.Fatalf("posted %d review(s), want one", len(p.forge.reviews))
	}
	if got := p.forge.reviews[0].commitID; got != p.tip {
		t.Errorf("review is on commit %s, want origin's tip %s", got, p.tip)
	}
	return res
}

// reviewTree is where the keeper holds the call's tree on streamBranch.
func (p *reviewPack) reviewTree(t *testing.T, call domain.CallContract) string {
	t.Helper()
	repo, err := filepath.EvalSymlinks(p.repo)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(repo, packWorktreeBase, call.ObjectiveID, plannedKey(worktreeKey(call), streamBranch))
}

// ranOnlyIn requires the build and the tests to have run, every go command in
// dir with origin's tip checked out.
func (p *reviewPack) ranOnlyIn(t *testing.T, dir string) {
	t.Helper()
	ran := map[string]bool{}
	for _, r := range p.runs(t) {
		ran[r.args] = true
		if r.dir != dir {
			t.Errorf("go %s ran in %s, want the keeper's tree %s", r.args, r.dir, dir)
		}
		if r.head != p.tip {
			t.Errorf("go %s ran at %s, want origin's tip %s", r.args, r.head, p.tip)
		}
	}
	for _, args := range []string{"build ./...", "test -count=1 ./lib"} {
		if !ran[args] {
			t.Errorf("no run of go %s before the review was posted", args)
		}
	}
}

// decoyTree is a clean checkout of the head outside the keeper, which the
// action would accept if it were handed it.
func (p *reviewPack) decoyTree(t *testing.T) string {
	t.Helper()
	decoy := filepath.Join(t.TempDir(), "decoy")
	gitIn(t, filepath.Dir(decoy), "clone", "-b", streamBranch, p.origin, decoy)
	return decoy
}

func TestPackReviewRunsInTheKeepersTreeAtOriginsTip(t *testing.T) {
	p := newReviewPack(t)
	// The pack's clone holds a local copy of the branch that is behind.
	gitIn(t, p.repo, "fetch", "origin")
	gitIn(t, p.repo, "branch", streamBranch, "origin/"+streamBranch)
	p.push(t, "package lib\n\n// Two is still two.\nfunc Two() int { return 2 }\n")

	call := passCall("obj-review", 1, "post-review")
	p.mustReview(t, call, nil)
	p.ranOnlyIn(t, p.reviewTree(t, call))
}

func TestPackReviewNeverUsesAWorkdirThePlanPasses(t *testing.T) {
	p := newReviewPack(t)
	decoy := p.decoyTree(t)
	call := passCall("obj-review", 1, "post-review")

	p.mustReview(t, call, map[string]any{"workdir": decoy})
	p.ranOnlyIn(t, p.reviewTree(t, call))
}

// refusedReview requires the call to fail with nothing run or posted.
func (p *reviewPack) refusedReview(t *testing.T, res environment.ActionResult, err error) {
	t.Helper()
	if err == nil && res.Success {
		t.Error("post_review succeeded, want it to fail")
	}
	if n := len(p.forge.reviews); n != 0 {
		t.Errorf("posted %d review(s), want none", n)
	}
	if runs := p.runs(t); len(runs) != 0 {
		t.Errorf("go commands run = %+v, want none", runs)
	}
}

func TestPackReviewWithNoBranchPostsNothing(t *testing.T) {
	p := newReviewPack(t)
	res, err := p.act(passCall("obj-review", 1, "post-review"), CapPostReview, map[string]any{
		"head_sha": p.tip, "body": cleanReview, "workdir": p.decoyTree(t),
	})
	p.refusedReview(t, res, err)
}

func TestPackReviewWithNoKeeperPostsNothing(t *testing.T) {
	for name, extra := range map[string]func(t *testing.T, p *reviewPack) map[string]any{
		"a body and no workdir": func(*testing.T, *reviewPack) map[string]any {
			return map[string]any{"body": cleanReview}
		},
		"a workdir of the plan's": func(t *testing.T, p *reviewPack) map[string]any {
			return map[string]any{"workdir": p.decoyTree(t)}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newReviewPack(t)
			p.srv.workspaces = nil
			res, err := p.review(passCall("obj-review", 1, "post-review"), extra(t, p))
			p.refusedReview(t, res, err)
		})
	}
}

func TestPackReviewReturnsNoPathOfThePacks(t *testing.T) {
	for name, tc := range map[string]struct {
		extra map[string]any
		ok    bool
	}{
		"posted": {ok: true},
		// Refused after the runs, for leaving the changed files unnamed.
		"refused after the runs": {extra: map[string]any{"body": givenReview("Looks fine.")}},
	} {
		t.Run(name, func(t *testing.T) {
			p := newReviewPack(t)
			call := passCall("obj-review", 1, "post-review")
			res, err := p.review(call, tc.extra)
			if err != nil {
				t.Fatalf("post_review through the pack's server: %v", err)
			}
			if res.Success != tc.ok {
				t.Fatalf("Success = %v (error %q), want %v", res.Success, res.Error, tc.ok)
			}
			// Not vacuous: there was a tree of the pack to name.
			if len(p.runs(t)) == 0 {
				t.Fatal("nothing ran, so no tree of the pack was used")
			}
			for _, key := range []string{"workdir", "worktree_path", "worktree", "workspace", "path"} {
				if _, ok := res.StateDelta[key]; ok {
					t.Errorf("the result's state carries %q, a workspace reference the orchestrator would hold", key)
				}
			}
			text := fmt.Sprintf("%+v", res)
			for _, ref := range []string{p.reviewTree(t, call), p.repo, filepath.Join(p.repo, packWorktreeBase)} {
				if strings.Contains(text, ref) {
					t.Errorf("the result names the pack's filesystem %q: %s", ref, text)
				}
			}
		})
	}
}

func TestPackReviewIsNotAWrite(t *testing.T) {
	declared := false
	for _, c := range New().Capabilities() {
		if c.ID != CapPostReview {
			continue
		}
		declared = true
		if c.Writes {
			t.Errorf("%s: Writes = true, want false", c.ID)
		}
	}
	if !declared {
		t.Fatalf("the pack declares no %s", CapPostReview)
	}
	if fileWritingTools[CapPostReview] {
		t.Errorf("%s is in fileWritingTools", CapPostReview)
	}
}

// A delivery holds the branch under review with work it has not pushed; the
// review reads origin's tip and leaves that tree as it was.
func TestPackReviewDoesNotDisturbADeliveryOnTheSameBranch(t *testing.T) {
	p := newReviewPack(t)
	delivery := passCall("obj-delivery", 1, "write-code")
	mustWrite(t, p.packActingFixture, delivery, streamBranch)
	held := ranIn(t, p.packActingFixture, 0)
	local := commitIn(t, held, "local.txt")
	writeWork(t, held, "pending.txt", "uncommitted\n")
	status := gitIn(t, held, "status", "--porcelain")

	call := passCall("obj-review", 1, "post-review")
	p.mustReview(t, call, nil)
	p.ranOnlyIn(t, p.reviewTree(t, call))

	untouched := func(when string) {
		t.Helper()
		if got := gitIn(t, held, "rev-parse", "HEAD"); got != local {
			t.Errorf("%s: the delivery's HEAD = %s, want its unpushed commit %s", when, got, local)
		}
		if got := headOf(t, held); got != streamBranch {
			t.Errorf("%s: the delivery's tree is on %q, want %q", when, got, streamBranch)
		}
		if got := gitIn(t, held, "status", "--porcelain"); got != status {
			t.Errorf("%s: the delivery's status = %q, want %q", when, got, status)
		}
		for _, name := range []string{"local.txt", "pending.txt"} {
			if !exists(filepath.Join(held, name)) {
				t.Errorf("%s: the delivery's tree lost %s", when, name)
			}
		}
	}
	untouched("after the review")
	if err := p.ws.PassEnded(context.Background(), call); err != nil {
		t.Fatalf("end the review pass: %v", err)
	}
	untouched("after the review pass ended")
}

func TestPackReviewPlannerIsToldTheActionMakesTheRuns(t *testing.T) {
	var desc string
	for _, c := range reviewTemplate(t).Constraints {
		if c.ID == "prs-without-review" {
			desc = strings.ToLower(c.Description)
		}
	}
	for what, any := range map[string][]string{
		"one action per listed pull request": {"one software.act.post_review"},
		"params.branch":                      {"params.branch"},
		"params.head_sha":                    {"params.head_sha"},
		"copied from the listing":            {"copied", "copy"},
		"params.body":                        {"params.body"},
		"body left out":                      {"leave params.body", "params.body out", "params.body left out", "no params.body", "omit params.body", "without params.body"},
		"the action makes the runs":          {"makes the runs", "runs the branch", "runs itself", "does the runs"},
	} {
		found := false
		for _, want := range any {
			found = found || strings.Contains(desc, want)
		}
		if !found {
			t.Errorf("the prs-without-review constraint does not say %s (one of %q):\n%s", what, any, desc)
		}
	}
}

// Nothing unreviewed: the list is empty, no planner line asks for a review, and
// the constraint asks only for the listed pull requests.
func TestPackReviewPlannerReviewsNothingOnAnEmptyList(t *testing.T) {
	state := observeReviewForge(t, &reviewForge{}).State
	if got := prsWithoutReview(t, state); len(got) != 0 {
		t.Errorf("prs_without_review = %+v, want none", got)
	}
	if lines := prReviewLines(t, state); len(lines) != 0 {
		t.Errorf("prs_without_review_lines = %q, want none", lines)
	}
	for _, c := range reviewTemplate(t).Constraints {
		if c.ID == "prs-without-review" && !strings.Contains(c.Description, "pull requests listed") {
			t.Errorf("the constraint does not limit the review to the pull requests listed:\n%s", c.Description)
		}
	}
}
