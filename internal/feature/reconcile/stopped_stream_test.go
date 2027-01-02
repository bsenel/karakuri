package reconcile

// Phase 40 step 14d, rule 3, "Taken up again by itself", for a stopped stream:
// a stream paused on a blocker starts again with no call to Resume when the
// blocker's signal has cleared, or when what was filed for it is resolved. The
// blocker it was stopped on carries StoppedAt. An unmergeable_pr blocker's
// signal has cleared when a fingerprint that could see no longer lists the ref;
// for every other kind only the resolved kinds count. The look calls no model,
// is no more frequent than the cadence, and never lifts a pause somebody or
// something else made.
//
// Everything here goes through Tick, as the supervisor does.

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	coreenvironment "github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// tick runs one Tick and waits for the passes it started.
func (f *fixture) tick(t *testing.T) {
	t.Helper()
	f.svc.Tick(context.Background())
	idle := func() bool {
		f.svc.mu.Lock()
		defer f.svc.mu.Unlock()
		return len(f.svc.running) == 0
	}
	if !waitFor(10*time.Second, idle) {
		t.Fatal("the passes of a tick did not end")
	}
}

// later ticks once, well past the stream's hourly cadence.
func (f *fixture) later(t *testing.T) {
	t.Helper()
	f.clock = f.clock.Add(2 * time.Hour)
	f.tick(t)
}

func (f *fixture) env(id string) *fakeEnv {
	for _, e := range f.envs {
		if e.id == id {
			return e
		}
	}
	return nil
}

// stoppedStream is a stream with no other work, paused on one blocker.
type stoppedStream struct {
	f       *fixture
	obj     objective.Objective
	kind    reconcile.BlockerKind
	subject string
	// evidence is the time a filing has to reach to cover the blocker.
	evidence time.Time
}

func stoppedOnCriterion(t *testing.T) stoppedStream {
	t.Helper()
	s, _ := stoppedOnCriterionWithWork(t, false)
	return s
}

// stoppedOnCriterionWithWork is stopped after its attempts on a criterion,
// whether or not the work environment has work: a criterion is never set aside.
func stoppedOnCriterionWithWork(t *testing.T, work bool) (stoppedStream, *requestLog) {
	t.Helper()
	f, obj, log := workStream(t, workTemplate())
	f.listUnmergeable()
	f.fixNeverClears()
	f.hasWork(workEnv, work)
	spendAttempts(t, f, obj)
	wantPaused(t, f, obj)
	return stoppedStream{f, obj, reconcile.BlockerVerifyFailed, spentSubject, newestAttempt(t, f, obj, reconcile.BlockerVerifyFailed, spentSubject)}, log
}

// For a stream stopped on a criterion this is the only way back without a
// person, so other work being there must not get in its way.
func TestACriterionStopWithWorkLeftStartsAgainWithFreshAttempts(t *testing.T) {
	s, log := stoppedOnCriterionWithWork(t, true)
	s.resolve()
	runs := s.f.loops.count()

	s.f.later(t)

	s.wantStartedAgain(t)
	wantTakenUpCause(t, s.f, s.obj, "resolved")
	if b := blockerOn(t, s.f.state(t, s.obj.ID), s.kind, s.subject); b.Attempts != 0 || len(b.Tried) != 0 {
		t.Fatalf("blocker = %+v, want it listed with no attempts", b)
	}

	s.f.later(t)

	if got := s.f.loops.count(); got != runs+1 {
		t.Fatalf("%d loops ran after the start, want 1", got-runs)
	}
	if u := log.last(t).Unblock; u == nil || u.Subject != s.subject {
		t.Fatalf("brief = %+v, want one for %s", u, s.subject)
	}
	wantRunning(t, s.f, s.obj)
	if b := blockerOn(t, s.f.state(t, s.obj.ID), s.kind, s.subject); b.Attempts != 1 || len(b.Tried) != 1 {
		t.Errorf("blocker = %+v, want only the new pass's attempt", b)
	}
}

// stoppedOnRef is stopped after its attempts on an unmergeable ref.
func stoppedOnRef(t *testing.T) stoppedStream {
	t.Helper()
	f, obj, _ := reportStream(t)
	f.loops.status = objective.StatusFailed
	f.loops.diagnosis = neverClearsDiagnosis
	f.sensedWork(false, []string{brokenRef}, nil)
	for range twoAttempts + 1 {
		next(t, f, obj)
	}
	wantPaused(t, f, obj)
	b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, brokenRef)
	if len(b.Tried) != twoAttempts {
		t.Fatalf("blocker = %+v, want %d attempts", b, twoAttempts)
	}
	return stoppedStream{f, obj, reconcile.BlockerUnmergeable, brokenRef, b.Tried[len(b.Tried)-1].At}
}

