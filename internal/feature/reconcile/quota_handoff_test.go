package reconcile

// Phase 53 step 6, reconcile's half of the hand-off: the pass that runs after
// passes the provider's quota held is given, in its request, what was held and
// why. A pass cut off before the hold is still handed over too (step 9a).

import (
	"reflect"
	"testing"
	"time"

	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

// newHandoffFixture is a resume fixture with both quota rules on. Its stream's
// priority is low enough for the reserve to hold it.
func newHandoffFixture(t *testing.T) resumeFixture {
	t.Helper()
	r := newResumeFixture(t, resumeCommits, nil)
	cfg := reserveConfig()
	r.svc.cfg.QuotaReservePriority = cfg.QuotaReservePriority
	r.svc.cfg.QuotaProjectionMargin = cfg.QuotaProjectionMargin
	r.svc.cfg.QuotaShortWindowMaxShare = cfg.QuotaShortWindowMaxShare
	return r
}

func fullShortWindow(now time.Time) providerquota.Window {
	return spanning(now, "five_hour", 0.95, 4*time.Hour, time.Hour)
}

// held runs one pass into the window and checks the quota held it.
func (r resumeFixture) held(t *testing.T, w providerquota.Window, reason string, trigger reconcile.Trigger) {
	t.Helper()
	r.svc.WithQuotaReader(reserveReader{windows: []providerquota.Window{w}})
	before := r.loops.count()
	r.pass(t, r.obj.ID, trigger)
	if r.loops.count() != before {
		t.Fatal("the loop ran, want the pass held")
	}
	if o := latestOutcome(t, r.fixture, r.obj.ID); o.Deferred != reason {
		t.Fatalf("outcome deferred %q, want %q", o.Deferred, reason)
	}
}

// ran moves the clock to at, runs one pass and returns its request.
func (r resumeFixture) ran(t *testing.T, at time.Time) coreloop.Request {
	t.Helper()
	r.clock = at
	r.loops.criteria = resumeCriteria()
	backPass(r.fixture)
	before := r.loops.count()
	r.pass(t, r.obj.ID, reconcile.TriggerManual)
	if r.loops.count() != before+1 {
		t.Fatalf("the loop ran %d times, want 1", r.loops.count()-before)
	}
	return r.log.last(t)
}

func wantHeld(t *testing.T, got *coreloop.Held, want coreloop.Held) {
	t.Helper()
	if got == nil {
		t.Fatalf("request.Held is nil, want %+v", want)
	}
	if got.Reason != want.Reason || got.Trigger != want.Trigger || got.Drift != want.Drift {
		t.Errorf("Held = %q trigger %q drift %v, want %q trigger %q drift %v",
			got.Reason, got.Trigger, got.Drift, want.Reason, want.Trigger, want.Drift)
	}
	if !got.Since.Equal(want.Since) {
		t.Errorf("Held.Since = %v, want %v", got.Since, want.Since)
	}
	if !got.Until.Equal(want.Until) {
		t.Errorf("Held.Until = %v, want %v", got.Until, want.Until)
	}
}

func TestThePassAfterAHeldPassIsToldWhatWasHeld(t *testing.T) {
	for _, tc := range []struct {
		reason string
		window func(time.Time) providerquota.Window
	}{
		{reasonQuotaReserved, burningWeek},
		{reasonQuotaWindowFull, fullShortWindow},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			r := newHandoffFixture(t)
			since := r.clock
			w := tc.window(since)
			r.held(t, w, tc.reason, reconcile.TriggerSchedule)

			got := r.ran(t, w.ResetsAt.Add(time.Minute))

			wantHeld(t, got.Held, coreloop.Held{
				Reason: tc.reason, Trigger: string(reconcile.TriggerSchedule),
				Since: since, Until: *w.ResetsAt,
			})
			if got.Resume != nil {
				t.Errorf("request.Resume = %+v, want nil: no pass was cut off", *got.Resume)
			}
		})
	}
}

