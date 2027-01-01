package reconcile

// Phase 40 step 14d, rules 1 and 4: a ref the work environment lists in
// "unmergeable_report_only" has no problem but main's own defect, so its only
// remedy is a report. It is handed over at the first sight with no attempt
// spent, naming the failing job and saying that it also fails on main, is set
// aside or stops the stream as a spent blocker does, and is handed over once
// for each failing check of main. "unmergeable_report_only_checks" holds the
// failing check names by ref.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

const (
	brokenRef   = "karakuri/phase-99-x"
	secondRef   = "karakuri/phase-99-y"
	mainJob     = "race-detector"
	otherJob    = "integration-suite"
	personNotes = "looking"
)

// sensedWork is what the work environment says on the next pass: whether it
// has work, the refs that cannot be merged, and, by ref, the failing checks of
// those that fail only with main. A nil reportOnly leaves both new keys out.
func (f *fixture) sensedWork(work bool, refs []string, reportOnly map[string][]string) {
	for _, e := range f.envs {
		if e.id != workEnv {
			continue
		}
		e.state = map[string]any{"has_work": work, "unmergeable_prs": slices.Sorted(slices.Values(refs))}
		if reportOnly != nil {
			e.state["unmergeable_report_only"] = slices.Sorted(maps.Keys(reportOnly))
			e.state["unmergeable_report_only_checks"] = maps.Clone(reportOnly)
		}
	}
}

// onlyMains lists ref as failing nothing but the given checks of main.
func onlyMains(ref string, checks ...string) map[string][]string {
	return map[string][]string{ref: checks}
}

func reportStream(t *testing.T) (*fixture, objective.Objective, *requestLog) {
	t.Helper()
	f, obj := handoverStream(t, workTemplate(), 50)
	f.svc.cfg.StallReconciles = 50
	f.use(t, map[string]string{"git": "aaa", workEnv: "t1"})
	log := &requestLog{fakeLoop: f.loops}
	f.svc.loops = log
	return f, obj, log
}

// next runs one more pass after a new commit, so that no_progress, which is
// not what these tests are about, is never raised.
func next(t *testing.T, f *fixture, obj objective.Objective) {
	t.Helper()
	f.move(refEnvironment, fmt.Sprintf("tip-%d", f.clock.Unix()))
	f.again(t, obj.ID)
}

// wantReported asserts the one handover of the stream: about ref, with no
// attempt, naming job and saying that it fails on main too.
func wantReported(t *testing.T, f *fixture, obj objective.Objective, ref, job string) reconcile.Handover {
	t.Helper()
	hs := handoversOf(t, f, obj)
	if len(hs) != 1 {
		t.Fatalf("handovers = %+v, want one", hs)
	}
	h := hs[0]
	if h.Kind != reconcile.BlockerUnmergeable || h.Subject != ref {
		t.Fatalf("handover = %+v, want %s on %s", h, reconcile.BlockerUnmergeable, ref)
	}
	if len(h.Attempts) != 0 {
		t.Errorf("the handover records attempts %+v, want none", h.Attempts)
	}
	if !strings.Contains(h.Diagnosis, job) || !strings.Contains(h.Diagnosis, "main") {
		t.Errorf("diagnosis = %q, want it to name %s and say it also fails on main", h.Diagnosis, job)
	}
	return h
}

func wantNoAttempt(t *testing.T, f *fixture, obj objective.Objective, ref string) reconcile.Blocker {
	t.Helper()
	b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, ref)
	if b.Attempts != 0 || len(b.Tried) != 0 {
		t.Errorf("blocker on %s counts %d attempts and records %+v, want none", ref, b.Attempts, b.Tried)
	}
	return b
}

func wantReportedAside(t *testing.T, f *fixture, obj objective.Objective, ref string) {
	t.Helper()
	if b := wantNoAttempt(t, f, obj, ref); b.SetAsideAt == nil {
		t.Fatalf("blocker on %s is not set aside: %+v", ref, b)
	}
}

func TestAReportOnlyRefIsHandedOverAtFirstSightAndSetAside(t *testing.T) {
	f, obj, log := reportStream(t)
	f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))

	f.again(t, obj.ID)

	wantReported(t, f, obj, brokenRef, mainJob)
	wantReportedAside(t, f, obj, brokenRef)
	wantRunning(t, f, obj)

	for range 3 {
		next(t, f, obj)
		if u := log.last(t).Unblock; u != nil {
			t.Fatalf("a report-only blocker was briefed: %+v", u)
		}
	}
	if got := f.loops.count(); got != 4 {
		t.Errorf("the loop ran %d times, want 4: the stream goes on", got)
	}
	wantReported(t, f, obj, brokenRef, mainJob)
	wantReportedAside(t, f, obj, brokenRef)
	wantRunning(t, f, obj)
}

