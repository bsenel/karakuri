package software

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// draftForge is fakeForge with a branch's commits, which it counts the reads of.
type draftForge struct {
	*fakeForge
	commits      []versioncontrol.Commit
	compareErr   error
	compareReads int
	// comparedHead is the head of the last compare read.
	comparedHead string
}

func (f *draftForge) CompareCommits(_ context.Context, _, _, head string) ([]versioncontrol.Commit, error) {
	f.compareReads++
	f.comparedHead = head
	if f.compareErr != nil {
		return nil, f.compareErr
	}
	return f.commits, nil
}

var draftNow = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

// draftCommits is a branch's history, oldest first, whose newest commit is age
// old at draftNow.
func draftCommits(age time.Duration) []versioncontrol.Commit {
	return []versioncontrol.Commit{
		{SHA: "c1", Date: draftNow.Add(-age - 24*time.Hour)},
		{SHA: "c2", Date: draftNow.Add(-age)},
	}
}

func waitingDraftPR(body string) versioncontrol.PRSummary {
	pr := streamPR(draftNow.Add(-96*time.Hour), draftNow.Add(-time.Hour))
	pr.Number, pr.Draft, pr.BaseBranch, pr.Body = 201, true, "main", body
	return pr
}

const openItemBody = "## Checklist\n- [x] the tests\n- [ ] the CLI help\n"

// EB-027: a draft that nothing but a person will move is waiting, and says for
// what. Any other pull request is not.
func TestWaitingDraft(t *testing.T) {
	green := []versioncontrol.CheckRun{run(1, "build", "success"), run(2, "docs", "skipped")}
	old := 37 * time.Hour

	cases := map[string]struct {
		body   string
		checks []versioncontrol.CheckRun
		age    time.Duration
		change func(pr *versioncontrol.PRSummary)
		others []versioncontrol.PRSummary

		waiting bool
		// reason is the whole reason; has pins the parts of a worded one.
		reason string
		has    []string
		// unread: the forge must not be asked anything.
		unread bool
	}{
		"an open item past the limit": {
			body: openItemBody, checks: green, age: old,
			waiting: true, reason: "the CLI help",
		},
		"two open items": {
			body: "- [ ] the CLI help\n- [x] the tests\n- [ ] the web label\n", checks: green, age: old,
			waiting: true, reason: "the CLI help; the web label",
		},
		// An unfilled template box is still an open item.
		"the only open item has no text": {
			body: "- [x] the tests\n- [ ] \n", checks: green, age: old,
			waiting: true, reason: "an unticked item without text",
		},
		"an open item without text beside a named one": {
			body: "- [ ] \n- [ ] the CLI help\n", checks: green, age: old,
			waiting: true, reason: "an unticked item without text; the CLI help",
		},
		"every item ticked and still a draft": {
			body: "- [x] the tests\n- [X] the CLI help\n", checks: green, age: old,
			waiting: true, has: []string{"ticked", "green", "draft"},
		},
		"no checklist": {
			body: "Some prose.", checks: green, age: old,
			waiting: true, has: []string{"no checklist", "mark_ready"},
		},
		"a superseded cancelled run with a newer success": {
			body: openItemBody, age: old,
			checks:  []versioncontrol.CheckRun{run(1, "build", "cancelled"), run(2, "build", "success")},
			waiting: true, reason: "the CLI help",
		},
		"a base branch whose pull request is no longer open": {
			body: openItemBody, checks: green, age: old,
			change:  func(pr *versioncontrol.PRSummary) { pr.BaseBranch = "karakuri/merged-group" },
			others:  []versioncontrol.PRSummary{{ID: "9", HeadBranch: "karakuri/unrelated", BaseBranch: "main"}},
			waiting: true, reason: "the CLI help",
		},
		"a long item is cut to 200 characters": {
			body: "- [ ] " + strings.Repeat("é", 300) + "\n", checks: green, age: old,
			waiting: true, reason: strings.Repeat("é", 200),
		},
		"an item holding a line break is one line": {
			body: "- [ ] first\rsecond\n", checks: green, age: old,
			waiting: true, reason: "first second",
		},

		"younger than the limit": {body: openItemBody, checks: green, age: 35 * time.Hour},
		"a failed check": {
			body: openItemBody, age: old,
			checks: []versioncontrol.CheckRun{run(1, "build", "success"), run(2, "test", "failure")},
		},
		"a pending check": {
			body: openItemBody, age: old,
			checks: []versioncontrol.CheckRun{run(1, "build", "success"), check("test", "c2", "in_progress", "")},
		},
		"a check that did not run": {
			body: openItemBody, age: old,
			checks: []versioncontrol.CheckRun{run(1, "build", "success"), run(2, "test", "cancelled")},
		},
		"no check at all": {body: openItemBody, age: old},
		"only an older commit's check": {
			body: openItemBody, age: old,
			checks: []versioncontrol.CheckRun{check("build", "c1", "completed", "success")},
		},
		// A fork's branch names are its own: its main is not this main.
		"an open pull request from a fork's main": {
			body: openItemBody, checks: green, age: old,
			others:  []versioncontrol.PRSummary{{ID: "9", HeadBranch: "main", BaseBranch: "main", FromFork: true}},
			waiting: true, reason: "the CLI help",
		},
		// No stream opens a pull request from a fork, whatever it names the branch.
		"a fork's draft with a stream's branch name": {
			body: openItemBody, checks: green, age: old, unread: true,
			change: func(pr *versioncontrol.PRSummary) { pr.FromFork = true },
		},
		"stacked on an open pull request": {
			body: openItemBody, checks: green, age: old, unread: true,
			change: func(pr *versioncontrol.PRSummary) { pr.BaseBranch = "karakuri/earlier-group" },
			others: []versioncontrol.PRSummary{{ID: "9", HeadBranch: "karakuri/earlier-group", BaseBranch: "main"}},
		},
		"not a draft": {
			body: openItemBody, checks: green, age: old, unread: true,
			change: func(pr *versioncontrol.PRSummary) { pr.Draft = false },
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			pr := waitingDraftPR(tc.body)
			if tc.change != nil {
				tc.change(&pr)
			}
			f := &draftForge{fakeForge: &fakeForge{checks: tc.checks}, commits: draftCommits(tc.age)}
			open := append([]versioncontrol.PRSummary{pr}, tc.others...)
			since, reason, waiting, err := WaitingDraft(context.Background(), f, "", pr, open, draftNow)
			if err != nil {
				t.Fatalf("WaitingDraft: %v", err)
			}
			if waiting != tc.waiting {
				t.Fatalf("waiting = %v (reason %q), want %v", waiting, reason, tc.waiting)
			}
			if tc.unread && (f.checkReads != 0 || f.compareReads != 0) {
				t.Errorf("forge was asked: %d check reads, %d compare reads, want none", f.checkReads, f.compareReads)
			}
			if !tc.waiting {
				return
			}
			if want := draftNow.Add(-tc.age); !since.Equal(want) {
				t.Errorf("since = %s, want the newest commit's time %s", since, want)
			}
			if tc.reason != "" && reason != tc.reason {
				t.Errorf("reason = %q, want %q", reason, tc.reason)
			}
			if reason == "" || strings.ContainsAny(reason, "\r\n") {
				t.Errorf("reason = %q, want one line", reason)
			}
			for _, s := range tc.has {
				if !strings.Contains(reason, s) {
					t.Errorf("reason = %q, want it to say %q", reason, s)
				}
			}
		})
	}
}