// stoppedOnMain is stopped on a ref that fails only what main fails.
func stoppedOnMain(t *testing.T) stoppedStream {
	t.Helper()
	f, obj, _ := reportStream(t)
	f.sensedWork(false, []string{brokenRef}, onlyMains(brokenRef, mainJob))
	f.again(t, obj.ID)
	wantPaused(t, f, obj)
	h := wantReported(t, f, obj, brokenRef, mainJob)
	return stoppedStream{f, obj, reconcile.BlockerUnmergeable, brokenRef, h.At}
}

func (s stoppedStream) resolve() { s.f.resolve(otherEnvOf(s.f), s.kind, s.evidence) }

// otherEnvOf is an environment of the stream that does not report work: "inbox"
// where the stream observes it, else the git ref.
func otherEnvOf(f *fixture) string {
	if f.env(otherEnv).present {
		return otherEnv
	}
	return refEnvironment
}

// refGone makes the work environment no longer list any ref.
func (s stoppedStream) refGone() { s.f.sensedWork(false, nil, nil) }

// wantStartedAgain asserts everything starting again does.
func (s stoppedStream) wantStartedAgain(t *testing.T) {
	t.Helper()
	st := s.f.state(t, s.obj.ID)
	if st.Paused || st.PausedReason != "" || st.PausedBy != "" || st.PausedAt != nil {
		t.Fatalf("paused = %v, reason %q, by %q, at %v, want the pause lifted", st.Paused, st.PausedReason, st.PausedBy, st.PausedAt)
	}
	if st.Phase != reconcile.PhaseIdle {
		t.Errorf("phase = %q, want idle", st.Phase)
	}
	if st.NextDueAt == nil || st.NextDueAt.After(s.f.clock) {
		t.Errorf("next due = %v at %v, want the stream due now", st.NextDueAt, s.f.clock)
	}
	if got := s.f.objectiveStatus(t, s.obj.ID); got != objective.StatusActive {
		t.Errorf("objective status = %q, want %q", got, objective.StatusActive)
	}
	for _, b := range st.Blockers {
		if b.Kind != s.kind || b.Subject != s.subject {
			continue
		}
		if b.Attempts != 0 || len(b.Tried) != 0 || b.StoppedAt != nil || b.SetAsideAt != nil {
			t.Errorf("blocker = %+v, want it fresh", b)
		}
	}
	wantTakenUpRow(t, s.f, s.obj, s.kind, s.subject)
	row := takenUpRows(t, s.f, s.obj)[0]
	var payload map[string]any
	if err := json.Unmarshal([]byte(row.PayloadJSON), &payload); err != nil {
		t.Fatalf("payload %q: %v", row.PayloadJSON, err)
	}
	if _, named := payload["principal"]; named || row.Approver != "" {
		t.Errorf("the row names a person: approver %q, payload %s", row.Approver, row.PayloadJSON)
	}
}

// wantStillStopped ticks over several cadences and asserts that the stream
// stays paused, starts no loop and is not taken up.
func wantStillStopped(t *testing.T, f *fixture, obj objective.Objective) {
	t.Helper()
	runs := f.loops.count()
	for range 4 {
		f.later(t)
	}
	if st := f.state(t, obj.ID); !st.Paused {
		t.Fatalf("stream started again, want it paused: %+v", st.Blockers)
	}
	if got := f.loops.count(); got != runs {
		t.Errorf("%d loops started on a paused stream", got-runs)
	}
	if rows := takenUpRows(t, f, obj); len(rows) != 0 {
		t.Errorf("rows = %+v, want none", rows)
	}
}

func TestTheBlockerAStreamIsStoppedOnIsMarked(t *testing.T) {
	for name, stop := range map[string]func(*testing.T) stoppedStream{
		"a criterion":            stoppedOnCriterion,
		"a ref":                  stoppedOnRef,
		"a ref failing for main": stoppedOnMain,
	} {
		t.Run(name, func(t *testing.T) {
			s := stop(t)
			st := s.f.state(t, s.obj.ID)
			b := blockerOn(t, st, s.kind, s.subject)
			if b.StoppedAt == nil || st.PausedAt == nil || !b.StoppedAt.Equal(*st.PausedAt) {
				t.Fatalf("stopped_at = %v, paused_at = %v, want the blocker marked when paused", b.StoppedAt, st.PausedAt)
			}
			for _, o := range st.Blockers {
				if (o.Kind != s.kind || o.Subject != s.subject) && o.StoppedAt != nil {
					t.Errorf("another blocker is marked too: %+v", o)
				}
			}
			raw, err := json.Marshal(b)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var fields map[string]any
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if _, ok := fields["stopped_at"]; !ok {
				t.Errorf("blocker = %s, want a stopped_at field", raw)
			}
		})
	}
}

