package reconcile

// A pass that settled nothing is not a failed attempt on the blocker it was
// given, and what did settle is read (Phase 40 steps 14b and 14c).
//
// Seen 2026-12-13: the delivery stream's verify_failed blocker on ci was
// charged three attempts by passes the provider refused for quota, and three
// more by passes waiting for a person. None had run an action. The stream was
// stopped, and each resume left the count spent, so the next pass of any kind
// stopped it again.

import (
	"context"
	"testing"

	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

func TestAPassThatSettledNothingIsNotAFailedAttempt(t *testing.T) {
	for _, tc := range []struct {
		name string
		end  func(f *fixture)
	}{
		{"waiting for a person", func(f *fixture) { f.loops.paused, f.loops.checkpoint = true, "cp-1" }},
		{"the planner's provider refused", func(f *fixture) {
			f.loops.status, f.loops.failure = objective.StatusFailed, coreerrors.ErrProviderRateLimited.Error()
		}},
		{"the coding agent's provider refused", func(f *fixture) { f.loops.outcome = coreloop.RunWaitingForQuota }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, obj := plainStream(t)
			holdBlocker(t, f, obj, attempted(reconcile.BlockerVerifyFailed, "tests-pass", 2, objective.DefaultBlockerAttempts-1))
			tc.end(f)

			f.pass(t, obj.ID, reconcile.TriggerManual)

			st := f.state(t, obj.ID)
			if b := blockerOn(t, st, reconcile.BlockerVerifyFailed, "tests-pass"); b.Attempts != objective.DefaultBlockerAttempts-1 || len(b.Tried) != 0 {
				t.Errorf("attempts = %d, tried = %+v; want %d and none: the pass ran no action", b.Attempts, b.Tried, objective.DefaultBlockerAttempts-1)
			}
			if st.Paused {
				t.Errorf("the stream was stopped (%q) by a pass that tried nothing", st.PausedReason)
			}
		})
	}
}

// settleHeld runs a pass that stops at a checkpoint, then lets its loop run to
// its end with the given criteria, and settles it on the next pass. The next
// pass waits on a person too, so only the settled loop can change a blocker.
func settleHeld(t *testing.T, f *fixture, obj objective.Objective, criteria ...objective.Criterion) reconcile.State {
	t.Helper()
	f.loops.paused, f.loops.checkpoint = true, "cp-1"
	f.pass(t, obj.ID, reconcile.TriggerManual)
	held := f.state(t, obj.ID).ActiveLoopID
	if held == "" {
		t.Fatal("the escalated pass left no active loop; the fixture does not reach the case")
	}
	ls, err := f.store.GetLoopState(context.Background(), held)
	if err != nil {
		t.Fatalf("get loop: %v", err)
	}
	ls.Paused, ls.Completed, ls.Status, ls.Criteria = false, true, objective.StatusFailed, criteria
	if err := f.store.SaveLoopState(context.Background(), ls); err != nil {
		t.Fatalf("save loop: %v", err)
	}
	f.again(t, obj.ID)
	return f.state(t, obj.ID)
}

func TestAnApprovedPassThatMeetsTheCriterionClearsItsBlocker(t *testing.T) {
	f, obj := plainStream(t)
	holdBlocker(t, f, obj, attempted(reconcile.BlockerVerifyFailed, "tests-pass", 2, 1))

	st := settleHeld(t, f, obj,
		objective.Criterion{ID: "tests-pass", State: objective.CriterionMet},
		objective.Criterion{ID: "reviewed", State: objective.CriterionNotMet})

	if len(st.Blockers) != 0 {
		t.Errorf("blockers = %+v, want none: the approved pass met tests-pass", st.Blockers)
	}
}

func TestAnApprovedPassThatLeavesTheCriterionUnmetKeepsItsBlocker(t *testing.T) {
	f, obj := plainStream(t)
	holdBlocker(t, f, obj, attempted(reconcile.BlockerVerifyFailed, "tests-pass", 2, 1))

	st := settleHeld(t, f, obj, objective.Criterion{ID: "tests-pass", State: objective.CriterionNotMet})

	blockerOn(t, st, reconcile.BlockerVerifyFailed, "tests-pass")
}

// A resume gives the stream its declared attempts again, and the attempts
// already handed over are not handed over a second time.
func TestResumeGivesASpentBlockerItsAttemptsAgain(t *testing.T) {
	f, obj := handoverStream(t, objective.Template{}, 10)
	f.fixNeverClears()
	f.pass(t, obj.ID, reconcile.TriggerManual)
	spend := func() {
		t.Helper()
		for i := 1; i <= objective.DefaultBlockerAttempts; i++ {
			if f.state(t, obj.ID).Paused {
				t.Fatalf("the stream stopped after %d of %d attempts", i-1, objective.DefaultBlockerAttempts)
			}
			f.again(t, obj.ID)
		}
		if !f.state(t, obj.ID).Paused {
			t.Fatal("the stream was not stopped once its attempts were spent")
		}
	}

	spend()
	if err := f.svc.Resume(context.Background(), obj.ID, "owner"); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerVerifyFailed, "tests-pass"); b.Attempts != 0 || len(b.Tried) != 0 {
		t.Errorf("after the resume attempts = %d with %d tried, want a fresh count", b.Attempts, len(b.Tried))
	}
	spend()

	handed := handoversOf(t, f, obj)
	if len(handed) != 1 || len(handed[0].Attempts) != 2*objective.DefaultBlockerAttempts {
		t.Fatalf("handovers = %+v, want one holding each of the %d attempts once", handed, 2*objective.DefaultBlockerAttempts)
	}
}

// A resume of a stream paused for another reason keeps a count not yet spent.
func TestResumeKeepsAttemptsThatAreNotSpent(t *testing.T) {
	f, obj := plainStream(t)
	holdBlocker(t, f, obj, attempted(reconcile.BlockerVerifyFailed, "tests-pass", 2, 1))
	if err := f.svc.Pause(context.Background(), obj.ID, "owner", "looking"); err != nil {
		t.Fatalf("pause: %v", err)
	}

	if err := f.svc.Resume(context.Background(), obj.ID, "owner"); err != nil {
		t.Fatalf("resume: %v", err)
	}

	if b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerVerifyFailed, "tests-pass"); b.Attempts != 1 {
		t.Errorf("attempts = %d, want 1: none were handed over", b.Attempts)
	}
}
