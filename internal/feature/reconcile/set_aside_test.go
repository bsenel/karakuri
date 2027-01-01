package reconcile

// Phase 40 step 14d, rule 1, "Set aside, not stopped": when the attempts on a
// blocker are spent it is handed over as in step 14c, and the stream is paused
// only when it has no other work. Whether it has is read from the has_work of
// the one environment the template declares as its WorkEnvironment: working, or
// blind (unknown is not nothing), sets the blocker aside and keeps the stream
// going; idle, or no declaration, pauses it as before. A set-aside blocker is
// never briefed, tried or handed over again.
//
// In these tests "ticket" is the declared work environment and "inbox" another
// one the stream observes.

import (
	"context"
	"testing"
	"time"

	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

const (
	workEnv      = "ticket"
	otherEnv     = "inbox"
	twoAttempts  = 2
	spentSubject = "tests-pass"
)

// workTemplate is a stream that declares workEnv and two attempts per blocker.
func workTemplate() objective.Template {
	return objective.Template{
		ID: "test.objective.set_aside", Domain: "test",
		BlockerAttempts: twoAttempts, WorkEnvironment: workEnv,
	}
}

// workStream is a stream built from tmpl whose fix never clears the signal,
// observing the git ref, the work environment and another one.
func workStream(t *testing.T, tmpl objective.Template) (*fixture, objective.Objective, *requestLog) {
	t.Helper()
	f, obj := handoverStream(t, tmpl, 50)
	f.svc.cfg.StallReconciles = 50
	f.use(t, map[string]string{"git": "aaa", workEnv: "t1", otherEnv: "i1"})
	log := &requestLog{fakeLoop: f.loops}
	f.svc.loops = log
	f.fixNeverClears()
	return f, obj, log
}

// hasWork sets what an environment's snapshot says about work.
func (f *fixture) hasWork(id string, work bool) {
	for _, e := range f.envs {
		if e.id == id {
			e.state = map[string]any{"has_work": work}
		}
	}
}

// spendAttempts runs the pass that raises a blocker and then the template's
// two diagnose-and-fix passes on it.
func spendAttempts(t *testing.T, f *fixture, obj objective.Objective) {
	t.Helper()
	for i := 0; i <= twoAttempts; i++ {
		f.again(t, obj.ID)
	}
}

func wantRunning(t *testing.T, f *fixture, obj objective.Objective) {
	t.Helper()
	if st := f.state(t, obj.ID); st.Paused {
		t.Fatalf("stream is paused (%q), want the blocker set aside and the stream running", st.PausedReason)
	}
	if got := f.objectiveStatus(t, obj.ID); got == objective.StatusBlocked {
		t.Fatalf("objective status = %q, want it not blocked", got)
	}
}

func wantPaused(t *testing.T, f *fixture, obj objective.Objective) {
	t.Helper()
	if st := f.state(t, obj.ID); !st.Paused {
		t.Fatalf("stream is not paused, want it paused on its spent blocker: %+v", st.Blockers)
	}
	if got := f.objectiveStatus(t, obj.ID); got != objective.StatusBlocked {
		t.Fatalf("objective status = %q, want blocked", got)
	}
}

func wantSetAside(t *testing.T, f *fixture, obj objective.Objective, subject string) {
	t.Helper()
	b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerVerifyFailed, subject)
	if b.SetAsideAt == nil {
		t.Fatalf("blocker on %q is not set aside: %+v", subject, b)
	}
}

func TestASpentBlockerIsSetAsideWhileTheStreamHasOtherWork(t *testing.T) {
	f, obj, log := workStream(t, workTemplate())
	f.hasWork(workEnv, true)
	spendAttempts(t, f, obj)

	wantRunning(t, f, obj)
	wantSetAside(t, f, obj, spentSubject)
	if hs := handoversOf(t, f, obj); len(hs) != 1 || hs[0].Subject != spentSubject || hs[0].Reason != reconcile.HandoverAttemptsSpent {
		t.Fatalf("handovers = %+v, want one, attempts spent on %s", hs, spentSubject)
	}

	runs := f.loops.count()
	f.again(t, obj.ID)
	f.again(t, obj.ID)
	if got := f.loops.count(); got != runs+2 {
		t.Fatalf("%d passes ran after the blocker was set aside, want 2", got-runs)
	}
	if u := log.last(t).Unblock; u != nil {
		t.Errorf("a set-aside blocker was briefed again: %+v", u)
	}
	wantRunning(t, f, obj)
	if b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerVerifyFailed, spentSubject); b.Attempts != twoAttempts {
		t.Errorf("attempts = %d on a set-aside blocker, want %d", b.Attempts, twoAttempts)
	}
	if hs := handoversOf(t, f, obj); len(hs) != 1 || len(hs[0].Attempts) != twoAttempts {
		t.Errorf("handovers = %+v, want the one handover with %d attempts", hs, twoAttempts)
	}
}