// Unknown is not nothing, as for a spent blocker.
func TestAReportOnlyRefIsSetAsideWhenTheWorkEnvironmentIsBlind(t *testing.T) {
	f, obj, _ := reportStream(t)
	// The refs are listed by an environment that still sees; the declared work
	// environment does not.
	f.use(t, map[string]string{"git": "aaa", "inbox": "i1", workEnv: ""})
	for _, e := range f.envs {
		if e.id == "inbox" {
			e.state = map[string]any{
				"unmergeable_prs":                []string{brokenRef},
				"unmergeable_report_only":        []string{brokenRef},
				"unmergeable_report_only_checks": onlyMains(brokenRef, mainJob),
			}
		}
	}

	f.again(t, obj.ID)

	wantReportedAside(t, f, obj, brokenRef)
	wantRunning(t, f, obj)
}

func TestAReportOnlyRefStopsAStreamWithNoOtherWork(t *testing.T) {
	f, obj, _ := reportStream(t)
	f.sensedWork(false, []string{brokenRef}, onlyMains(brokenRef, mainJob))

	f.again(t, obj.ID)

	wantPaused(t, f, obj)
	wantReported(t, f, obj, brokenRef, mainJob)
	wantNoAttempt(t, f, obj, brokenRef)
	if got := f.state(t, obj.ID).PausedReason; !strings.HasPrefix(got, "blocked on ") || !strings.Contains(got, mainJob) {
		t.Errorf("paused reason = %q, want \"blocked on\" naming %s", got, mainJob)
	}
	if got := f.loops.count(); got != 1 {
		t.Errorf("the loop ran %d times, want 1", got)
	}
}

// A ref first seen as the branch's own failure, and so due to be briefed, is
// not briefed once the pass's own reading lists it as report-only.
func TestARefThatTurnsReportOnlyIsNotBriefed(t *testing.T) {
	f, obj, log := reportStream(t)
	f.sensedWork(true, []string{brokenRef}, map[string][]string{})
	f.again(t, obj.ID)

	f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))
	next(t, f, obj)

	if u := log.last(t).Unblock; u != nil {
		t.Errorf("a report-only blocker was briefed: %+v", u)
	}
	wantReported(t, f, obj, brokenRef, mainJob)
	wantReportedAside(t, f, obj, brokenRef)
}

func TestTheBranchsOwnFailureIsBriefedBesideAReportOnlyOne(t *testing.T) {
	f, obj, log := reportStream(t)
	f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))
	f.again(t, obj.ID)

	// The report-only blocker is the older one with the higher count.
	f.sensedWork(true, []string{brokenRef, secondRef}, onlyMains(brokenRef, mainJob))
	next(t, f, obj)
	next(t, f, obj)

	if u := log.last(t).Unblock; u == nil || u.Subject != secondRef {
		t.Fatalf("brief = %+v, want one for %s", u, secondRef)
	}
	wantReportedAside(t, f, obj, brokenRef)
}

// besideAReportOnlyRef is a stream with no other work, after the pass that
// first saw brokenRef, report-only, and secondRef, failing on its own.
func besideAReportOnlyRef(t *testing.T) (*fixture, objective.Objective, *requestLog) {
	t.Helper()
	f, obj, log := reportStream(t)
	f.sensedWork(false, []string{brokenRef, secondRef}, onlyMains(brokenRef, mainJob))
	f.again(t, obj.ID)
	return f, obj, log
}

