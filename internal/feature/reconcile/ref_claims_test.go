package reconcile

// Two standing objectives made from one template share a stream's list of
// unmergeable pull requests. On 2026-12-06 the main delivery stream was
// blocked by a Phase 47 pull request that its brief forbade it to touch: it
// spent its attempts on it and stopped. An objective answers only for the
// branches it claims, or, claiming none, for those no other objective claims.

import (
	"context"
	"testing"

	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

const (
	claimedBranch   = "karakuri/phase-47-steps-05-07"
	unclaimedBranch = "karakuri/phase-99-x"
)

// claimingStreams declares two standing objectives on one stream: obj-1
// claims no branch, obj-47 claims Phase 47's.
func claimingStreams(t *testing.T) (*fixture, objective.Objective, objective.Objective) {
	t.Helper()
	f, wide := blockerFixture(t)
	narrow := f.declare(t, objective.Objective{
		ID:       "obj-47",
		Status:   objective.StatusActive,
		Cadence:  &objective.Cadence{Every: "1h"},
		Autonomy: &objective.Autonomy{Level: objective.AutonomyAct, Ceiling: objective.AutonomyAct},
		Refs:     []string{"karakuri/phase-47-*"},
	})
	f.listUnmergeable(claimedBranch, unclaimedBranch)
	return f, wide, narrow
}

func TestAnObjectiveClaimingNoBranchIsNotBlockedByAnotherObjectivesBranch(t *testing.T) {
	f, wide, _ := claimingStreams(t)
	f.pass(t, wide.ID, reconcile.TriggerManual)

	wantBlockers(t, f.state(t, wide.ID),
		reconcile.Blocker{Kind: reconcile.BlockerUnmergeable, Subject: unclaimedBranch, Count: 1},
	)
}

func TestAnObjectiveClaimingBranchesIsBlockedOnlyByThem(t *testing.T) {
	f, _, narrow := claimingStreams(t)
	f.pass(t, narrow.ID, reconcile.TriggerManual)

	wantBlockers(t, f.state(t, narrow.ID),
		reconcile.Blocker{Kind: reconcile.BlockerUnmergeable, Subject: claimedBranch, Count: 1},
	)
}

// A blocker raised before the other objective claimed the branch, as main
// delivery's on the Phase 47 pull request was, clears on the next pass.
func TestABlockerOnABranchAnotherObjectiveClaimsLaterClears(t *testing.T) {
	f, wide := blockerFixture(t)
	f.listUnmergeable(claimedBranch)
	f.pass(t, wide.ID, reconcile.TriggerManual)
	wantBlockers(t, f.state(t, wide.ID),
		reconcile.Blocker{Kind: reconcile.BlockerUnmergeable, Subject: claimedBranch, Count: 1},
	)

	f.declare(t, objective.Objective{
		ID:       "obj-47",
		Status:   objective.StatusActive,
		Cadence:  &objective.Cadence{Every: "1h"},
		Autonomy: &objective.Autonomy{Level: objective.AutonomyAct, Ceiling: objective.AutonomyAct},
		Refs:     []string{"karakuri/phase-47-*"},
	})
	f.move(refEnvironment, "tip-after-claim")
	f.again(t, wide.ID)
	if st := f.state(t, wide.ID); len(st.Blockers) != 0 {
		t.Errorf("blockers = %+v, want none: obj-47 claims %s", st.Blockers, claimedBranch)
	}
}

// An objective alone on its stream that claims nothing answers for every
// branch, as every objective did before branches could be claimed.
func TestAnObjectiveAloneOnItsStreamKeepsEveryUnmergeableBranch(t *testing.T) {
	f, obj := blockerFixture(t)
	f.listUnmergeable(claimedBranch, unclaimedBranch)
	f.pass(t, obj.ID, reconcile.TriggerManual)

	wantBlockers(t, f.state(t, obj.ID),
		reconcile.Blocker{Kind: reconcile.BlockerUnmergeable, Subject: claimedBranch, Count: 1},
		reconcile.Blocker{Kind: reconcile.BlockerUnmergeable, Subject: unclaimedBranch, Count: 1},
	)
}

// A pass that stops at a checkpoint settles nothing, but a ref the fresh sense
// no longer lists is no longer unmergeable. On 2026-12-11 main delivery kept a
// blocker on a ref whose proposal had been merged: every pass escalated, the
// blocker never cleared, each brief counted an attempt, and the stream was
// stopped after every resume.
func TestAnUnlistedUnmergeableBlockerClearsOnAnEscalatedPass(t *testing.T) {
	f, obj := blockerFixture(t)
	st := f.state(t, obj.ID)
	st.Blockers = []reconcile.Blocker{
		{Kind: reconcile.BlockerUnmergeable, Subject: unclaimedBranch, Count: 1, Attempts: 2, FirstSeen: t0, LastSeen: t0},
	}
	if err := f.store.SaveReconcileState(context.Background(), st); err != nil {
		t.Fatalf("save state: %v", err)
	}
	f.listUnmergeable()
	f.loops.paused = true
	f.loops.checkpoint = "cp-1"

	f.pass(t, obj.ID, reconcile.TriggerManual)

	got := f.state(t, obj.ID)
	if len(got.Blockers) != 0 {
		t.Errorf("blockers = %+v, want none: %s is no longer listed", got.Blockers, unclaimedBranch)
	}
	if got.Paused {
		t.Errorf("the stream was stopped (%q) for a blocker that is gone", got.PausedReason)
	}
}

// A ref still listed keeps its blocker on an escalated pass, as before.
func TestAListedUnmergeableBlockerStaysOnAnEscalatedPass(t *testing.T) {
	f, obj := blockerFixture(t)
	st := f.state(t, obj.ID)
	st.Blockers = []reconcile.Blocker{
		{Kind: reconcile.BlockerUnmergeable, Subject: unclaimedBranch, Count: 1, FirstSeen: t0, LastSeen: t0},
	}
	if err := f.store.SaveReconcileState(context.Background(), st); err != nil {
		t.Fatalf("save state: %v", err)
	}
	f.listUnmergeable(unclaimedBranch)
	f.loops.paused = true
	f.loops.checkpoint = "cp-1"

	f.pass(t, obj.ID, reconcile.TriggerManual)

	got := f.state(t, obj.ID)
	if len(got.Blockers) != 1 || got.Blockers[0].Subject != unclaimedBranch {
		t.Errorf("blockers = %+v, want the one on %s", got.Blockers, unclaimedBranch)
	}
}