// Unknown is not nothing: a work environment that cannot see does not stop the
// stream.
func TestABlindWorkEnvironmentSetsTheBlockerAside(t *testing.T) {
	f, obj, _ := workStream(t, workTemplate())
	f.move(workEnv, "") // no SHA: the environment is blind
	spendAttempts(t, f, obj)

	wantRunning(t, f, obj)
	wantSetAside(t, f, obj, spentSubject)
}

func TestASpentBlockerStopsAStreamWithNoOtherWork(t *testing.T) {
	undeclared := workTemplate()
	undeclared.WorkEnvironment = ""
	for _, tc := range []struct {
		name  string
		tmpl  objective.Template
		work  bool // the declared environment has work
		other bool // the other environment has work
	}{
		{name: "the work environment is idle", tmpl: workTemplate()},
		{name: "only another environment has work", tmpl: workTemplate(), other: true},
		{name: "the template declares no work environment", tmpl: undeclared, work: true, other: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, obj, _ := workStream(t, tc.tmpl)
			f.hasWork(workEnv, tc.work)
			f.hasWork(otherEnv, tc.other)
			spendAttempts(t, f, obj)

			wantPaused(t, f, obj)
			if hs := handoversOf(t, f, obj); len(hs) != 1 {
				t.Errorf("handovers = %+v, want one", hs)
			}
		})
	}
}

// A blocker set aside first stops the stream on a later pass that ran to its
// end, still raises it and finds the work environment idle.
func TestASetAsideBlockerStopsTheStreamOnceTheOtherWorkIsGone(t *testing.T) {
	f, obj, _ := workStream(t, workTemplate())
	f.hasWork(workEnv, true)
	spendAttempts(t, f, obj)
	wantRunning(t, f, obj)

	f.hasWork(workEnv, false)
	f.again(t, obj.ID)

	wantPaused(t, f, obj)
	if hs := handoversOf(t, f, obj); len(hs) != 1 || len(hs[0].Attempts) != twoAttempts {
		t.Errorf("handovers = %+v, want still the one handover with %d attempts", hs, twoAttempts)
	}
}

// A pass that stopped to ask a person did not run to its end, so it settles
// nothing about a set-aside blocker.
func TestAnEscalatedPassDoesNotStopTheStreamOnASetAsideBlocker(t *testing.T) {
	f, obj, _ := workStream(t, workTemplate())
	f.hasWork(workEnv, true)
	spendAttempts(t, f, obj)
	wantRunning(t, f, obj)

	f.hasWork(workEnv, false)
	f.loops.paused = true
	f.again(t, obj.ID)

	wantRunning(t, f, obj)
}

// A criterion's blocker stays listed until it is met, so a pass that did not
// raise it again says nothing about it and does not stop the stream.
func TestAPassThatDidNotRaiseTheSetAsideBlockerDoesNotStopTheStream(t *testing.T) {
	for _, tc := range []struct {
		name string
		pass func(*fakeLoop)
	}{
		{"the pass errored", func(l *fakeLoop) { l.outcome = coreloop.RunErrored }},
		{"the criterion was inconclusive", func(l *fakeLoop) {
			l.criteria = []objective.Criterion{{ID: spentSubject, State: objective.CriterionInconclusive}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, obj, _ := workStream(t, workTemplate())
			f.hasWork(workEnv, true)
			spendAttempts(t, f, obj)
			wantSetAside(t, f, obj, spentSubject)

			f.hasWork(workEnv, false)
			tc.pass(f.loops)
			f.again(t, obj.ID)

			wantRunning(t, f, obj)
			wantSetAside(t, f, obj, spentSubject)

			f.loops.outcome = ""
			f.fixNeverClears()
			f.again(t, obj.ID)
			wantPaused(t, f, obj)
		})
	}
}

func TestASetAsideBlockerThatClearsAndComesBackStartsFresh(t *testing.T) {
	f, obj, log := workStream(t, workTemplate())
	f.hasWork(workEnv, true)
	spendAttempts(t, f, obj)
	wantSetAside(t, f, obj, spentSubject)

	f.verifyGreen(spentSubject)
	f.again(t, obj.ID)
	wantBlockers(t, f.state(t, obj.ID))

	f.fixNeverClears()
	f.again(t, obj.ID)
	b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerVerifyFailed, spentSubject)
	if b.SetAsideAt != nil || b.Attempts != 0 {
		t.Fatalf("the blocker came back as %+v, want no mark and no attempts", b)
	}
	f.again(t, obj.ID)
	if u := log.last(t).Unblock; u == nil || u.Subject != spentSubject {
		t.Errorf("brief = %+v, want a new one for %s", u, spentSubject)
	}
}