// Unmergeable refs are not "work", and one that can still be repaired is
// something to go on with all the same.
func TestAReportOnlyRefIsSetAsideWhileAnotherRefCanBeRepaired(t *testing.T) {
	f, obj, log := besideAReportOnlyRef(t)

	wantRunning(t, f, obj)
	wantReportedAside(t, f, obj, brokenRef)

	next(t, f, obj)
	if u := log.last(t).Unblock; u == nil || u.Subject != secondRef {
		t.Fatalf("brief = %+v, want one for %s", u, secondRef)
	}
	wantRunning(t, f, obj)

	t.Run("the other ref is repaired", func(t *testing.T) {
		f, obj, _ := besideAReportOnlyRef(t)
		f.sensedWork(false, []string{brokenRef}, onlyMains(brokenRef, mainJob))
		next(t, f, obj)

		wantPaused(t, f, obj)
		if got := f.state(t, obj.ID).PausedReason; !strings.Contains(got, mainJob) {
			t.Errorf("paused reason = %q, want it to name %s", got, mainJob)
		}
	})
	t.Run("the other ref's attempts are spent", func(t *testing.T) {
		// f has made the first of workTemplate's two attempts on secondRef.
		next(t, f, obj)

		wantPaused(t, f, obj)
		b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, secondRef)
		if b.Attempts != twoAttempts || b.SetAsideAt != nil {
			t.Errorf("blocker = %+v, want the stream stopped on it after %d attempts", b, twoAttempts)
		}
	})
}

// The same for a spent blocker: the stream is paused only when there is
// nothing else it can do.
func TestASpentRefIsSetAsideWhileAnotherRefCanBeRepaired(t *testing.T) {
	f, obj, log := reportStream(t)
	f.sensedWork(false, []string{brokenRef}, map[string][]string{})
	f.again(t, obj.ID)
	next(t, f, obj)

	f.sensedWork(false, []string{brokenRef, secondRef}, map[string][]string{})
	next(t, f, obj)

	wantRunning(t, f, obj)
	wantSetAside(t, f, obj, brokenRef)
	next(t, f, obj)
	if u := log.last(t).Unblock; u == nil || u.Subject != secondRef {
		t.Errorf("brief = %+v, want one for %s", u, secondRef)
	}
}

// A ref another objective answers for is nothing this stream can repair.
func TestARefTheObjectiveDoesNotAnswerForKeepsNoStreamRunning(t *testing.T) {
	f, obj, _ := reportStream(t)
	other := declareStream(t, f, "other", "twin-1", "", "24h")
	other.Refs = []string{secondRef}
	if err := f.store.SaveObjective(context.Background(), other); err != nil {
		t.Fatalf("save objective: %v", err)
	}
	f.sensedWork(false, []string{brokenRef, secondRef}, onlyMains(brokenRef, mainJob))

	f.again(t, obj.ID)

	wantPaused(t, f, obj)
}

// The planner is told a check of main is handed over, so it is, for a ref set
// aside because its attempts were spent too. That ref keeps its own mark.
func TestACheckOfMainIsHandedOverForASpentRefToo(t *testing.T) {
	f, obj, _ := reportStream(t)
	f.sensedWork(true, []string{brokenRef}, map[string][]string{})
	f.again(t, obj.ID)
	next(t, f, obj)
	next(t, f, obj)
	wantSetAside(t, f, obj, brokenRef)
	spent := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, brokenRef)

	f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))
	next(t, f, obj)

	hs := handoversOf(t, f, obj)
	if len(hs) != 1 || hs[0].Reason != reconcile.HandoverAttemptsSpent {
		t.Fatalf("handovers = %+v, want the spent one", hs)
	}
	if !slices.Equal(hs[0].Checks, []string{mainJob}) || !strings.Contains(hs[0].Diagnosis, mainJob) {
		t.Errorf("handover checks = %v, diagnosis %q; want %s", hs[0].Checks, hs[0].Diagnosis, mainJob)
	}
	b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, brokenRef)
	if len(b.FailsOnMain) != 0 || b.Attempts != spent.Attempts || b.SetAsideAt == nil || !b.SetAsideAt.Equal(*spent.SetAsideAt) {
		t.Errorf("blocker = %+v, want it as it was: %+v", b, spent)
	}
}

// reportWake is the handing stream of wakeStreams with a work environment, and
// a filing stream that ran before anything was broken.
func reportWake(t *testing.T) (*fixture, objective.Objective, objective.Objective) {
	t.Helper()
	f := newFixture(t, Config{BreakerFailures: 50, StallReconciles: 50, MaxConcurrent: 10})
	reg := domain.NewRegistry()
	handing := workTemplate()
	handing.ID = handingTemplate
	pack := &limitsPack{templates: []objective.Template{
		handing,
		{ID: filingTemplate, Domain: "test", TakesHandovers: true},
	}}
	if err := reg.Register(context.Background(), pack, domain.Config{}); err != nil {
		t.Fatalf("register pack: %v", err)
	}
	f.svc.domReg = reg
	f.use(t, map[string]string{"git": "aaa", workEnv: "t1"})
	obj := declareStream(t, f, "obj-1", "twin-1", handingTemplate, "1h")
	return f, obj, filer(t, f)
}