func TestAStoppedStreamStartsAgainOnceItsRefIsNoLongerListed(t *testing.T) {
	for name, stop := range map[string]func(*testing.T) stoppedStream{
		"attempts spent":  stoppedOnRef,
		"failing on main": stoppedOnMain,
	} {
		t.Run(name, func(t *testing.T) {
			s := stop(t)
			s.refGone()
			runs := s.f.loops.count()

			s.f.later(t)

			if got := s.f.loops.count(); got != runs {
				t.Errorf("the look started %d loops", got-runs)
			}
			s.wantStartedAgain(t)

			s.f.later(t)
			if got := s.f.loops.count(); got != runs+1 {
				t.Errorf("%d loops ran after the start, want 1", got-runs)
			}
			if rows := takenUpRows(t, s.f, s.obj); len(rows) != 1 {
				t.Errorf("rows = %+v, want one", rows)
			}
		})
	}
}

func TestAStoppedStreamStartsAgainOnceWhatWasFiledIsResolved(t *testing.T) {
	for name, stop := range map[string]func(*testing.T) stoppedStream{
		"a criterion":            stoppedOnCriterion,
		"a ref still listed":     stoppedOnRef,
		"a ref failing for main": stoppedOnMain,
	} {
		t.Run(name, func(t *testing.T) {
			s := stop(t)
			// The cause of the pause is the mark, not the reason's text.
			st := s.f.state(t, s.obj.ID)
			st.PausedReason = "reworded"
			if err := s.f.store.SaveReconcileState(context.Background(), st); err != nil {
				t.Fatalf("save: %v", err)
			}
			s.resolve()
			runs := s.f.loops.count()

			s.f.later(t)

			if got := s.f.loops.count(); got != runs {
				t.Errorf("the look started %d loops", got-runs)
			}
			s.wantStartedAgain(t)
			s.f.later(t)
			if got := s.f.loops.count(); got != runs+1 {
				t.Errorf("%d loops ran after the start, want 1", got-runs)
			}
		})
	}
}

// A stream stopped again after it was taken up is not started by the filing
// that started it before.
func TestTheSameFilingDoesNotStartAStreamTwice(t *testing.T) {
	for name, stop := range map[string]func(*testing.T) stoppedStream{
		"a criterion":            stoppedOnCriterion,
		"a ref failing for main": stoppedOnMain,
	} {
		t.Run(name, func(t *testing.T) {
			s := stop(t)
			s.resolve()
			s.f.later(t)
			s.wantStartedAgain(t)
			for range 6 {
				s.f.move(refEnvironment, "tip-"+s.f.clock.Format(time.RFC3339))
				s.f.later(t)
			}
			wantPaused(t, s.f, s.obj)
			runs := s.f.loops.count()
			for range 4 {
				s.f.later(t)
			}
			wantPaused(t, s.f, s.obj)
			if got := s.f.loops.count(); got != runs {
				t.Errorf("%d loops started on the same filing", got-runs)
			}
			if rows := takenUpRows(t, s.f, s.obj); len(rows) != 1 {
				t.Errorf("rows = %+v, want one", rows)
			}
		})
	}
}

func TestAStoppedStreamStaysPausedWhileNothingClearsItsBlocker(t *testing.T) {
	for _, tc := range []struct {
		name  string
		stop  func(*testing.T) stoppedStream
		sense func(stoppedStream)
	}{
		{"a criterion, nothing resolved", stoppedOnCriterion, func(stoppedStream) {}},
		{"a criterion, resolved only before its newest attempt", stoppedOnCriterion, func(s stoppedStream) {
			s.f.resolve(otherEnv, s.kind, s.evidence.Truncate(time.Second).Add(-time.Second))
		}},
		{"a criterion, another kind resolved", stoppedOnCriterion, func(s stoppedStream) {
			s.f.resolve(otherEnv, reconcile.BlockerUnmergeable, s.evidence.Add(time.Hour))
		}},
		{"a ref still listed", stoppedOnRef, func(stoppedStream) {}},
		{"a ref still failing for main", stoppedOnMain, func(stoppedStream) {}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.stop(t)
			tc.sense(s)
			wantStillStopped(t, s.f, s.obj)
			if b := blockerOn(t, s.f.state(t, s.obj.ID), s.kind, s.subject); b.StoppedAt == nil {
				t.Errorf("blocker = %+v, want its mark kept", b)
			}
		})
	}
}