// What had been due and since when are the first held pass's; until when is the
// last one's.
func TestSeveralHeldPassesInARowAreOneHold(t *testing.T) {
	r := newHandoffFixture(t)
	r.ran(t, r.clock) // the baseline drift is measured from

	r.clock = r.clock.Add(3 * time.Hour)
	since := r.clock
	r.move("git", "bbb")
	r.held(t, fullShortWindow(since), reasonQuotaWindowFull, reconcile.TriggerDrift)

	r.move("git", "aaa") // the later passes see no drift
	r.clock = r.clock.Add(2 * time.Hour)
	r.held(t, fullShortWindow(r.clock), reasonQuotaWindowFull, reconcile.TriggerSchedule)
	r.clock = r.clock.Add(2 * time.Hour)
	last := fullShortWindow(r.clock)
	r.held(t, last, reasonQuotaWindowFull, reconcile.TriggerSchedule)

	got := r.ran(t, last.ResetsAt.Add(time.Minute))

	wantHeld(t, got.Held, coreloop.Held{
		Reason: reasonQuotaWindowFull, Trigger: string(reconcile.TriggerDrift), Drift: true,
		Since: since, Until: *last.ResetsAt,
	})
}

func TestAStreamReleasedByARejectIsToldWhatWasHeld(t *testing.T) {
	f, week := checkpointFixture(t, checkpointConfig(), burningWeek)
	log := &requestLog{fakeLoop: f.loops}
	f.svc.loops = log
	since := f.clock
	passAll(t, f)
	cp := theQuotaCheckpoint(t, f)
	first := len(log.reqs)

	answer(t, f, cp.ID, "reject")
	f.clock = f.clock.Add(time.Minute)
	tickAndSettle(t, f)

	log.mu.Lock()
	defer log.mu.Unlock()
	released := map[objective.ObjectiveID]*coreloop.Held{}
	for _, req := range log.reqs[first:] {
		released[req.Objective.ID] = req.Held
	}
	for _, id := range quotaHeldStreams {
		held, ran := released[id]
		if !ran {
			t.Errorf("%s did not run after the reject", id)
			continue
		}
		if held == nil {
			t.Errorf("%s: request.Held is nil, want what was held", id)
			continue
		}
		if held.Reason != reasonQuotaReserved || !held.Since.Equal(since) || !held.Until.Equal(*week.ResetsAt) {
			t.Errorf("%s: Held = %+v, want %s since %v until %v", id, *held, reasonQuotaReserved, since, *week.ResetsAt)
		}
	}
}

// A pin: a stream that was never held is told of no hold, and a cut-off pass is
// not a held one.
func TestAStreamThatWasNotHeldIsToldOfNoHold(t *testing.T) {
	for _, tc := range []struct {
		name  string
		first firstPass
	}{
		{"after an ordinary success", endsInSuccess},
		{"after waiting_for_quota", endsWaitingForQuota},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newHandoffFixture(t)
			tc.first(t, r)

			if got := r.ran(t, r.clock).Held; got != nil {
				t.Errorf("request.Held = %+v, want nil", *got)
			}
		})
	}
}

func TestTheHoldIsHandedOverOnce(t *testing.T) {
	r := newHandoffFixture(t)
	w := fullShortWindow(r.clock)
	r.held(t, w, reasonQuotaWindowFull, reconcile.TriggerSchedule)
	if r.ran(t, w.ResetsAt.Add(time.Minute)).Held == nil {
		t.Fatal("request.Held is nil on the pass after the hold")
	}

	got := r.ran(t, r.clock.Add(3*time.Hour))

	if got.Held != nil {
		t.Errorf("request.Held = %+v, want nil: the pass before this one ran", *got.Held)
	}
}

// A pass cut off and then held is owed both: what the cut-off pass left and
// what was held after it.
func TestACutOffPassThenHeldHandsOverBoth(t *testing.T) {
	r := newHandoffFixture(t)
	endsWaitingForQuota(t, r)
	since := r.clock
	w := fullShortWindow(since)
	r.held(t, w, reasonQuotaWindowFull, reconcile.TriggerSchedule)

	got := r.ran(t, w.ResetsAt.Add(time.Minute))

	wantHeld(t, got.Held, coreloop.Held{
		Reason: reasonQuotaWindowFull, Trigger: string(reconcile.TriggerSchedule),
		Since: since, Until: *w.ResetsAt,
	})
	if got.Resume == nil {
		t.Fatal("request.Resume is nil, want the cut-off pass's commits and unsettled criteria")
	}
	const ref = "karakuri/phase-40-step-09-quota-order"
	if got.Resume.Ref != ref || !reflect.DeepEqual(got.Resume.Commits, resumeCommits) ||
		!reflect.DeepEqual(got.Resume.Unsettled, resumeUnsettled) {
		t.Errorf("Resume = %+v, want ref %q, commits %v, unsettled %v",
			*got.Resume, ref, resumeCommits, resumeUnsettled)
	}
}