func TestAReportOnlyRefMakesTheFilingStreamDueAtOnce(t *testing.T) {
	f, obj, files := reportWake(t)
	f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))

	f.again(t, obj.ID)

	st := f.state(t, files.ID)
	if st.NextReconcileAt == nil || st.NextReconcileAt.After(f.clock) {
		t.Errorf("next_reconcile_at = %v, want a reconcile due by %s", st.NextReconcileAt, f.clock)
	}
	wantWoken(t, f, files.ID)
}

// firstReport runs the pass that hands mainJob over and then lets the filing
// stream take it up while nothing is broken in its sight, so that it neither
// raises the blocker itself nor stays due.
func firstReport(t *testing.T, f *fixture, obj, files objective.Objective) reconcile.Handover {
	t.Helper()
	f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))
	f.again(t, obj.ID)
	h := wantReported(t, f, obj, brokenRef, mainJob)
	f.sensedWork(true, nil, map[string][]string{})
	wantWoken(t, f, files.ID)
	return h
}

func TestAReportOnlyCheckIsHandedOverOnce(t *testing.T) {
	for _, tc := range []struct {
		name       string
		refs       []string
		reportOnly map[string][]string
	}{
		{"later passes still see it", []string{brokenRef}, onlyMains(brokenRef, mainJob)},
		{"a second pull request fails on the same check", []string{brokenRef, secondRef},
			map[string][]string{brokenRef: {mainJob}, secondRef: {mainJob}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, obj, files := reportWake(t)
			first := firstReport(t, f, obj, files)
			due := f.state(t, files.ID).NextDueAt

			f.sensedWork(true, tc.refs, tc.reportOnly)
			next(t, f, obj)
			next(t, f, obj)

			h := wantReported(t, f, obj, brokenRef, mainJob)
			if !h.At.Equal(first.At) {
				t.Errorf("the handover's evidence time moved from %s to %s", first.At, h.At)
			}
			if len(h.Cleared) != 0 {
				t.Errorf("the handover holds clears %v, want none", h.Cleared)
			}
			for _, ref := range tc.refs {
				wantReportedAside(t, f, obj, ref)
			}
			if got := f.state(t, files.ID).NextDueAt; !sameTime(due, got) {
				t.Errorf("the filing stream's next_due_at moved from %v to %v", due, got)
			}
			wantWoken(t, f)
		})
	}
}

func TestADifferentCheckOfMainAddsEvidence(t *testing.T) {
	f, obj, files := reportWake(t)
	first := firstReport(t, f, obj, files)

	f.sensedWork(true, []string{brokenRef, secondRef},
		map[string][]string{brokenRef: {mainJob}, secondRef: {otherJob}})
	next(t, f, obj)

	hs := handoversOf(t, f, obj)
	if len(hs) != 1 {
		t.Fatalf("handovers = %+v, want still one for the kind", hs)
	}
	if !hs[0].At.After(first.At) {
		t.Errorf("the handover's evidence time is still %s, want it moved", hs[0].At)
	}
	if !strings.Contains(hs[0].Diagnosis, otherJob) {
		t.Errorf("diagnosis = %q, want it to name %s", hs[0].Diagnosis, otherJob)
	}
	if len(hs[0].Attempts) != 0 {
		t.Errorf("the handover records attempts %+v, want none", hs[0].Attempts)
	}
	wantReportedAside(t, f, obj, secondRef)
	wantWoken(t, f, files.ID)
}

// Main is repaired and the branch still fails: the failure is the branch's now.
func TestARefNoLongerReportOnlyGetsFreshAttempts(t *testing.T) {
	f, obj, log := reportStream(t)
	f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))
	f.again(t, obj.ID)
	wantReportedAside(t, f, obj, brokenRef)

	f.sensedWork(true, []string{brokenRef}, map[string][]string{})
	next(t, f, obj)
	b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, brokenRef)
	if b.SetAsideAt != nil || b.Attempts > 1 {
		t.Fatalf("the blocker is %+v, want no mark and fresh attempts", b)
	}
	next(t, f, obj)
	if u := log.last(t).Unblock; u == nil || u.Subject != brokenRef {
		t.Errorf("brief = %+v, want one for %s", u, brokenRef)
	}
}

func TestAReportOnlyRefNoLongerListedClears(t *testing.T) {
	f, obj, _ := reportStream(t)
	f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))
	f.again(t, obj.ID)

	f.sensedWork(true, nil, map[string][]string{})
	next(t, f, obj)

	wantBlockers(t, f.state(t, obj.ID))
}

