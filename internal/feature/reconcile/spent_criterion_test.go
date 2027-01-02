package reconcile

// A spent criterion beside another blocker that starts its stream again (review
// of #403 at c07263b9).

import (
	"reflect"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

// criterionBesideRef is a stream stopped on a criterion that the look has just
// started again, because the set-aside ref beside it was taken up.
type criterionBesideRef struct {
	stoppedStream
	log       *requestLog
	criterion reconcile.Blocker
	handovers []reconcile.Handover
}

func restartedBesideACriterion(t *testing.T) criterionBesideRef {
	t.Helper()
	s, log := stoppedOnCriterionWithWork(t, false)
	at := s.evidence.Add(-24 * time.Hour)
	st := s.f.state(t, s.obj.ID)
	// The stream's ref moves in these tests, so no_progress is not about them.
	dropBlocker(&st, reconcile.BlockerNoProgress, string(s.obj.ID))
	st.Blockers = append(st.Blockers, reconcile.Blocker{
		Kind: reconcile.BlockerUnmergeable, Subject: itemBranch, Count: 1,
		FirstSeen: at, LastSeen: at, SetAsideAt: &at,
		Attempts: twoAttempts, Tried: []reconcile.Attempt{{At: at}, {At: at}},
	})
	saveState(t, s.f, st)
	s.f.listUnmergeable(itemBranch)
	s.f.resolve(otherEnvOf(s.f), reconcile.BlockerUnmergeable, s.evidence.Add(-time.Hour))
	criterion := blockerOn(t, st, s.kind, s.subject)
	if criterion.Count <= 1 {
		t.Fatalf("criterion = %+v, want the higher count", criterion)
	}
	handovers := handoversOf(t, s.f, s.obj)

	s.f.later(t)

	wantRunning(t, s.f, s.obj)
	return criterionBesideRef{s, log, criterion, handovers}
}

// pass runs the following tick, on a ref that has moved.
func (s criterionBesideRef) pass(t *testing.T) {
	t.Helper()
	runs := s.f.loops.count()
	s.f.move(refEnvironment, "tip-"+s.f.clock.Format(time.RFC3339))
	s.f.later(t)
	if got := s.f.loops.count(); got != runs+1 {
		t.Fatalf("%d loops ran, want 1", got-runs)
	}
}

// wantCriterionUntouched asserts that nothing was added to the spent criterion
// or to its handover.
func (s criterionBesideRef) wantCriterionUntouched(t *testing.T) reconcile.Blocker {
	t.Helper()
	st := s.f.state(t, s.obj.ID)
	b := blockerOn(t, st, s.kind, s.subject)
	if b.Attempts != s.criterion.Attempts || !reflect.DeepEqual(b.Tried, s.criterion.Tried) || b.SetAsideAt != nil {
		t.Errorf("criterion = %+v, want it left as %+v", b, s.criterion)
	}
	got, want := handoverOf(&st, s.kind), handoverOf(&reconcile.State{Handovers: s.handovers}, s.kind)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("handover = %+v, want it left as %+v", got, want)
	}
	return b
}

func TestASpentCriterionIsNotBriefedWhenAnotherBlockerStartsItsStream(t *testing.T) {
	s := restartedBesideACriterion(t)

	s.pass(t)

	if u := s.log.last(t).Unblock; u == nil || u.Subject != itemBranch {
		t.Errorf("brief = %+v, want one for %s", u, itemBranch)
	}
	wantRunning(t, s.f, s.obj)
	s.wantCriterionUntouched(t)
}

// The criterion's own filing resolves while the stream is running: the stop
// leads to the look that reads it.
func TestAStreamIsStoppedAgainOnItsSpentCriterionOnceNothingElseIsBriefed(t *testing.T) {
	s := restartedBesideACriterion(t)
	s.pass(t)
	s.f.listUnmergeable()

	s.pass(t)

	wantPaused(t, s.f, s.obj)
	if b := s.wantCriterionUntouched(t); b.StoppedAt == nil {
		t.Errorf("criterion = %+v, want the stopped mark", b)
	}

	s.resolve()
	s.f.later(t)

	wantRunning(t, s.f, s.obj)
	if b := blockerOn(t, s.f.state(t, s.obj.ID), s.kind, s.subject); b.Attempts != 0 || b.StoppedAt != nil {
		t.Errorf("criterion = %+v, want it taken up afresh", b)
	}
}

func TestAPassThatMeetsASpentCriterionClearsIt(t *testing.T) {
	s := restartedBesideACriterion(t)
	s.f.loops.mu.Lock()
	s.f.loops.criteria = []objective.Criterion{{ID: spentSubject, State: objective.CriterionMet}}
	s.f.loops.mu.Unlock()

	s.pass(t)

	wantRunning(t, s.f, s.obj)
	for _, b := range s.f.state(t, s.obj.ID).Blockers {
		if b.Kind == s.kind {
			t.Errorf("blocker = %+v, want it cleared", b)
		}
	}
}
