package reconcile

// Phase 40 step 14d, rule 1, "Set aside, not stopped": when the attempts on a
// blocker are spent it is handed over as in step 14c. A blocker whose subject
// names one item (unmergeable_pr, pushed_refs_violation) then pauses the stream
// only when it has no other work. Whether it has is read from the has_work of
// the one environment the template declares as its WorkEnvironment: working, or
// blind (unknown is not nothing), sets the blocker aside and keeps the stream
// going; idle, or no declaration, pauses it as before. A set-aside blocker is
// never briefed, tried or handed over again. A verify_failed blocker's subject
// is a criterion every item shares, so it is never set aside.
//
// In these tests "ticket" is the declared work environment and "inbox" another
// one the stream observes.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

const (
	workEnv      = "ticket"
	otherEnv     = "inbox"
	twoAttempts  = 2
	spentSubject = "tests-pass"
	itemBranch   = "karakuri/phase-90-a"
	nextBranch   = "karakuri/phase-90-b"
)

// workTemplate is a stream that declares workEnv and two attempts per blocker.
func workTemplate() objective.Template {
	return objective.Template{
		ID: "test.objective.set_aside", Domain: "test",
		BlockerAttempts: twoAttempts, WorkEnvironment: workEnv,
	}
}

// workStream is a stream built from tmpl whose branch no fix makes mergeable,
// observing the git ref, the work environment and another one. Its breaker and
// stall limits are out of the way.
func workStream(t *testing.T, tmpl objective.Template) (*fixture, objective.Objective, *requestLog) {
	t.Helper()
	f, obj, log := defaultLimitStream(t, tmpl)
	f.svc.cfg.BreakerFailures = 50
	f.svc.cfg.StallReconciles = 50
	return f, obj, log
}

// defaultLimitStream is workStream with the service's default limits.
func defaultLimitStream(t *testing.T, tmpl objective.Template) (*fixture, objective.Objective, *requestLog) {
	t.Helper()
	f, obj := handoverStream(t, tmpl, 0)
	f.use(t, map[string]string{"git": "aaa", workEnv: "t1", otherEnv: "i1"})
	log := &requestLog{fakeLoop: f.loops}
	f.svc.loops = log
	f.neverMerges(itemBranch)
	return f, obj, log
}

// neverMerges lists these branches as unmergeable, with passes that name a
// diagnosis and a remedy and end failed without making them mergeable.
func (f *fixture) neverMerges(branches ...string) {
	f.listUnmergeable(branches...)
	f.failVerify()
	f.loops.remedy = verifyRemedy
	f.loops.diagnosis = neverClearsDiagnosis
}

// merges is a pass after which no branch is listed as unmergeable.
func (f *fixture) merges() {
	f.listUnmergeable()
	f.verifyGreen()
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
	b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, subject)
	if b.SetAsideAt == nil {
		t.Fatalf("blocker on %q is not set aside: %+v", subject, b)
	}
}

