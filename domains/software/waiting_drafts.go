package software

import (
	"context"
	"time"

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

// WaitingDraft reports whether pr is a draft that waits for a person, since when
// and for what. Not implemented yet.
func WaitingDraft(context.Context, versioncontrol.VersionControlAdapter, string, versioncontrol.PRSummary,
	[]versioncontrol.PRSummary, time.Time) (since time.Time, reason string, waiting bool, err error) {
	return time.Time{}, "", false, nil
}