func TestAReportOnlyRefTheObjectiveDoesNotAnswerForIsNotHandedOver(t *testing.T) {
	f, obj, _ := reportStream(t)
	other := declareStream(t, f, "other", "twin-1", "", "24h")
	other.Refs = []string{secondRef}
	if err := f.store.SaveObjective(context.Background(), other); err != nil {
		t.Fatalf("save objective: %v", err)
	}
	f.sensedWork(true, []string{brokenRef, secondRef},
		map[string][]string{brokenRef: {mainJob}, secondRef: {otherJob}})

	f.again(t, obj.ID)

	h := wantReported(t, f, obj, brokenRef, mainJob)
	if strings.Contains(h.Diagnosis, otherJob) {
		t.Errorf("diagnosis = %q names the check of a ref another objective answers for", h.Diagnosis)
	}
	wantBlockers(t, f.state(t, obj.ID), reconcile.Blocker{Kind: reconcile.BlockerUnmergeable, Subject: brokenRef})
}

func TestAPassThatSettledNothingHandsNoReportOnlyRefOver(t *testing.T) {
	for _, tc := range []struct {
		name string
		end  func(f *fixture)
	}{
		{"escalated", func(f *fixture) { f.loops.paused = true }},
		{"deferred", func(f *fixture) { quotaPass(f, time.Hour) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, obj, _ := reportStream(t)
			tc.end(f)
			f.sensedWork(false, []string{brokenRef}, onlyMains(brokenRef, mainJob))

			f.again(t, obj.ID)

			if got := f.loops.count(); got != 1 {
				t.Fatalf("the loop ran %d times, want 1", got)
			}
			if hs := handoversOf(t, f, obj); len(hs) != 0 {
				t.Errorf("handovers = %+v, want none", hs)
			}
			wantRunning(t, f, obj)
		})
	}
}

func TestAReportOnlyRefDoesNotStartAStreamAPersonPaused(t *testing.T) {
	f, obj, _ := reportStream(t)
	if err := f.svc.Pause(context.Background(), obj.ID, "owner", personNotes); err != nil {
		t.Fatalf("pause: %v", err)
	}
	f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))

	f.again(t, obj.ID)

	if st := f.state(t, obj.ID); !st.Paused || st.PausedReason != personNotes || st.PausedBy != "owner" {
		t.Errorf("paused = %t by %q, %q; want the person's pause", st.Paused, st.PausedBy, st.PausedReason)
	}
}

// The violation's own reason stays, with no other work too.
func TestAReportOnlyRefLeavesAViolationsPauseAsItIs(t *testing.T) {
	for _, work := range []bool{true, false} {
		t.Run(fmt.Sprintf("other work %t", work), func(t *testing.T) {
			f, obj, _ := reportStream(t)
			f.violate()
			f.sensedWork(work, []string{brokenRef}, onlyMains(brokenRef, mainJob))

			f.again(t, obj.ID)

			st := f.state(t, obj.ID)
			if !st.Paused || strings.Contains(st.PausedReason, mainJob) {
				t.Errorf("paused = %t, %q; want the violation's pause", st.Paused, st.PausedReason)
			}
			if got := f.objectiveStatus(t, obj.ID); got != objective.StatusBlocked {
				t.Errorf("objective status = %q, want blocked", got)
			}
		})
	}
}

// The handover neither adds to the breaker's count nor takes from it.
func TestAReportOnlyRefDoesNotMoveConsecutiveFailures(t *testing.T) {
	f, obj, _ := reportStream(t)
	f.failVerify("tests-pass")
	f.sensedWork(true, nil, map[string][]string{})
	f.again(t, obj.ID)

	f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))
	next(t, f, obj)

	wantReported(t, f, obj, brokenRef, mainJob)
	if got := f.state(t, obj.ID).ConsecutiveFailures; got != 2 {
		t.Errorf("consecutive_failures = %d after two failed passes, want 2", got)
	}
}