func TestABlindEnvironmentStartsNoStoppedStream(t *testing.T) {
	for _, tc := range []struct {
		name  string
		blind []string
	}{
		{"the one that lists the refs", []string{workEnv}},
		{"every one", []string{workEnv, refEnvironment}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := stoppedOnRef(t)
			tip := s.f.env(refEnvironment).sha
			for _, id := range tc.blind {
				s.f.move(id, "")
			}
			wantStillStopped(t, s.f, s.obj)

			s.f.move(workEnv, "t2")
			s.f.move(refEnvironment, tip)
			s.refGone()
			s.f.later(t)
			s.wantStartedAgain(t)
		})
	}
}

func TestAStoppedStreamIsLookedAtNoMoreOftenThanItsCadence(t *testing.T) {
	for _, tc := range []struct {
		name    string
		cadence objective.Cadence
		every   time.Duration
	}{
		{"its sense interval", objective.Cadence{Sense: "15m", Every: "1h"}, 15 * time.Minute},
		{"its schedule when it declares no sense interval", objective.Cadence{Every: "1h"}, time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := stoppedOnCriterion(t)
			s.obj.Cadence = &tc.cadence
			s.obj.Status = objective.StatusBlocked
			if err := s.f.store.SaveObjective(context.Background(), s.obj); err != nil {
				t.Fatalf("save objective: %v", err)
			}
			work := s.f.env(workEnv)
			before := work.snaps.Load()
			const span = 3 * time.Hour
			for range int(span / time.Minute) {
				s.f.clock = s.f.clock.Add(time.Minute)
				s.f.tick(t)
			}
			most := int32(span/tc.every) + 1
			if got := work.snaps.Load() - before; got < 2 || got > most {
				t.Errorf("%d looks in %s, want between 2 and %d", got, span, most)
			}
			wantPaused(t, s.f, s.obj)
		})
	}
}

// A person, a bounds violation and the breaker each stop a stream for good:
// none of them is lifted by a resolved filing.
func TestAPauseThatIsNotForABlockerIsNeverLifted(t *testing.T) {
	for _, tc := range []struct {
		name  string
		pause func(t *testing.T, f *fixture, obj objective.Objective)
	}{
		{"a person", func(t *testing.T, f *fixture, obj objective.Objective) {
			if err := f.svc.Pause(context.Background(), obj.ID, "alice", "looking"); err != nil {
				t.Fatalf("pause: %v", err)
			}
		}},
		{"a bounds violation", func(t *testing.T, f *fixture, obj objective.Objective) {
			f.loops.violation = &coreenvironment.BoundsViolation{Reason: "pushed outside", Refs: []string{"main"}}
			next(t, f, obj)
		}},
		{"the breaker", func(t *testing.T, f *fixture, obj objective.Objective) {
			f.svc.cfg.BreakerFailures = 1
			f.loops.err = context.DeadlineExceeded
			next(t, f, obj)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, obj, _, newest := asideStream(t)
			tc.pause(t, f, obj)
			if !f.state(t, obj.ID).Paused {
				t.Fatalf("the stream is not paused")
			}
			for _, b := range f.state(t, obj.ID).Blockers {
				if b.StoppedAt != nil {
					t.Errorf("blocker = %+v, want no stopped mark", b)
				}
			}
			f.resolve(otherEnv, reconcile.BlockerUnmergeable, newest.Add(24*time.Hour))
			wantStillStopped(t, f, obj)
		})
	}
}

// The pass that spends the last attempt also breaks its bounds: the violation
// paused it, so the stream is not stopped on the blocker.
func TestAViolationOnTheStoppingPassIsNeverLifted(t *testing.T) {
	f, obj, _ := workStream(t, workTemplate())
	f.hasWork(workEnv, false)
	f.again(t, obj.ID)
	f.again(t, obj.ID)
	f.loops.violation = &coreenvironment.BoundsViolation{Reason: "pushed outside", Refs: []string{"main"}}
	f.again(t, obj.ID)
	if !f.state(t, obj.ID).Paused {
		t.Fatalf("the stream is not paused")
	}
	f.resolve(otherEnv, reconcile.BlockerUnmergeable, f.clock.Add(24*time.Hour))
	wantStillStopped(t, f, obj)
}