// A new commit on the branch starts the wait again.
func TestWaitingDraftIsClearedByANewCommit(t *testing.T) {
	pr := waitingDraftPR(openItemBody)
	f := &draftForge{
		fakeForge: &fakeForge{checks: []versioncontrol.CheckRun{run(1, "build", "success")}},
		commits:   draftCommits(48 * time.Hour),
	}
	waiting := func() bool {
		t.Helper()
		_, _, w, err := WaitingDraft(context.Background(), f, "", pr, []versioncontrol.PRSummary{pr}, draftNow)
		if err != nil {
			t.Fatalf("WaitingDraft: %v", err)
		}
		return w
	}
	if !waiting() {
		t.Fatal("waiting = false before the new commit, want true")
	}
	f.commits = append(f.commits, versioncontrol.Commit{SHA: "c2", Date: draftNow.Add(-time.Hour)})
	if waiting() {
		t.Fatal("waiting = true after a commit an hour old, want false")
	}
}

// The age is that of the commit whose checks were read, not of whatever the
// branch name holds by then.
func TestWaitingDraftComparesTheHeadItRead(t *testing.T) {
	pr := waitingDraftPR(openItemBody)
	f := &draftForge{
		fakeForge: &fakeForge{checks: []versioncontrol.CheckRun{run(1, "build", "success")}},
		commits:   draftCommits(48 * time.Hour),
	}
	if _, _, _, err := WaitingDraft(context.Background(), f, "", pr, []versioncontrol.PRSummary{pr}, draftNow); err != nil {
		t.Fatalf("WaitingDraft: %v", err)
	}
	if f.comparedHead != pr.HeadSHA {
		t.Errorf("compared head %q, want the head SHA %q", f.comparedHead, pr.HeadSHA)
	}
}

// Blind, not quiet (AGENTS.md rule 10): a read that fails is an error, never
// "not waiting".
func TestWaitingDraftReturnsAFailedRead(t *testing.T) {
	boom := errors.New("502")
	for name, f := range map[string]*draftForge{
		"checks":  {fakeForge: &fakeForge{checksErr: boom}, commits: draftCommits(48 * time.Hour)},
		"commits": {fakeForge: &fakeForge{checks: []versioncontrol.CheckRun{run(1, "build", "success")}}, compareErr: boom},
	} {
		t.Run(name, func(t *testing.T) {
			pr := waitingDraftPR(openItemBody)
			_, _, waiting, err := WaitingDraft(context.Background(), f, "", pr, []versioncontrol.PRSummary{pr}, draftNow)
			if !errors.Is(err, boom) {
				t.Fatalf("waiting = %v, err = %v, want the read's error", waiting, err)
			}
		})
	}
}
