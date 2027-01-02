package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/twin"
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

	checks                []versioncontrol.CheckRun
	commits               []versioncontrol.Commit
	checksErr, compareErr error
	// missing are the heads the repository does not have: comparing one fails.
	missing []string
}

func (f forge) ListChecks(context.Context, string, string) ([]versioncontrol.CheckRun, error) {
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
	return f.reviews[id], f.err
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

// Blind, not quiet: a draft whose wait cannot be read is an error, as an
// unreadable review is.
func TestStreamPullRequestsErrorWhenAWaitingDraftCannotBeRead(t *testing.T) {
	store := seedStreams(t)
	for name, broken := range map[string]func(*forge){
		"unreadable checks":  func(f *forge) { f.checksErr = errors.New("403") },
		"unreadable commits": func(f *forge) { f.compareErr = errors.New("502") },
	} {
		t.Run(name, func(t *testing.T) {
			f := waitingForge(time.Now().Add(-48 * time.Hour))
			broken(&f)
			got, err := streamPullRequests{store: store, tools: registryWith(f)}.StreamProposals(context.Background(), "twin-1")
			if err == nil {
				t.Fatalf("got %+v and no error, want an error", got)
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