// A failure of main costs no attempt, and its ref can turn report-only again and
// again, so setting it aside restarts neither count: a stream would escape the
// breaker that way. A spent set-aside does restart them
// (TestASetAsideStartsTheBreakerCountAfresh and the score streak's).
func TestAReportOnlySetAsideLeavesTheBreakerAndScoreCountsAsTheyWere(t *testing.T) {
	for _, tc := range []struct {
		name  string
		pass  func(f *fixture)
		count func(reconcile.State) int
	}{
		{"consecutive_failures",
			func(f *fixture) { f.failVerify("tests-pass") },
			func(st reconcile.State) int { return st.ConsecutiveFailures }},
		{"score_streak",
			func(f *fixture) { f.loops.status = objective.StatusCompleted },
			func(st reconcile.State) int { return st.ScoreStreak }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, obj, _ := defaultLimitStream(t, workTemplate())
			// A pass with a diagnosis ends by name and would move no count.
			f.loops.diagnosis = ""
			tc.pass(f)
			f.sensedWork(true, nil, map[string][]string{})
			f.again(t, obj.ID)
			before := tc.count(f.state(t, obj.ID))
			if before == 0 {
				t.Fatalf("%s = 0 before the set-aside, want a count to keep", tc.name)
			}

			f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))
			next(t, f, obj)

			wantReportedAside(t, f, obj, brokenRef)
			if got := tc.count(f.state(t, obj.ID)); got != before+1 {
				t.Errorf("%s = %d after the set-aside pass, want %d", tc.name, got, before+1)
			}
		})
	}
}

func TestWithoutTheReportOnlyKeysAnUnmergeableRefIsBriefed(t *testing.T) {
	f, obj, log := reportStream(t)
	f.sensedWork(true, []string{brokenRef}, nil)

	f.again(t, obj.ID)
	if hs := handoversOf(t, f, obj); len(hs) != 0 {
		t.Fatalf("handovers = %+v after one sighting, want none", hs)
	}
	next(t, f, obj)

	if u := log.last(t).Unblock; u == nil || u.Subject != brokenRef {
		t.Fatalf("brief = %+v, want one for %s", u, brokenRef)
	}
	b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, brokenRef)
	if b.Attempts != 1 || b.SetAsideAt != nil {
		t.Errorf("blocker = %+v, want one attempt and no mark", b)
	}
}

// A ref set aside for a failure of main stays listed, so a pass that settled
// nothing did not raise it and does not stop the stream; the next one that
// raises it does, when there is no other work.
func TestOnlyAPassThatRaisedTheReportOnlyRefStopsTheStreamOnIt(t *testing.T) {
	for _, tc := range []struct {
		name       string
		break_, ok func(f *fixture)
	}{
		{"the loop did not start",
			func(f *fixture) { f.loops.err = errors.New("no loop") },
			func(f *fixture) { f.loops.err = nil }},
		{"deferred",
			func(f *fixture) { quotaPass(f, time.Hour) },
			func(f *fixture) {
				f.loops.status, f.loops.failure, f.loops.outcome, f.loops.retryAfter = "", "", "", 0
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, obj, _ := reportStream(t)
			f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))
			f.again(t, obj.ID)
			wantReportedAside(t, f, obj, brokenRef)

			f.sensedWork(false, []string{brokenRef}, onlyMains(brokenRef, mainJob))
			tc.break_(f)
			next(t, f, obj)

			wantRunning(t, f, obj)
			wantReportedAside(t, f, obj, brokenRef)

			tc.ok(f)
			next(t, f, obj)

			wantPaused(t, f, obj)
			if got := f.state(t, obj.ID).PausedReason; !strings.Contains(got, mainJob) {
				t.Errorf("paused reason = %q, want it to name %s", got, mainJob)
			}
		})
	}
}

// The oversight view matches a spent handover on its subject, so a check of
// main handed over afterwards adds to its diagnosis and takes nothing over.
func TestACheckOfMainLeavesASpentHandoverItsSubject(t *testing.T) {
	var st reconcile.State
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	handOverSpent(&st, reconcile.Blocker{
		Kind: reconcile.BlockerUnmergeable, Subject: brokenRef,
		Tried: []reconcile.Attempt{{Diagnosis: neverClearsDiagnosis}},
	}, at)

	handOverMainChecks(&st, reconcile.Blocker{
		Kind: reconcile.BlockerUnmergeable, Subject: secondRef,
	}, []string{mainJob}, at.Add(time.Hour))

	h := st.Handovers[0]
	if h.Subject != brokenRef || h.Reason != reconcile.HandoverAttemptsSpent {
		t.Errorf("handover = %+v, want it still spent and about %s", h, brokenRef)
	}
	if !strings.Contains(h.Diagnosis, neverClearsDiagnosis) || !strings.Contains(h.Diagnosis, mainJob) {
		t.Errorf("diagnosis = %q, want the attempts' and %s", h.Diagnosis, mainJob)
	}
}
