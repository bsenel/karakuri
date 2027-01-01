package software

// A stream's open pull request that cannot be merged as it stands (Phase 40
// step 6a): it conflicts with main, a check failed at its head, or no check
// was reported at its head noChecksAfter after its last update. Repairing it
// comes first in a pass, before the stream's branches without a pull request.
// A failed check that also fails at main's head is not repaired on the branch
// (step 14d).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// noChecksAfter is how long after a pull request's last update its head may
// have no check before the pull request counts as broken. The conflict on the
// Phase 34 pull request showed itself this way: no checks at all.
const noChecksAfter = 15 * time.Minute

// The reasons that are a fixed text; a failed check's also names the checks.
const (
	reasonConflict = "conflicts with main"
	reasonNoCheck  = "no check reported"
)

// observeUnmergeablePRs writes unmergeable_prs and its planner lines into
// state, for the open pull requests on branches a stream owns. A forge that
// cannot list the pull requests leaves the list out and says why (AGENTS.md
// rule 10): an empty list would tell the planner nothing is broken.
func observeUnmergeablePRs(ctx context.Context, adapter versioncontrol.VersionControlAdapter, repo string, state map[string]any) {
	// A zero since, as in step 6: a conflicting pull request nobody touched
	// lately is exactly the one a window would drop.
	prs, err := adapter.ListPRs(ctx, repo, time.Time{})
	if err != nil {
		state["unmergeable_prs_error"] = err.Error()
		state["unmergeable_prs_lines"] = []string{
			"The stream pull requests that cannot be merged could not be read: " + err.Error() +
				". Do not take this as there being none.",
		}
		return
	}

	listed := []map[string]any{}
	lines := []string{}
	// The branches for which it is not known whether main fails too, and those
	// off the list that the forge did not call mergeable and green either.
	var unknown, unchecked []string
	// Read at the first failed check and kept for this observation only: main
	// moves.
	atMain := sync.OnceValues(func() (mainChecks, error) { return checksAtMain(ctx, adapter, repo) })
	for _, pr := range prs {
		stream := branchStream(pr.HeadBranch)
		if stream == "" {
			continue
		}
		name := fmt.Sprintf("Pull request #%s on branch %s of stream %s", pr.ID, pr.HeadBranch, stream)
		mergeState, mergeErr := adapter.MergeState(ctx, repo, pr.ID)
		reason := ""
		var failed []string
		green := false
		if mergeErr == nil && mergeState == "conflicting" {
			reason = reasonConflict
		} else {
			var checkErr error
			reason, failed, green, checkErr = checkReason(ctx, adapter, repo, pr)
			if checkErr != nil {
				lines = append(lines, fmt.Sprintf("%s: its checks could not be read: %v.", name, checkErr))
			}
		}
		if reason != "" {
			entry := map[string]any{
				"pr": pr.ID, "number": pr.Number, "branch": pr.HeadBranch, "stream": stream, "reason": reason,
			}
			instruction := reasonInstruction(stream, reason)
			if len(failed) > 0 {
				mains, err := atMain()
				var theirs []string
				unsettled := 0
				for _, c := range failed {
					switch {
					case slices.Contains(mains.failing, c):
						theirs = append(theirs, c)
					case !mains.settles(c):
						unsettled++
					}
				}
				// Neither main's nor the branch's own until main has settled
				// the rest: a handover for main's failure stays as it is.
				if err != nil || (unsettled > 0 && len(theirs)+unsettled == len(failed)) {
					unknown = append(unknown, pr.HeadBranch)
				}
				switch {
				case err != nil:
					instruction += fmt.Sprintf("; whether main fails too is not known (%v)", err)
				case len(theirs) == len(failed):
					entry["main_defect"], entry["failed_checks"] = true, failed
					// Worded to agree with mainDefectRule.
					instruction = "main's defect, as it fails at main's head too: do not repair it on that branch and do not merge in main for it; " +
						mainDefectAction(stream) + ", " + strings.Join(failed, ", ")
				case len(theirs) > 0:
					instruction += "; of these, main's defect, failing at main's head too and not repaired on this branch: " + strings.Join(theirs, ", ")
				}
			}
			listed = append(listed, entry)
			lines = append(lines, fmt.Sprintf("%s %s: %s.", name, reason, instruction))
			continue
		}
		// Off the list is repaired only if the forge said so (AGENTS.md rule 10).
		if mergeErr != nil || mergeState != "clean" || !green {
			unchecked = append(unchecked, pr.HeadBranch)
		}
		// Neither listed nor called mergeable: the forge did not say.
		if mergeErr != nil {
			lines = append(lines, fmt.Sprintf("%s: whether it can be merged is not known (%v).", name, mergeErr))
		} else if mergeState != "clean" {
			lines = append(lines, fmt.Sprintf("%s: whether it can be merged is not known yet; the forge is still computing it.", name))
		}
	}
	state["unmergeable_prs"] = listed
	state["unmergeable_prs_lines"] = lines
	state["unmergeable_prs_main_unknown"] = unknown
	state["unmergeable_prs_unchecked"] = unchecked
}