func TestASpentBlockerIsSetAsideWhileTheStreamHasOtherWork(t *testing.T) {
	f, obj, log := workStream(t, workTemplate())
	f.hasWork(workEnv, true)
	spendAttempts(t, f, obj)

	wantRunning(t, f, obj)
	wantSetAside(t, f, obj, itemBranch)
	if hs := handoversOf(t, f, obj); len(hs) != 1 || hs[0].Subject != itemBranch || hs[0].Reason != reconcile.HandoverAttemptsSpent {
		t.Fatalf("handovers = %+v, want one, attempts spent on %s", hs, itemBranch)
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
	if b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, itemBranch); b.Attempts != twoAttempts {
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
	wantSetAside(t, f, obj, itemBranch)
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

// A criterion's ID is shared by every item, so setting it aside would suppress
// the next item's repair: a spent verify_failed blocker stops the stream.
func TestASpentCriterionStopsTheStreamWithOtherWorkAndIsNeverMarked(t *testing.T) {
	f, obj, log := workStream(t, workTemplate())
	f.listUnmergeable()
	f.hasWork(workEnv, true)
	f.fixNeverClears()
	spendAttempts(t, f, obj)

	wantPaused(t, f, obj)
	st := f.state(t, obj.ID)
	if b := blockerOn(t, st, reconcile.BlockerVerifyFailed, spentSubject); b.SetAsideAt != nil {
		t.Errorf("a criterion was set aside: %+v", b)
	}
	if !strings.Contains(st.PausedReason, neverClearsDiagnosis) {
		t.Errorf("paused reason = %q, want the blocker's diagnosis", st.PausedReason)
	}
	if got := log.last(t).SetAside; len(got) != 0 {
		t.Errorf("a pass was told a criterion is set aside: %+v", got)
	}
}

func TestASetAsideBlockerThatClearsAndComesBackStartsFresh(t *testing.T) {
	f, obj, log := workStream(t, workTemplate())
	f.hasWork(workEnv, true)
	spendAttempts(t, f, obj)
	wantSetAside(t, f, obj, itemBranch)

	f.merges()
	f.again(t, obj.ID)
	wantBlockers(t, f.state(t, obj.ID))

	f.neverMerges(itemBranch)
	f.again(t, obj.ID)
	b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, itemBranch)
	if b.SetAsideAt != nil || b.Attempts != 0 {
		t.Fatalf("the blocker came back as %+v, want no mark and no attempts", b)
	}
	f.again(t, obj.ID)
	if u := log.last(t).Unblock; u == nil || u.Subject != itemBranch {
		t.Errorf("brief = %+v, want a new one for %s", u, itemBranch)
	}
}

func TestAnotherBlockerIsBriefedWhileTheFirstIsSetAside(t *testing.T) {
	f, obj, log := workStream(t, workTemplate())
	f.hasWork(workEnv, true)
	spendAttempts(t, f, obj)
	wantSetAside(t, f, obj, itemBranch)

	f.neverMerges(itemBranch, nextBranch)
	f.again(t, obj.ID) // raises the second
	f.again(t, obj.ID)
	// The set-aside blocker has the higher count and is still not chosen.
	if u := log.last(t).Unblock; u == nil || u.Subject != nextBranch {
		t.Fatalf("brief = %+v, want one for %s", u, nextBranch)
	}
	f.again(t, obj.ID)

	wantRunning(t, f, obj)
	wantSetAside(t, f, obj, nextBranch)
}

// The second item's branch and check are its own: the first item's mark covers
// neither.
func TestTheNextItemGetsItsOwnAttemptsAndHandover(t *testing.T) {
	f, obj, log := workStream(t, workTemplate())
	f.hasWork(workEnv, true)
	spendAttempts(t, f, obj)
	wantSetAside(t, f, obj, itemBranch)

	f.neverMerges(itemBranch, nextBranch)
	f.failVerify("ci")
	f.again(t, obj.ID) // raises the second branch and ci
	for range twoAttempts {
		f.again(t, obj.ID)
		if u := log.last(t).Unblock; u == nil || u.Subject != nextBranch {
			t.Fatalf("brief = %+v, want one for %s", u, nextBranch)
		}
	}
	wantSetAside(t, f, obj, nextBranch)
	if b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, nextBranch); b.Attempts != twoAttempts {
		t.Errorf("attempts on %s = %d, want its own %d", nextBranch, b.Attempts, twoAttempts)
	}
	if h := handoversOf(t, f, obj); len(h) != 1 || h[0].Subject != nextBranch || len(h[0].Attempts) != 2*twoAttempts {
		t.Errorf("handovers = %+v, want the unmergeable_pr one on %s with both items' attempts", h, nextBranch)
	}

	for range twoAttempts {
		f.again(t, obj.ID)
		if u := log.last(t).Unblock; u == nil || u.Subject != "ci" {
			t.Fatalf("brief = %+v, want one for ci", u)
		}
	}
	wantPaused(t, f, obj)
	if b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerVerifyFailed, "ci"); b.SetAsideAt != nil || b.Attempts != twoAttempts {
		t.Errorf("ci = %+v, want its own %d attempts and no mark", b, twoAttempts)
	}
	hs := handoversOf(t, f, obj)
	if len(hs) != 2 || hs[1].Subject != "ci" || len(hs[1].Attempts) != twoAttempts {
		t.Errorf("handovers = %+v, want a second one on ci with its own attempts", hs)
	}
}

// The failed passes counted until a set-aside were spent on that item.
func TestASetAsideStartsTheBreakerCountAfresh(t *testing.T) {
	f, obj, _ := defaultLimitStream(t, workTemplate())
	f.hasWork(workEnv, true)
	spendAttempts(t, f, obj) // the raising pass is a failed one
	wantSetAside(t, f, obj, itemBranch)

	for range f.svc.cfg.BreakerFailures - 1 {
		f.again(t, obj.ID)
	}
	wantRunning(t, f, obj)

	f.again(t, obj.ID)
	if st := f.state(t, obj.ID); !st.Paused || st.ConsecutiveFailures != f.svc.cfg.BreakerFailures {
		t.Errorf("paused = %t after %d consecutive failures, want the breaker at %d",
			st.Paused, st.ConsecutiveFailures, f.svc.cfg.BreakerFailures)
	}
}

