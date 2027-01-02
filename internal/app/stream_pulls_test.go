package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/twin"
	featurereport "github.com/bsenel/karakuri/internal/feature/report"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/storage"
	"github.com/bsenel/karakuri/internal/platform/tools"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// forge answers the reads the reader makes and nothing else; the embedded
// interface is nil, so any other call would panic.
type forge struct {
	versioncontrol.VersionControlAdapter
	active  bool
	prs     []versioncontrol.PRSummary
	reviews map[string][]versioncontrol.Review
	err     error
	// reviewsErr are the errors of listing one pull request's reviews.
	reviewsErr map[string]error

	checks                []versioncontrol.CheckRun
	commits               []versioncontrol.Commit
	checksErr, compareErr error
	// missing are the heads the repository does not have: comparing one fails.
	missing []string
	// uncheckable are the heads whose checks cannot be listed.
	uncheckable []string
	// onReviews and onChecks run as that read starts.
	onReviews, onChecks func()
}

func (f forge) ListChecks(_ context.Context, _, head string) ([]versioncontrol.CheckRun, error) {
	if f.onChecks != nil {
		f.onChecks()
	}
	if slices.Contains(f.uncheckable, head) {
		return nil, errors.New("more than one page of check runs")
	}
	return f.checks, f.checksErr
}
func (f forge) CompareCommits(_ context.Context, _, _, head string) ([]versioncontrol.Commit, error) {
	if slices.Contains(f.missing, head) {
		return nil, errors.New("404")
	}
	return f.commits, f.compareErr
}
func (f forge) Active() bool { return f.active }
func (f forge) ListPRs(context.Context, string, time.Time) ([]versioncontrol.PRSummary, error) {
	return f.prs, f.err
}
func (f forge) ListReviews(_ context.Context, _, id string) ([]versioncontrol.Review, error) {
	if f.onReviews != nil {
		f.onReviews()
	}
	return f.reviews[id], errors.Join(f.err, f.reviewsErr[id])
}

