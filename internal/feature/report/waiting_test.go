package report

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/digest"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/storage"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// fakePulls is a ProposalReader that returns what it was given.
type fakePulls struct {
	prs []StreamProposal
	err error
}

func (f *fakePulls) StreamProposals(_ context.Context, _ string) ([]StreamProposal, error) {
	return f.prs, f.err
}

// newServiceWithPulls is newService with a pull request reader injected (nil
// for none).
func newServiceWithPulls(t *testing.T, r ProposalReader) (*Service, storage.StorageAdapter, time.Time) {
	t.Helper()
	db, err := platformdb.Open("sqlite", filepath.Join(t.TempDir(), "report.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := platformdb.RunMigrations(db, ""); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := storage.NewGORMStorage(db)
	clock := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	var opts []Option
	if r != nil {
		opts = append(opts, WithProposalReader(r))
	}
	svc := NewService(store, nil, nil, karakuriquota.Deps{}, Config{}, opts...)
	svc.now = func() time.Time { return clock }
	return svc, store, clock
}

func assembleDay(t *testing.T, svc *Service, until time.Time) digest.Digest {
	t.Helper()
	d, err := svc.Assemble(context.Background(), "twin-1", until.Add(-24*time.Hour), until)
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	return d
}

func waitingNumbers(w []digest.WaitingProposal) []int {
	out := make([]int, len(w))
	for i, p := range w {
		out[i] = p.Number
	}
	return out
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Phase 40 step 14: the digest lists, per stream, the open pull requests
// waiting for a merge with the latest review's result, ordered by number.
func TestDigestListsPullRequestsWaitingForAMergeWithTheReview(t *testing.T) {
	reader := &fakePulls{prs: []StreamProposal{
		// Deliberately out of order: the digest orders by number.
		{ObjectiveID: "obj-a", Number: 240, Title: "feat(web): view", URL: "https://forge/pr/240", State: "open", Review: "changes_requested"},
		{ObjectiveID: "obj-a", Number: 231, Title: "feat(report): oversight", URL: "https://forge/pr/231", State: "open", Review: "approved", ReviewedHead: true},
		{ObjectiveID: "obj-a", Number: 236, Title: "fix(cli): flag", State: "open", Review: "none"},
		{ObjectiveID: "obj-a", Number: 238, Title: "docs: notes", State: "open", Review: "commented", ReviewedHead: true},
		// Another stream's pull request is not this stream's.
		{ObjectiveID: "obj-b", Number: 233, Title: "feat(ux): copy", State: "open", Review: "approved", ReviewedHead: true},
		// Not waiting for a merge: merged, closed, draft.
		{ObjectiveID: "obj-a", Number: 220, Title: "already merged", State: "merged", Review: "approved", ReviewedHead: true},
		{ObjectiveID: "obj-a", Number: 221, Title: "abandoned", State: "closed", Review: "none"},
		{ObjectiveID: "obj-a", Number: 239, Title: "wip", State: "open", Draft: true, Review: "none"},
	}}
	svc, store, until := newServiceWithPulls(t, reader)
	seedTwin(t, store, "twin-1", "CTO twin")
	seedStanding(t, store, "twin-1", "obj-a", "stream a")
	seedStanding(t, store, "twin-1", "obj-b", "stream b")
	seedStanding(t, store, "twin-1", "obj-c", "stream c, quiet")

	d := assembleDay(t, svc, until)
	sa, sb, sc := summaryOf(t, d, "obj-a"), summaryOf(t, d, "obj-b"), summaryOf(t, d, "obj-c")

	if got, want := waitingNumbers(sa.WaitingProposals), []int{231, 236, 238, 240}; !equalInts(got, want) {
		t.Fatalf("stream a waiting = %v, want %v (open, not draft, by number, none of b's)", got, want)
	}
	want := []digest.WaitingProposal{
		{Number: 231, Title: "feat(report): oversight", URL: "https://forge/pr/231", Review: "approved", ReviewedHead: true},
		{Number: 236, Title: "fix(cli): flag", Review: "none"},
		{Number: 238, Title: "docs: notes", Review: "commented", ReviewedHead: true},
		{Number: 240, Title: "feat(web): view", URL: "https://forge/pr/240", Review: "changes_requested"},
	}
	for i, w := range want {
		if sa.WaitingProposals[i] != w {
			t.Errorf("stream a waiting[%d] = %+v, want %+v", i, sa.WaitingProposals[i], w)
		}
	}
	if got := waitingNumbers(sb.WaitingProposals); !equalInts(got, []int{233}) {
		t.Errorf("stream b waiting = %v, want only 233", got)
	}
	if len(sc.WaitingProposals) != 0 {
		t.Errorf("quiet stream c waiting = %+v, want none", sc.WaitingProposals)
	}
	// A readable forge with nothing waiting is not blind.
	for _, s := range []digest.ObjectiveSummary{sa, sb, sc} {
		if b, ok := blockOf(s.Blocks, digest.BlockRemoteUnreadable); ok {
			t.Errorf("stream %s has block %+v though the pull requests were read", s.ID, b)
		}
	}

	// Regenerating the same window gives the same content.
	again := assembleDay(t, svc, until)
	first, _ := json.Marshal(d)
	second, _ := json.Marshal(again)
	if string(first) != string(second) {
		t.Errorf("assembling the same window twice differs:\n%s\n%s", first, second)
	}
}

// EB-027: a draft that waits is a block on its stream, and still not a proposal
// waiting for a merge.
func TestDigestShowsADraftThatWaits(t *testing.T) {
	since := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	reader := &fakePulls{prs: []StreamProposal{
		{ObjectiveID: "obj-a", Number: 239, Title: "wip", State: "open", Draft: true, Review: "none",
			WaitingSince: since, WaitingReason: "the CLI help; the web label"},
		// A draft that is not waiting, and one no longer open.
		{ObjectiveID: "obj-a", Number: 241, Title: "fresh", State: "open", Draft: true, Review: "none"},
		{ObjectiveID: "obj-a", Number: 230, Title: "dropped", State: "closed", Draft: true, Review: "none",
			WaitingSince: since, WaitingReason: "old"},
	}}
	svc, store, until := newServiceWithPulls(t, reader)
	seedTwin(t, store, "twin-1", "CTO twin")
	seedStanding(t, store, "twin-1", "obj-a", "stream a")
	seedStanding(t, store, "twin-1", "obj-b", "stream b")

	d := assembleDay(t, svc, until)
	sa, sb := summaryOf(t, d, "obj-a"), summaryOf(t, d, "obj-b")

	var got []digest.Block
	for _, b := range sa.Blocks {
		if b.Kind == digest.BlockWaitingDraft {
			got = append(got, b)
		}
	}
	want := digest.Block{Kind: digest.BlockWaitingDraft, Subject: "#239", Reason: "the CLI help; the web label", At: since}
	if len(got) != 1 || got[0] != want {
		t.Errorf("stream a waiting_draft blocks = %+v, want only %+v", got, want)
	}
	if len(sa.WaitingProposals) != 0 {
		t.Errorf("stream a waiting proposals = %+v, want no draft among them", sa.WaitingProposals)
	}
	if b, ok := blockOf(sb.Blocks, digest.BlockWaitingDraft); ok {
		t.Errorf("stream b has block %+v, want none", b)
	}
}

// A draft with a time is waiting even if it names nothing to wait for: it is
// shown, not dropped (AGENTS.md rule 10). One with neither is not waiting.
func TestDigestShowsADraftThatWaitsWithoutAReason(t *testing.T) {
	since := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	reader := &fakePulls{prs: []StreamProposal{
		{ObjectiveID: "obj-a", Number: 239, Title: "wip", State: "open", Draft: true, Review: "none",
			WaitingSince: since},
		{ObjectiveID: "obj-a", Number: 241, Title: "fresh", State: "open", Draft: true, Review: "none"},
	}}
	svc, store, until := newServiceWithPulls(t, reader)
	seedTwin(t, store, "twin-1", "CTO twin")
	seedStanding(t, store, "twin-1", "obj-a", "stream a")

	var got []digest.Block
	for _, b := range summaryOf(t, assembleDay(t, svc, until), "obj-a").Blocks {
		if b.Subject != "" {
			got = append(got, b)
		}
	}
	want := digest.Block{Kind: digest.BlockWaitingDraft, Subject: "#239", At: since}
	if len(got) != 1 || got[0] != want {
		t.Errorf("draft blocks = %+v, want only %+v", got, want)
	}
}

// A draft of which neither the reviews nor the waiting state could be read says
// both (AGENTS.md rule 10).
func TestDigestShowsBothCausesOfADraftThatCannotBeRead(t *testing.T) {
	const reviews = "reviews could not be read: forge returned 403"
	const state = "the waiting state could not be read: forge returned 502"
	reader := &fakePulls{prs: []StreamProposal{
		{ObjectiveID: "obj-a", Number: 251, Title: "wip", State: "open", Draft: true, Review: "unreadable",
			ReviewsUnread: reviews, WaitingReason: state},
	}}
	svc, store, until := newServiceWithPulls(t, reader)
	seedTwin(t, store, "twin-1", "CTO twin")
	seedStanding(t, store, "twin-1", "obj-a", "stream a")

	got := map[string]int{}
	for _, b := range summaryOf(t, assembleDay(t, svc, until), "obj-a").Blocks {
		if b.Subject == "#251" && b.Kind == digest.BlockRemoteUnreadable {
			got[b.Reason]++
		}
	}
	if len(got) != 2 || got[reviews] != 1 || got[state] != 1 {
		t.Errorf("blocks of #251 = %v, want one for each cause", got)
	}
}

// A draft whose waiting state could not be read has a reason and no time
// (EB-027). The view shows that reason on its stream, dated at the end of the
// window, beside what the other streams have waiting (AGENTS.md rule 10).
func TestDigestShowsADraftWhoseStateCannotBeRead(t *testing.T) {
	const unread = "the waiting state could not be read: more than one page of check runs"
	since := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	reader := &fakePulls{prs: []StreamProposal{
		{ObjectiveID: "obj-a", Number: 239, Title: "wip", State: "open", Draft: true, Review: "none",
			WaitingReason: unread},
		{ObjectiveID: "obj-b", Number: 240, Title: "ready", State: "open", Review: "none"},
		{ObjectiveID: "obj-b", Number: 241, Title: "held", State: "open", Draft: true, Review: "none",
			WaitingSince: since, WaitingReason: "the web label"},
	}}
	svc, store, until := newServiceWithPulls(t, reader)
	seedTwin(t, store, "twin-1", "CTO twin")
	seedStanding(t, store, "twin-1", "obj-a", "stream a")
	seedStanding(t, store, "twin-1", "obj-b", "stream b")

	d := assembleDay(t, svc, until)
	sa, sb := summaryOf(t, d, "obj-a"), summaryOf(t, d, "obj-b")

	var got []digest.Block
	for _, b := range sa.Blocks {
		if b.Subject == "#239" {
			got = append(got, b)
		}
	}
	if len(got) != 1 || got[0].Reason != unread || !got[0].At.Equal(until) {
		t.Errorf("stream a blocks of #239 = %+v, want one that says %q at %s", got, unread, until)
	}
	if n := waitingNumbers(sb.WaitingProposals); !equalInts(n, []int{240}) {
		t.Errorf("stream b waiting = %v, want 240", n)
	}
	want := digest.Block{Kind: digest.BlockWaitingDraft, Subject: "#241", Reason: "the web label", At: since}
	if b, ok := blockOf(sb.Blocks, digest.BlockWaitingDraft); !ok || b != want {
		t.Errorf("stream b blocks = %+v, want %+v", sb.Blocks, want)
	}
}

// Reviews that could not be read are a block on the stream that names the pull
// request, for a ready one and for a draft (AGENTS.md rule 10).
func TestDigestSaysWhenReviewsCannotBeRead(t *testing.T) {
	const unread = "reviews could not be read: forge returned 403"
	reader := &fakePulls{prs: []StreamProposal{
		{ObjectiveID: "obj-a", Number: 250, Title: "ready", State: "open", Review: "unreadable", ReviewsUnread: unread},
		{ObjectiveID: "obj-a", Number: 251, Title: "wip", State: "open", Draft: true, Review: "unreadable", ReviewsUnread: unread},
	}}
	svc, store, until := newServiceWithPulls(t, reader)
	seedTwin(t, store, "twin-1", "CTO twin")
	seedStanding(t, store, "twin-1", "obj-a", "stream a")

	s := summaryOf(t, assembleDay(t, svc, until), "obj-a")
	for _, subject := range []string{"#250", "#251"} {
		want := digest.Block{Kind: digest.BlockRemoteUnreadable, Subject: subject, Reason: unread, At: until}
		var got []digest.Block
		for _, b := range s.Blocks {
			if b.Subject == subject {
				got = append(got, b)
			}
		}
		if len(got) != 1 || got[0] != want {
			t.Errorf("blocks of %s = %+v, want %+v", subject, got, want)
		}
	}
	if n := waitingNumbers(s.WaitingProposals); !equalInts(n, []int{250}) {
		t.Errorf("waiting = %v, want the ready 250 still listed", n)
	}
}

// Blind, not quiet (AGENTS.md rule 10, ADR 026): pull requests that could not
// be read are a block on the stream, not an empty list that reads as nothing
// waiting.
func TestDigestSaysWhenPullRequestsCannotBeRead(t *testing.T) {
	cases := map[string]ProposalReader{
		"the reader fails":     &fakePulls{err: errors.New("forge returned 502")},
		"no reader configured": nil,
	}
	for name, reader := range cases {
		t.Run(name, func(t *testing.T) {
			svc, store, until := newServiceWithPulls(t, reader)
			seedTwin(t, store, "twin-1", "CTO twin")
			seedStanding(t, store, "twin-1", "obj-a", "stream a")
			seedStanding(t, store, "twin-1", "obj-b", "stream b")

			d := assembleDay(t, svc, until)
			for _, id := range []string{"obj-a", "obj-b"} {
				s := summaryOf(t, d, id)
				if len(s.WaitingProposals) != 0 {
					t.Errorf("%s waiting = %+v, want none listed", id, s.WaitingProposals)
				}
				b, ok := blockOf(s.Blocks, digest.BlockRemoteUnreadable)
				if !ok {
					t.Fatalf("%s blocks = %+v, want a remote_unreadable block: an empty list must not read as nothing waiting", id, s.Blocks)
				}
				if !strings.Contains(b.Reason, "proposals") {
					t.Errorf("%s block reason = %q, want it to name the proposals", id, b.Reason)
				}
			}
		})
	}
}
