package software

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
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
	commitSHA    = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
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
		return fail(noForgeReason(e.vc), environment.TrustOperator, nil)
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

	pr, delta, trust, refusal, moved := e.reviewedPR(ctx, repo, branch, headSHA)
	if refusal != "" {
		res := fail(refusal, trust, delta)
		res.HeadMoved = moved
		return res
	}
	if workdir != "" {
		// An error from here carries the branch's output or the forge's text, so
		// it is third party whoever opened the pull request.
		refuse := func(msg string) environment.ActionResult {
			return fail(msg, environment.TrustThirdParty, delta)
		}
		runs, files, tested, err := e.runPRBranch(ctx, workdir, repo, pr)
		if err != nil {
			return refuse(err.Error())
		}
		if body == "" {
			body = composeReviewBody(runs, files, tested)
		} else if body, err = appendReviewRuns(body, runs, files, false); err != nil {
			return refuse(err.Error())
		}
	}
	unknown, err := sendWrite(ctx, func() error { return e.publishReview(ctx, repo, pr, body) })
	if err != nil {
		res := fail(err.Error(), environment.TrustThirdParty, delta)
		res.OutcomeUnknown = unknown
		return res
	}
	delta["review_posted"] = true
	return environment.ActionResult{Success: true, Trust: trust, StateDelta: delta}
}

// reviewedPR is the open pull request on branch, which headSHA, when given,
// must be the head of. A refusal that is not empty says why there is none to
// review, and trust is then the refusal's. moved reports that the only reason
// is that headSHA, a full commit SHA, is no longer the head (EB-029).
func (e *gitEnv) reviewedPR(ctx context.Context, repo, branch, headSHA string) (pr versioncontrol.PRSummary, delta map[string]any, trust environment.Trust, refusal string, moved bool) {
	pr, found, err := e.branchPR(ctx, repo, branch, time.Time{})
	if err != nil {
		return pr, nil, environment.TrustThirdParty, "could not list pull requests: " + err.Error(), false
	}
	if !found {
		return pr, nil, environment.TrustOperator, "no open pull request on " + branch, false
	}
	trust = prTrust([]versioncontrol.PRSummary{pr})
	delta = prRef(pr)
	if headSHA != "" && headSHA != pr.HeadSHA {
		// A shortened or mistyped SHA never named a head that could move.
		moved = commitSHA.MatchString(headSHA) && !strings.EqualFold(headSHA, pr.HeadSHA)
		// The current head is the forge's text, so the result carries its trust.
		refusal = fmt.Sprintf("the review is for head %s, but pull request %s is now at %s: review the current head",
			headSHA, pr.ID, pr.HeadSHA)
	}
	return pr, delta, trust, refusal, moved
}

// runPRBranch makes a review's runs in workdir, which must be a clean worktree
// at pr's head. tested reports whether any Go package was touched.
func (e *gitEnv) runPRBranch(ctx context.Context, workdir, repo string, pr versioncontrol.PRSummary) (runs []reviewRunResult, files []string, tested bool, err error) {
	if err := checkReviewWorktree(ctx, workdir, pr.HeadSHA); err != nil {
		return nil, nil, false, fmt.Errorf("the worktree is not the pull request's head: %w", err)
	}
	if files, err = e.vc.ChangedFiles(ctx, repo, pr.ID); err != nil {
		return nil, nil, false, fmt.Errorf("could not read the changed files: %w", err)
	}
	dirs, err := reviewTestDirs(workdir, files)
	if err != nil {
		return nil, nil, false, err
	}
	if runs, err = runReview(ctx, workdir, dirs); err != nil {
		return nil, nil, false, fmt.Errorf("could not run the branch in its worktree: %w", err)
	}
	return runs, files, len(dirs) > 0, nil
}

// publishReview posts body as one comment review on pr's head.
func (e *gitEnv) publishReview(ctx context.Context, repo string, pr versioncontrol.PRSummary, body string) error {
	if err := e.vc.PostReview(ctx, repo, pr.ID, pr.HeadSHA, body, nil); err != nil {
		if errors.Is(err, versioncontrol.ErrUnsupported) {
			return fmt.Errorf("unsupported: the forge cannot post a review: %w", err)
		}
		return fmt.Errorf("could not post the review on pull request %s: %w", pr.ID, err)
	}
	return nil
}