func TestAnotherBlockerIsBriefedWhileTheFirstIsSetAside(t *testing.T) {
	f, obj, log := workStream(t, workTemplate())
	f.hasWork(workEnv, true)
	spendAttempts(t, f, obj)
	wantSetAside(t, f, obj, spentSubject)

	f.failVerify(spentSubject, "lint")
	f.again(t, obj.ID) // raises lint
	f.again(t, obj.ID)
	// The set-aside blocker has the higher count and is still not chosen.
	if u := log.last(t).Unblock; u == nil || u.Subject != "lint" {
		t.Fatalf("brief = %+v, want one for lint", u)
	}
	f.again(t, obj.ID)

	wantRunning(t, f, obj)
	wantSetAside(t, f, obj, "lint")
}

// A plan_error, a plan_refused and a no_progress blocker have the objective
// itself as subject, so there is no item to set aside.
func TestABlockerOnTheObjectiveItselfStillStopsTheStream(t *testing.T) {
	for _, tc := range []struct {
		kind   reconcile.BlockerKind
		before int // passes before the one that first raises the blocker
		fail   func(*fakeLoop)
	}{
		{reconcile.BlockerPlanError, 0, func(l *fakeLoop) { l.runOutcome = coreloop.RunErrored }},
		{reconcile.BlockerPlanRefused, 0, func(l *fakeLoop) { l.refused = "outside the bounds" }},
		{reconcile.BlockerNoProgress, noProgressPasses - 1, func(*fakeLoop) {}},
	} {
		t.Run(string(tc.kind), func(t *testing.T) {
			f, obj, _ := workStream(t, workTemplate())
			f.hasWork(workEnv, true)
			f.failVerify() // a failed pass with no criterion unmet
			f.loops.failure = "the pass failed"
			tc.fail(f.loops)
			for i := 0; i < tc.before; i++ {
				f.again(t, obj.ID)
			}
			spendAttempts(t, f, obj)

			wantPaused(t, f, obj)
			if b := blockerOn(t, f.state(t, obj.ID), tc.kind, string(obj.ID)); b.SetAsideAt != nil {
				t.Errorf("the objective itself was set aside: %+v", b)
			}
		})
	}
}

func TestResumeClearsTheSetAsideMark(t *testing.T) {
	f, obj, log := workStream(t, workTemplate())
	f.hasWork(workEnv, true)
	spendAttempts(t, f, obj)
	wantSetAside(t, f, obj, spentSubject)

	if err := f.svc.Pause(context.Background(), obj.ID, "owner", "looking"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	if err := f.svc.Resume(context.Background(), obj.ID, "owner"); err != nil {
		t.Fatalf("resume: %v", err)
	}

	b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerVerifyFailed, spentSubject)
	if b.SetAsideAt != nil || b.Attempts != 0 {
		t.Fatalf("after resume the blocker is %+v, want no mark and fresh attempts", b)
	}
	f.again(t, obj.ID)
	if u := log.last(t).Unblock; u == nil || u.Subject != spentSubject {
		t.Errorf("brief = %+v, want one for %s", u, spentSubject)
	}
}

func TestTheSetAsideMarkSurvivesASaveAndARead(t *testing.T) {
	f, obj := plainStream(t)
	at := time.Date(2026, 3, 4, 13, 0, 0, 0, time.UTC)
	st := f.state(t, obj.ID)
	st.Blockers = []reconcile.Blocker{{
		Kind: reconcile.BlockerVerifyFailed, Subject: spentSubject, Count: 3,
		SetAsideAt: &at, FirstSeen: at, LastSeen: at,
	}}
	if err := f.store.SaveReconcileState(context.Background(), st); err != nil {
		t.Fatalf("save state: %v", err)
	}

	got := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerVerifyFailed, spentSubject).SetAsideAt
	if got == nil || !got.Equal(at) {
		t.Errorf("set_aside_at = %v, want %v", got, at)
	}
}

// Every pass is told what is set aside, so its planner can leave it alone.
func TestEveryPassCarriesWhatIsSetAside(t *testing.T) {
	f, obj, log := workStream(t, workTemplate())
	f.hasWork(workEnv, true)
	spendAttempts(t, f, obj)
	if got := log.last(t).SetAside; len(got) != 0 {
		t.Fatalf("a pass before the blocker was set aside carries %+v", got)
	}
	marked := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerVerifyFailed, spentSubject).SetAsideAt
	if marked == nil {
		t.Fatal("the blocker is not set aside")
	}

	for range 2 {
		f.again(t, obj.ID)
		got := log.last(t).SetAside
		if len(got) != 1 || got[0].Kind != string(reconcile.BlockerVerifyFailed) ||
			got[0].Subject != spentSubject || !got[0].At.Equal(*marked) {
			t.Fatalf("set aside on the request = %+v, want %s on %s at %s",
				got, reconcile.BlockerVerifyFailed, spentSubject, marked)
		}
	}

	f.verifyGreen(spentSubject)
	f.again(t, obj.ID) // reads it cleared
	f.again(t, obj.ID)
	if got := log.last(t).SetAside; len(got) != 0 {
		t.Errorf("a cleared blocker is still on the request: %+v", got)
	}
}