func seedStreams(t *testing.T) storage.StorageAdapter {
	t.Helper()
	db, err := platformdb.Open("sqlite", filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := platformdb.RunMigrations(db, ""); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := storage.NewGORMStorage(db)
	ctx := context.Background()
	if err := store.SaveTwin(ctx, twin.DigitalTwin{ID: "twin-1", Name: "t", Kind: twin.KindPerson, Domain: "software"}); err != nil {
		t.Fatalf("seed twin: %v", err)
	}
	for id, tmpl := range map[string]string{
		"obj-delivery": "software.objective.roadmap_delivery",
		"obj-ux":       "software.objective.ux_improvement",
	} {
		err := store.SaveObjective(ctx, objective.Objective{
			ID: objective.ObjectiveID(id), Title: id, Domain: "software", TwinID: "twin-1",
			Mode: objective.ModeStanding, Status: objective.StatusConverged, TemplateID: tmpl,
		})
		if err != nil {
			t.Fatalf("seed objective: %v", err)
		}
	}
	return store
}

func registryWith(f forge) *tools.Registry {
	reg := &tools.Registry{}
	reg.VC.Set("github", "github", f)
	return reg
}

// Phase 40 step 14: a pull request is its stream's by the branch rule the git
// observation uses, and carries the latest review that says something.
func TestStreamPullRequestsAreTaggedByStreamWithTheLatestReview(t *testing.T) {
	store := seedStreams(t)
	f := forge{
		active: true,
		prs: []versioncontrol.PRSummary{
			{ID: "10", Number: 10, Title: "delivery", HeadBranch: "karakuri/phase-40-step-14-x", HeadSHA: "h2"},
			{ID: "11", Number: 11, Title: "ux", HeadBranch: "karakuri/ux-copy", HeadSHA: "u1", Draft: true},
			{ID: "12", Number: 12, Title: "a human's", HeadBranch: "feature/mine", HeadSHA: "m1"},
			{ID: "13", Number: 13, Title: "unreviewed", HeadBranch: "karakuri/eb-007", HeadSHA: "e1"},
		},
		reviews: map[string][]versioncontrol.Review{
			// The newest review that says something wins; pending says nothing.
			"10": {{State: "changes_requested", CommitID: "h1"}, {State: "approved", CommitID: "h2"}, {State: "pending", CommitID: "h2"}},
		},
	}
	got, err := streamPullRequests{store: store, tools: registryWith(f)}.StreamProposals(context.Background(), "twin-1")
	if err != nil {
		t.Fatalf("StreamProposals: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d pull requests, want 3 (the human's is no stream's): %+v", len(got), got)
	}
	want := map[int]struct {
		obj, review string
		head, draft bool
	}{
		10: {"obj-delivery", "approved", true, false},
		11: {"obj-ux", "none", false, true},
		13: {"obj-delivery", "none", false, false},
	}
	for _, p := range got {
		w := want[p.Number]
		if p.ObjectiveID != w.obj || p.Review != w.review || p.ReviewedHead != w.head || p.Draft != w.draft || p.State != "open" {
			t.Errorf("#%d = %+v, want %+v", p.Number, p, w)
		}
	}
}

// waitingForge holds one stream draft with an open item, green, whose newest
// commit was made at pushed.
func waitingForge(pushed time.Time) forge {
	return forge{
		active: true,
		prs: []versioncontrol.PRSummary{{
			ID: "11", Number: 11, Title: "ux", HeadBranch: "karakuri/ux-copy", BaseBranch: "main",
			HeadSHA: "u1", Draft: true, Body: "- [ ] the web label\n",
		}},
		checks: []versioncontrol.CheckRun{{
			ID: 1, Name: "build", HeadSHA: "u1", Status: "completed", Conclusion: "success",
		}},
		commits: []versioncontrol.Commit{{SHA: "u1", Date: pushed}},
	}
}

// EB-027: a draft that waits carries since when and for what to the digest.
func TestStreamPullRequestsCarryAWaitingDraft(t *testing.T) {
	pushed := time.Now().Add(-48 * time.Hour).UTC()
	got, err := streamPullRequests{store: seedStreams(t), tools: registryWith(waitingForge(pushed))}.
		StreamProposals(context.Background(), "twin-1")
	if err != nil {
		t.Fatalf("StreamProposals: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %+v, want the one draft", got)
	}
	if !got[0].WaitingSince.Equal(pushed) || got[0].WaitingReason != "the web label" {
		t.Errorf("waiting since %s for %q, want since %s for %q",
			got[0].WaitingSince, got[0].WaitingReason, pushed, "the web label")
	}
}

// A fork's branch is not in this repository, so its draft is not compared and
// cannot make the other streams' pull requests unreadable.
func TestStreamPullRequestsSurviveAForksDraftNamedLikeAStreams(t *testing.T) {
	f := waitingForge(time.Now().Add(-48 * time.Hour))
	f.prs = append(f.prs, versioncontrol.PRSummary{
		ID: "12", Number: 12, Title: "a stranger's", HeadBranch: "karakuri/ux-fork", BaseBranch: "main",
		HeadSHA: "f1", Draft: true, FromFork: true,
	})
	// The fork's head is green too, so that only its being a fork's stops the read.
	f.checks = append(f.checks, versioncontrol.CheckRun{
		ID: 2, Name: "build", HeadSHA: "f1", Status: "completed", Conclusion: "success",
	})
	f.missing = []string{"karakuri/ux-fork", "f1"}
	got, err := streamPullRequests{store: seedStreams(t), tools: registryWith(f)}.StreamProposals(context.Background(), "twin-1")
	if err != nil {
		t.Fatalf("StreamProposals: %v", err)
	}
	waiting := map[int]bool{}
	for _, p := range got {
		waiting[p.Number] = !p.WaitingSince.IsZero()
	}
	if !waiting[11] || waiting[12] {
		t.Errorf("waiting = %v, want #11 listed and waiting and the fork's #12 not waiting", waiting)
	}
}

// Blind, not quiet (AGENTS.md rule 10): a draft whose wait cannot be read is
// listed and says so, with the error, and hides no other proposal. It has no
// time to have waited since, and its reason keeps it from reading as "not
// waiting".
func TestStreamPullRequestsSayWhichDraftCannotBeRead(t *testing.T) {
	store := seedStreams(t)
	pushed := time.Now().Add(-48 * time.Hour).UTC()
	for name, tc := range map[string]struct {
		broken func(*forge)
		cause  string
	}{
		"unreadable checks": {
			func(f *forge) { f.uncheckable = []string{"u1"} }, "more than one page of check runs",
		},
		"unreadable commits": {func(f *forge) { f.missing = []string{"u1"} }, "404"},
	} {
		t.Run(name, func(t *testing.T) {
			f := waitingForge(pushed)
			// The unreadable draft comes first, so that stopping at it shows.
			f.prs = append(f.prs,
				versioncontrol.PRSummary{
					ID: "10", Number: 10, Title: "delivery", HeadBranch: "karakuri/phase-40-step-14-x",
					BaseBranch: "main", HeadSHA: "h2", Draft: true, Body: "- [ ] the CLI help\n",
				},
				versioncontrol.PRSummary{
					ID: "13", Number: 13, Title: "ready", HeadBranch: "karakuri/eb-007",
					BaseBranch: "main", HeadSHA: "e1",
				})
			f.checks = append(f.checks, versioncontrol.CheckRun{
				ID: 2, Name: "build", HeadSHA: "h2", Status: "completed", Conclusion: "success",
			})
			tc.broken(&f)
			got, err := streamPullRequests{store: store, tools: registryWith(f)}.StreamProposals(context.Background(), "twin-1")
			if err != nil {
				t.Fatalf("StreamProposals: %v, want every proposal listed", err)
			}
			byNumber := map[int]featurereport.StreamProposal{}
			for _, p := range got {
				byNumber[p.Number] = p
			}
			if len(got) != 3 || len(byNumber) != 3 {
				t.Fatalf("got %+v, want #10, #11 and #13", got)
			}
			if p := byNumber[10]; !p.WaitingSince.Equal(pushed) || p.WaitingReason != "the CLI help" {
				t.Errorf("#10 = %+v, want it waiting since %s for the CLI help", p, pushed)
			}
			if p := byNumber[13]; p.Draft || !p.WaitingSince.IsZero() || p.WaitingReason != "" {
				t.Errorf("#13 = %+v, want the ready proposal as it is", p)
			}
			p := byNumber[11]
			if !p.Draft || p.ObjectiveID != "obj-ux" || !p.WaitingSince.IsZero() ||
				!strings.Contains(p.WaitingReason, "could not be read") || !strings.Contains(p.WaitingReason, tc.cause) {
				t.Errorf("#11 = %+v, want a draft with no waiting time whose reason says it could not be read: %s", p, tc.cause)
			}
		})
	}
}

// githubFailure is an error in the shape the GitHub adapter returns for a check
// list, with a head SHA of the real length. The status and the message come
// after more than 200 runes.
const (
	longHead      = "0123456789abcdef0123456789abcdef01234567"
	githubFailure = "github: GET /repos/bsenel/karakuri/commits/" + longHead +
		`/check-runs?per_page=100 -> 403: {"message":"API rate limit exceeded for installation"}`
	githubCause = `-> 403: {"message":"API rate limit exceeded`
)

// EB-027: the reason of an unreadable draft keeps the cause, which is what
// tells a rate limit from a permission or a server error.
func TestStreamPullRequestsKeepTheCauseOfAnUnreadableDraft(t *testing.T) {
	f := waitingForge(time.Now().Add(-48 * time.Hour))
	f.prs[0].HeadSHA = longHead
	f.checksErr = errors.New(githubFailure)
	got, err := streamPullRequests{store: seedStreams(t), tools: registryWith(f)}.StreamProposals(context.Background(), "twin-1")
	if err != nil {
		t.Fatalf("StreamProposals: %v", err)
	}
	if len(got) != 1 || !strings.Contains(got[0].WaitingReason, githubCause) {
		t.Errorf("got %+v, want a reason that holds %q", got, githubCause)
	}
}

// Blind, not quiet (AGENTS.md rule 10): reviews that cannot be read are not "no
// review", and they hide no other proposal.
func TestStreamPullRequestsSayWhichReviewsCannotBeRead(t *testing.T) {
	f := waitingForge(time.Now().Add(-48 * time.Hour))
	f.prs = append(f.prs, versioncontrol.PRSummary{
		ID: "13", Number: 13, Title: "ready", HeadBranch: "karakuri/eb-007", BaseBranch: "main", HeadSHA: "e1",
	})
	f.reviewsErr = map[string]error{"13": errors.New(githubFailure)}
	got, err := streamPullRequests{store: seedStreams(t), tools: registryWith(f)}.StreamProposals(context.Background(), "twin-1")
	if err != nil {
		t.Fatalf("StreamProposals: %v, want every proposal listed", err)
	}
	byNumber := map[int]featurereport.StreamProposal{}
	for _, p := range got {
		byNumber[p.Number] = p
	}
	if p := byNumber[11]; p.Review != "none" || p.ReviewsUnread != "" || p.WaitingReason != "the web label" {
		t.Errorf("#11 = %+v, want it as it is", p)
	}
	if p := byNumber[13]; p.Review != "unreadable" || p.ReviewedHead || !strings.Contains(p.ReviewsUnread, githubCause) {
		t.Errorf("#13 = %+v, want its reviews unreadable, with the cause %q", p, githubCause)
	}
}

// A draft of which neither the reviews nor the waiting state can be read stays
// listed with both causes (AGENTS.md rule 10).
func TestStreamPullRequestsKeepBothCausesOfADraft(t *testing.T) {
	f := waitingForge(time.Now().Add(-48 * time.Hour))
	f.reviewsErr = map[string]error{"11": errors.New("403 on reviews")}
	f.checksErr = errors.New("502 on checks")
	got, err := streamPullRequests{store: seedStreams(t), tools: registryWith(f)}.StreamProposals(context.Background(), "twin-1")
	if err != nil {
		t.Fatalf("StreamProposals: %v, want the draft listed", err)
	}
	if len(got) != 1 || got[0].Review != "unreadable" || !strings.Contains(got[0].ReviewsUnread, "403 on reviews") ||
		!got[0].WaitingSince.IsZero() || !strings.Contains(got[0].WaitingReason, "502 on checks") {
		t.Errorf("got %+v, want one draft that holds both causes", got)
	}
}

// A cancelled call is the call's error, not a proposal that cannot be read.
func TestStreamPullRequestsReturnACancelledCall(t *testing.T) {
	store := seedStreams(t)
	for name, during := range map[string]func(f *forge, cancel func()){
		"while the reviews are read": func(f *forge, cancel func()) {
			f.onReviews = cancel
			f.reviewsErr = map[string]error{"11": context.Canceled}
		},
		"while the waiting state is read": func(f *forge, cancel func()) {
			f.onChecks = cancel
			f.checksErr = context.Canceled
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			f := waitingForge(time.Now().Add(-48 * time.Hour))
			during(&f, cancel)
			got, err := streamPullRequests{store: store, tools: registryWith(f)}.StreamProposals(ctx, "twin-1")
			if !errors.Is(err, context.Canceled) || got != nil {
				t.Errorf("got %+v and error %v, want no proposal and the cancellation", got, err)
			}
		})
	}
}

// Blind, not quiet: a forge that is not wired or cannot be read is an error.
func TestStreamPullRequestsErrorWhenTheForgeCannotBeRead(t *testing.T) {
	store := seedStreams(t)
	for name, f := range map[string]forge{
		"inactive forge":     {active: false},
		"failing list":       {active: true, err: errors.New("502")},
		"unreadable reviews": {active: true, prs: []versioncontrol.PRSummary{{ID: "1", Number: 1, HeadBranch: "karakuri/ux-a"}}, err: errors.New("403")},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := streamPullRequests{store: store, tools: registryWith(f)}.StreamProposals(context.Background(), "twin-1")
			if err == nil {
				t.Fatalf("got %+v and no error, want an error", got)
			}
		})
	}
}