// checkReason is why the checks at pr's head keep it from being merged: a
// failed check, by name, which it also returns, or no check at all
// noChecksAfter after its last update. "" when the checks do not stand in the
// way. green says that there are checks and that each one finished and none
// failed or was stopped.
func checkReason(ctx context.Context, adapter versioncontrol.VersionControlAdapter, repo string, pr versioncontrol.PRSummary) (reason string, failed []string, green bool, err error) {
	checks, err := adapter.ListChecks(ctx, repo, pr.HeadSHA)
	if err != nil {
		return "", nil, false, err
	}
	runs := versioncontrol.LatestRuns(atHead(checks, pr.HeadSHA))
	failing, pending, notRun, _, _ := sortChecks(runs)
	if len(failing) > 0 {
		return "check failed: " + strings.Join(failing, ", "), failing, false, nil
	}
	if len(runs) == 0 && time.Since(pr.UpdatedAt) > noChecksAfter {
		return reasonNoCheck, nil, false, nil
	}
	return "", nil, len(runs) > 0 && len(pending)+len(notRun) == 0, nil
}

// mainChecks is what the newest run of each check at main's head says.
type mainChecks struct {
	// failing names the checks that failed there, passed those that passed.
	failing, passed []string
	// listed names every check with a run there.
	listed []string
	// unfinished says that one of those runs has not finished.
	unfinished bool
}

// settles says whether main's head has a result for check: a run of it that
// passed or failed, or no run of it once the runs listed there, at least one,
// have all finished, as for a check only branches run. A job is listed only
// once the jobs it needs have finished, and reads skipped when one failed, so
// neither absence before then nor a skipped, cancelled or unapproved run shows
// anything.
func (m mainChecks) settles(check string) bool {
	if slices.Contains(m.listed, check) {
		return slices.Contains(m.failing, check) || slices.Contains(m.passed, check)
	}
	return len(m.listed) > 0 && !m.unfinished
}

// checksAtMain reads them. A main that cannot be read is an error, never a main
// that passes (AGENTS.md rule 10). Only the head is read: the forge leaves out
// a check's earlier runs at one commit.
func checksAtMain(ctx context.Context, adapter versioncontrol.VersionControlAdapter, repo string) (mainChecks, error) {
	// A prefix, so "main-old" comes too.
	branches, err := adapter.ListBranches(ctx, repo, "main")
	if err != nil {
		return mainChecks{}, err
	}
	i := slices.IndexFunc(branches, func(b versioncontrol.Branch) bool { return b.Name == "main" })
	if i < 0 {
		return mainChecks{}, errors.New("the forge lists no branch main")
	}
	checks, err := adapter.ListChecks(ctx, repo, branches[i].SHA)
	if err != nil {
		return mainChecks{}, err
	}
	runs := versioncontrol.LatestRuns(atHead(checks, branches[i].SHA))
	failing, pending, _, nonBlocking, green := sortChecks(runs)
	m := mainChecks{failing: failing, passed: green, unfinished: len(pending) > 0}
	for _, c := range runs {
		m.listed = append(m.listed, c.Name)
		// sortChecks puts neutral, which ran, beside skipped, which did not.
		if c.Conclusion == "neutral" && slices.Contains(nonBlocking, c.Name) {
			m.passed = append(m.passed, c.Name)
		}
	}
	return m, nil
}

// repairsFailedChecks says whether a stream may repair a failed check on its
// own pull requests instead of only reporting it (EB-017). The owner allowed it
// for the delivery stream on 2027-01-01.
func repairsFailedChecks(stream string) bool { return stream == roadmapDeliveryTemplateID }