func TestAPersonsPauseOnAStoppedStreamWins(t *testing.T) {
	for _, principal := range []string{"alice", ""} {
		t.Run("principal "+principal, func(t *testing.T) {
			s := stoppedOnCriterion(t)
			// The same words as the stop's own: the text decides nothing.
			reason := s.f.state(t, s.obj.ID).PausedReason
			if err := s.f.svc.Pause(context.Background(), s.obj.ID, principal, reason); err != nil {
				t.Fatalf("pause: %v", err)
			}
			if got := s.f.state(t, s.obj.ID).PausedBy; got != principal {
				t.Errorf("paused by %q, want %q", got, principal)
			}
			s.resolve()
			wantStillStopped(t, s.f, s.obj)
		})
	}
}

// A stop of everything holds a stream that would have started again by itself.
func TestStopAllKeepsAStoppedStreamPaused(t *testing.T) {
	s := stoppedOnCriterion(t)
	res, err := s.f.svc.StopAll(context.Background(), "alice", "stop", func(string, string) bool { return true })
	if err != nil {
		t.Fatalf("stop all: %v", err)
	}
	if len(res.ObjectivesPaused) != 1 || res.ObjectivesPaused[0].ObjectiveID != s.obj.ID {
		t.Fatalf("paused = %+v, want the stopped stream", res.ObjectivesPaused)
	}
	s.resolve()
	wantStillStopped(t, s.f, s.obj)
}

func TestAPauseThatLandsWhileTheStreamIsLookedAtIsKept(t *testing.T) {
	s := stoppedOnCriterion(t)
	s.resolve()
	paused := false
	s.f.env(workEnv).onSnapshot = func() {
		if paused {
			return
		}
		paused = true
		if err := s.f.svc.Pause(context.Background(), s.obj.ID, "alice", "not yet"); err != nil {
			t.Errorf("pause: %v", err)
		}
	}
	runs := s.f.loops.count()

	s.f.later(t)
	if !paused {
		t.Fatal("the stopped stream was not looked at")
	}
	for range 3 {
		s.f.later(t)
	}

	st := s.f.state(t, s.obj.ID)
	if !st.Paused || st.PausedBy != "alice" || st.PausedReason != "not yet" {
		t.Errorf("paused = %v by %q (%q), want alice's pause", st.Paused, st.PausedBy, st.PausedReason)
	}
	if got := s.f.loops.count(); got != runs {
		t.Errorf("%d loops started", got-runs)
	}
}

func TestStartingAgainDoesNotResetTheBreakersCounters(t *testing.T) {
	s := stoppedOnCriterion(t)
	st := s.f.state(t, s.obj.ID)
	st.ConsecutiveFailures, st.ScoreStreak = 2, 2
	if err := s.f.store.SaveReconcileState(context.Background(), st); err != nil {
		t.Fatalf("save: %v", err)
	}
	s.resolve()

	s.f.later(t)

	s.wantStartedAgain(t)
	got := s.f.state(t, s.obj.ID)
	if got.ConsecutiveFailures != 2 || got.ScoreStreak != 2 {
		t.Errorf("failures = %d, streak = %d, want 2 and 2", got.ConsecutiveFailures, got.ScoreStreak)
	}
	rows, err := s.f.store.ListToolEvents(context.Background(), storage.ToolEventFilter{
		ObjectiveID: string(s.obj.ID), Kind: storage.ToolEventStop,
	})
	if err != nil {
		t.Fatalf("list tool events: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("stop rows = %+v, want none: nobody resumed it", rows)
	}
}

func TestAPersonStillResumesAStoppedStreamAndTheMarkGoes(t *testing.T) {
	s := stoppedOnCriterion(t)
	if b := blockerOn(t, s.f.state(t, s.obj.ID), s.kind, s.subject); b.StoppedAt == nil {
		t.Fatalf("blocker = %+v, want the stopped mark", b)
	}

	if err := s.f.svc.Resume(context.Background(), s.obj.ID, "alice"); err != nil {
		t.Fatalf("resume: %v", err)
	}

	wantRunning(t, s.f, s.obj)
	b := blockerOn(t, s.f.state(t, s.obj.ID), s.kind, s.subject)
	if b.StoppedAt != nil || b.Attempts != 0 {
		t.Errorf("blocker = %+v, want no mark and no attempts", b)
	}
	if rows := takenUpRows(t, s.f, s.obj); len(rows) != 0 {
		t.Errorf("rows = %+v, want none for a resume", rows)
	}
}
