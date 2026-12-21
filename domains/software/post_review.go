package software

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// CapPostReview posts one comment review on the open pull request on
// params.branch (Phase 40 step 11).
const CapPostReview capability.CapabilityID = "software.act.post_review"

var (
	reviewRan    = regexp.MustCompile(`(?i)what was run`)
	reviewNotRan = regexp.MustCompile(`(?i)what was not run`)
)

// postReview posts params.body, or a body composed from runs in params.workdir,
// as one comment review on the commit the pull request heads. With
// params.workdir, which must be a clean worktree at that commit, the branch is
// run before anything is posted. A review that does not
// say both what it ran and what it did not is refused before anything is read
// from the forge, so a reader never mistakes a partial check for a full one.
// A given params.body needs params.head_sha, the commit it was written for, and
// a head_sha that is not the pull request's current head posts nothing.
func (e *gitEnv) postReview(ctx context.Context, a environment.Action) environment.ActionResult {
	fail := func(msg string, trust environment.Trust, delta map[string]any) environment.ActionResult {
		return environment.ActionResult{Success: false, Trust: trust, StateDelta: delta,
			Error: fmt.Sprintf("%s: %s", CapPostReview, msg)}
	}
	if e.vc == nil || !e.vc.Active() {
		return fail("no version control instance is bound", environment.TrustOperator, nil)
	}
	branch := asString(a.Params, "branch")
	if branch == "" {
		return fail("needs the pull request's branch: pass params.branch", environment.TrustOperator, nil)
	}
	body := asString(a.Params, "body")
	headSHA := asString(a.Params, "head_sha")
	if body != "" && headSHA == "" {
		return fail("a given body needs the commit it was written for: pass params.head_sha", environment.TrustOperator, nil)
	}
	workdir := asString(a.Params, "workdir")
	// A body that will be composed has both sections by construction.
	if body != "" || workdir == "" {
		if !reviewRan.MatchString(body) {
			return fail(`the review has no "What was run" section`, environment.TrustOperator, nil)
		}
		if !reviewNotRan.MatchString(body) {
			return fail(`the review has no "What was not run" section`, environment.TrustOperator, nil)
		}
	}
	repo := asString(a.Params, "repo")

	pr, found, err := e.branchPR(ctx, repo, branch, time.Time{})
	if err != nil {
		return fail("could not list pull requests: "+err.Error(), environment.TrustThirdParty, nil)
	}
	if !found {
		return fail("no open pull request on "+branch, environment.TrustOperator, nil)
	}
	trust := prTrust([]versioncontrol.PRSummary{pr})
	delta := prRef(pr)
	if headSHA != "" && headSHA != pr.HeadSHA {
		// The current head is the forge's text, so the result carries its trust.
		return fail(fmt.Sprintf("the review is for head %s, but pull request %s is now at %s: review the current head",
			headSHA, pr.ID, pr.HeadSHA), trust, delta)
	}
	if workdir != "" {
		// An error from here carries the branch's output or the forge's text, so
		// it is third party whoever opened the pull request.
		refuse := func(msg string) environment.ActionResult {
			return fail(msg, environment.TrustThirdParty, delta)
		}
		if err := checkReviewWorktree(ctx, workdir, pr.HeadSHA); err != nil {
			return refuse("the worktree is not the pull request's head: " + err.Error())
		}
		files, err := e.vc.ChangedFiles(ctx, repo, pr.ID)
		if err != nil {
			return refuse("could not read the changed files: " + err.Error())
		}
		dirs, err := reviewTestDirs(workdir, files)
		if err != nil {
			return refuse(err.Error())
		}
		runs, err := runReview(ctx, workdir, dirs)
		if err != nil {
			return refuse("could not run the branch in its worktree: " + err.Error())
		}
		if body == "" {
			body = composeReviewBody(runs, files, len(dirs) > 0)
		} else if body, err = appendReviewRuns(body, runs, files); err != nil {
			return refuse(err.Error())
		}
	}
	if err := e.vc.PostReview(ctx, repo, pr.ID, pr.HeadSHA, body, nil); err != nil {
		if errors.Is(err, versioncontrol.ErrUnsupported) {
			return fail("unsupported: the forge cannot post a review: "+err.Error(), environment.TrustThirdParty, delta)
		}
		return fail("could not post the review on pull request "+pr.ID+": "+err.Error(), environment.TrustThirdParty, delta)
	}
	delta["review_posted"] = true
	return environment.ActionResult{Success: true, Trust: trust, StateDelta: delta}
}
