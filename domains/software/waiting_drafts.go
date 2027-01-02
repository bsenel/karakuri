package software

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// waitingDraftAfter is how old a draft's newest commit has to be before the
// draft counts as waiting for a person (EB-027). The daily streams come back to
// a draft only once a day, so a shorter limit would list a draft that is merely
// between two passes. The four drafts seen on 2027-01-01 had been open since
// 2026-12-27 or 2026-12-28. No distribution of normal waits was measured, so 36
// hours is a first guess.
//
// The newest commit's time is read from CompareCommits, whose GitHub adapter
// fills Date with the author's date, not the committer's: a rebase alone does
// not make a draft look new.
const waitingDraftAfter = 36 * time.Hour

// waitingItemRunes is how much of one line of the reason is kept.
const waitingItemRunes = 200

// WaitingDraft reports whether pr is a draft that waits for a person, since when
// (its newest commit) and for what. It does when its head is in this repository,
// it is not stacked on another of the open pull requests, its head has a green
// check and none failing, pending or not run, and its newest commit is
// waitingDraftAfter old at now. A pull request from a fork is no stream's draft,
// and its branch name is the fork's own, so it neither waits nor stacks another.
// The forge is asked nothing about a pull request that is ready, from a fork or
// stacked, and a read that fails is an error, never "not waiting".
func WaitingDraft(ctx context.Context, vc versioncontrol.VersionControlAdapter, repo string, pr versioncontrol.PRSummary,
	open []versioncontrol.PRSummary, now time.Time) (since time.Time, reason string, waiting bool, err error) {
	stacked := slices.ContainsFunc(open, func(o versioncontrol.PRSummary) bool {
		return o.ID != pr.ID && !o.FromFork && o.HeadBranch == pr.BaseBranch
	})
	if !pr.Draft || pr.FromFork || stacked {
		return time.Time{}, "", false, nil
	}
	checks, err := vc.ListChecks(ctx, repo, pr.HeadSHA)
	if err != nil {
		return time.Time{}, "", false, fmt.Errorf("list checks at #%s's head %s: %w", pr.ID, pr.HeadSHA, err)
	}
	if ciGreenState(atHead(checks, pr.HeadSHA)) != objective.CriterionMet {
		return time.Time{}, "", false, nil
	}
	commits, err := vc.CompareCommits(ctx, repo, pr.BaseBranch, pr.HeadSHA)
	if err != nil {
		return time.Time{}, "", false, fmt.Errorf("list commits of #%s: %w", pr.ID, err)
	}
	for _, c := range commits {
		if c.Date.After(since) {
			since = c.Date
		}
	}
	// No commit since the base is no proposal to wait on.
	if since.IsZero() || now.Sub(since) < waitingDraftAfter {
		return time.Time{}, "", false, nil
	}
	return since, waitingReason(pr.Body), true, nil
}

// waitingReason is the one line that says what a waiting draft's body still asks
// for.
func waitingReason(body string) string {
	items, unticked := checklist(body)
	switch {
	case items == 0:
		return "the body has no checklist, which mark_ready refuses"
	case len(unticked) == 0:
		return "every item is ticked and every check is green, and it is still a draft"
	}
	for i, item := range unticked {
		if unticked[i] = WaitingLine(item); unticked[i] == "" {
			// An unfilled template box still holds the draft.
			unticked[i] = "an unticked item without text"
		}
	}
	return strings.Join(unticked, "; ")
}

// WaitingLine is text as one line of a waiting draft's reason: its whitespace
// flattened and cut to a fixed length.
func WaitingLine(text string) string {
	return truncateRunes(strings.Join(strings.Fields(text), " "), waitingItemRunes)
}

// waitingCauseRunes is how much of a failed read or call is kept. A forge's
// error puts the request before the status and the message, which for GitHub
// is already more than waitingItemRunes.
const waitingCauseRunes = 1000

// WaitingCause is WaitingLine for a reason that ends in an error, cut late
// enough to keep the error.
func WaitingCause(text string) string {
	return truncateRunes(strings.Join(strings.Fields(text), " "), waitingCauseRunes)
}

// ChecklistComplete reports whether body's checklist has items and all of them
// are ticked, so that what holds the draft is not in its body.
func ChecklistComplete(body string) bool {
	items, unticked := checklist(body)
	return items > 0 && len(unticked) == 0
}