// failedCheckRepair is how such a stream repairs one. The constraint and the
// remedy both hold it, so they cannot drift apart.
const failedCheckRepair = "one software.act.write_code action with params.branch set to the listed branch whose task is to read the failing job's log at the head, " +
	"fix the cause on that branch, in the code or in the test, whichever is wrong, run again what failed, and push without rebase or force-push. " +
	"Never skip, delete or weaken a test or a check to make it pass. " +
	"A failure inherited from an earlier group's branch is fixed on that earlier branch, which is then merged into each later one. " +
	"A cause that is not on the stream's own branches, or a fix that needs more than the stream's limits allow, " +
	"is not repaired: report it to the owner as a blocker, with the failing job's name and the first error line of its log"

// mainDefectAction is what becomes of a failed check of main's own on a pull
// request of stream. Only the delivery stream's refs are handed over to the
// backlog (ComputeDeliveryWork); any other stream has to tell the owner. The
// planner line, the constraint and the remedy all take it from here.
func mainDefectAction(stream string) string {
	if stream == roadmapDeliveryTemplateID {
		return "it is handed over to the backlog with the job's name"
	}
	return "report it to the owner as a blocker with the job's name"
}

// mainDefectRule is what the constraint and the remedy of stream say of a
// failed check that the planner line gives as main's.
func mainDefectRule(stream string) string {
	return "A failed check that the line calls main's defect is main's own: it is not repaired on the branch, " +
		"main is not merged in for it, and " + mainDefectAction(stream) + ". "
}

// reasonInstruction is what the planner line says to do for reason on a pull
// request of stream. It agrees with the stream's unmergeable-prs constraint and
// its unmergeable_pr remedy, which are rendered into the same prompt.
func reasonInstruction(stream, reason string) string {
	switch reason {
	case reasonConflict:
		return "repair it before any other work"
	case reasonNoCheck:
		return "merge main into the branch once; if the checks are still missing after it, report it to the owner as a blocker"
	default:
		if repairsFailedChecks(stream) {
			return "read the failing job's log and fix the cause on that branch before any new work, as the unmergeable-prs constraint says"
		}
		return "do not repair it and do not merge main for it; report it to the owner as a blocker"
	}
}

// unmergeablePRsConstraint tells a stream's planner to repair its unmergeable
// pull requests first, before branchesWithoutPRConstraint. The repair it names
// is a coding action on the stream's own branch, which branchConstraint already
// holds to that branch with no merge tool and no unrestricted shell, so it never
// asks for a force push, a rebase or main.
// It is shared by the streams other than delivery, which "" stands for.
var unmergeablePRsConstraint = unmergeablePRsRule("",
	"A conflict that cannot keep both sides, a failed check, or checks still missing after a clean merge is reported as a blocker, not a guess. ")

// repairingUnmergeablePRsConstraint is the same rule for a stream that
// repairsFailedChecks.
var repairingUnmergeablePRsConstraint = unmergeablePRsRule(roadmapDeliveryTemplateID,
	"For a pull request with a failed check: "+failedCheckRepair+". "+
		"A conflict that cannot keep both sides, or checks still missing after a clean merge, is reported as a blocker, not a guess. ")

// unmergeablePRsRule is the unmergeable-prs constraint of stream; rest says
// what happens to a pull request that merging main does not repair.
func unmergeablePRsRule(stream, rest string) objective.Constraint {
	return objective.Constraint{
		ID: "unmergeable-prs",
		Description: "The git observation's unmergeable_prs lists open pull requests that cannot be merged as they stand, each with its branch, its stream and the reason. " +
			"The plan repairs each one of this stream first, before any other work, including the branches in branches_without_pr: " +
			"the exception is that a pull request the pass is told is set aside is not repaired until it is taken up again. " +
			"Otherwise, " +
			"for a pull request that conflicts with main, one software.act.write_code action with params.branch set to the listed branch whose task is to merge main into the branch keeping both sides, " +
			"never rebase and never force-push, rerun the tests of what the merge touched, and push the merge commit to that branch; the pull request itself is left for a human to merge. " +
			mainDefectRule(stream) + rest +
			"When unmergeable_prs_error is set instead, the pass reports that it could not see the pull requests and does not treat the list as empty.",
		Hard: true,
	}
}