// So were the passes that did not improve the score.
func TestASetAsideStartsTheScoreStreakAfresh(t *testing.T) {
	f, obj, _ := defaultLimitStream(t, workTemplate())
	f.hasWork(workEnv, true)
	// A pass that ends without failing and without converging is flat.
	f.loops.status = objective.StatusCompleted
	for range twoAttempts {
		f.again(t, obj.ID)
	}
	f.failVerify() // the last attempt ends by name, which moves no counter
	f.again(t, obj.ID)
	wantSetAside(t, f, obj, itemBranch)

	f.loops.status = objective.StatusCompleted
	for range f.svc.cfg.StallReconciles - 1 {
		f.again(t, obj.ID)
	}
	wantRunning(t, f, obj)

	f.again(t, obj.ID)
	if st := f.state(t, obj.ID); !st.Paused || st.ScoreStreak != f.svc.cfg.StallReconciles {
		t.Errorf("paused = %t with score_streak = %d, want the stall detector at %d",
			st.Paused, st.ScoreStreak, f.svc.cfg.StallReconciles)
	}
}

func TestSettingABlockerAsideWritesOneAuditRow(t *testing.T) {
	f, obj, _ := workStream(t, workTemplate())
	f.hasWork(workEnv, true)
	spendAttempts(t, f, obj)
	f.again(t, obj.ID)

	rows, err := f.store.ListToolEvents(context.Background(), storage.ToolEventFilter{
		ObjectiveID: string(obj.ID), Kind: storage.ToolEventSetAside,
	})
	if err != nil {
		t.Fatalf("list audit rows: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("set_aside rows = %+v, want one", rows)
	}
	var got struct {
		Kind      string `json:"kind"`
		Subject   string `json:"subject"`
		Attempts  int    `json:"attempts"`
		Diagnosis string `json:"diagnosis"`
	}
	if err := json.Unmarshal([]byte(rows[0].PayloadJSON), &got); err != nil {
		t.Fatalf("payload %q: %v", rows[0].PayloadJSON, err)
	}
	if got.Kind != string(reconcile.BlockerUnmergeable) || got.Subject != itemBranch ||
		got.Attempts != twoAttempts || got.Diagnosis != neverClearsDiagnosis {
		t.Errorf("payload = %+v, want %s on %s, %d attempts, %q",
			got, reconcile.BlockerUnmergeable, itemBranch, twoAttempts, neverClearsDiagnosis)
	}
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
			f.listUnmergeable()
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
	wantSetAside(t, f, obj, itemBranch)

	if err := f.svc.Pause(context.Background(), obj.ID, "owner", "looking"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	if err := f.svc.Resume(context.Background(), obj.ID, "owner"); err != nil {
		t.Fatalf("resume: %v", err)
	}

	b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, itemBranch)
	if b.SetAsideAt != nil || b.Attempts != 0 {
		t.Fatalf("after resume the blocker is %+v, want no mark and fresh attempts", b)
	}
	f.again(t, obj.ID)
	if u := log.last(t).Unblock; u == nil || u.Subject != itemBranch {
		t.Errorf("brief = %+v, want one for %s", u, itemBranch)
	}
}

func TestTheSetAsideMarkSurvivesASaveAndARead(t *testing.T) {
	f, obj := plainStream(t)
	at := time.Date(2026, 3, 4, 13, 0, 0, 0, time.UTC)
	st := f.state(t, obj.ID)
	st.Blockers = []reconcile.Blocker{{
		Kind: reconcile.BlockerUnmergeable, Subject: itemBranch, Count: 3,
		SetAsideAt: &at, FirstSeen: at, LastSeen: at,
	}}
	if err := f.store.SaveReconcileState(context.Background(), st); err != nil {
		t.Fatalf("save state: %v", err)
	}

	got := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, itemBranch).SetAsideAt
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
	marked := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, itemBranch).SetAsideAt
	if marked == nil {
		t.Fatal("the blocker is not set aside")
	}

	for range 2 {
		f.again(t, obj.ID)
		got := log.last(t).SetAside
		if len(got) != 1 || got[0].Kind != string(reconcile.BlockerUnmergeable) ||
			got[0].Subject != itemBranch || !got[0].At.Equal(*marked) {
			t.Fatalf("set aside on the request = %+v, want %s on %s at %s",
				got, reconcile.BlockerUnmergeable, itemBranch, marked)
		}
	}

	f.merges()
	f.again(t, obj.ID) // reads it cleared
	f.again(t, obj.ID)
	if got := log.last(t).SetAside; len(got) != 0 {
		t.Errorf("a cleared blocker is still on the request: %+v", got)
	}
}
