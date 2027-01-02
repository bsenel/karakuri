package reconcile

// EB-031: a probe that was refused is no longer the probe, a release that
// happens while a stream is being recorded as held leaves no mark, and the
// release keeps a blocker the stream's own later pass raised for another reason.

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/event"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// A manual trigger of the refused probe, during the new hold, is not the probe:
// its answered call releases nobody in mid-pass.
func TestARefusedProbeTriggeredByHandReleasesNobodyInMidPass(t *testing.T) {
	r := startProbe(t, Config{MaxConcurrent: 3})
	before := r.f.loops.count()
	r.call(t, true)
	r.end(t, 3*time.Hour)
	r.events(event.TypeQuotaReturned)

	r.probe.mu.Lock()
	r.probe.held, r.probe.loopID = false, ""
	r.probe.mu.Unlock()
	// Past the cadence floor, and well inside the new hold.
	r.at(r.t0.Add(3 * time.Hour))
	if err := r.f.svc.Trigger(context.Background(), holdDelivery); err != nil {
		t.Fatalf("trigger: %v", err)
	}
	if !waitFor(5*time.Second, func() bool { return r.probe.id() != "" }) {
		t.Fatal("the manual pass did not run a loop")
	}

	r.call(t, false)
	// Longer than the loop poll, so the pass's watch has read the record.
	r.tickFor(2500*time.Millisecond, func() bool { return r.f.loops.count() > before+1 })
	if ran := r.f.ranSince(before); !slices.Equal(ran, []objective.ObjectiveID{holdDelivery}) {
		t.Errorf("after the manual pass's first answer the runs were %v, want only %q", ran, holdDelivery)
	}
	if got := r.events(event.TypeQuotaReturned); len(got) != 0 {
		t.Errorf("published %+v, want no quota_returned in mid-pass", got)
	}
	r.end(t, 0)
}

// releasingStore brings the quota back during the held write, as the probe's
// answer can from its own goroutine.
type releasingStore struct {
	storage.StorageAdapter
	release func()
}

func (s *releasingStore) SetReconcileStateHeld(ctx context.Context, id objective.ObjectiveID, now time.Time, blockers []reconcile.Blocker) (bool, error) {
	if release := s.release; release != nil {
		s.release = nil
		release()
	}
	return s.StorageAdapter.SetReconcileStateHeld(ctx, id, now, blockers)
}

// A release while deferHeld records a stream, with no time left to postpone
// to, leaves the stream neither held nor shown as waiting for quota.
func TestAReleaseDuringTheHeldRecordLeavesNoMark(t *testing.T) {
	f := newFixture(t, Config{})
	holdStreams(t, f)
	ctx := context.Background()
	now := f.clock
	f.svc.quotaOut, f.svc.quotaUntil, f.svc.quotaProbe = true, now, holdDelivery
	store := &releasingStore{StorageAdapter: f.store}
	store.release = func() {
		back := quotaRelease{now: now}
		f.svc.mu.Lock()
		f.svc.releaseQuotaLocked(holdDelivery, &back)
		f.svc.mu.Unlock()
		f.svc.announceQuota(ctx, back)
	}
	f.svc.store = store

	f.svc.deferHeld(ctx, now, now, holdDelivery, []reconcile.State{f.state(t, holdUX)})

	if h, held := f.svc.quotaHeld[holdUX]; held {
		t.Errorf("released stream is held again: %+v", h)
	}
	if st := f.state(t, holdUX); slices.ContainsFunc(st.Blockers, isQuotaBlocker) {
		t.Errorf("released stream reads as waiting for quota: %+v", st.Blockers)
	}
}

// A held stream triggered by hand and deferred for a spent budget or a rate
// limit keeps that blocker when the quota returns. One held only by the quota
// still loses it.
func TestTheReleaseKeepsAnotherDeferralsBlocker(t *testing.T) {
	for _, reason := range []string{"budget_exhausted", "provider_rate_limited"} {
		t.Run(reason, func(t *testing.T) {
			r := startProbe(t, Config{MaxConcurrent: 1})
			ctx := context.Background()
			// What the stream's own manual pass files: the outcome, then the
			// blocker on its stored state.
			outcome := reconcile.Outcome{ObjectiveID: holdDiscovery, Deferred: reason}
			st := r.f.state(t, holdDiscovery)
			r.f.svc.noteBlockers(&st, outcome, coreloop.State{}, nil)
			r.f.svc.noteQuota(ctx, outcome, *r.now.Load())
			if err := r.f.store.SaveReconcileState(ctx, st); err != nil {
				t.Fatalf("save the deferred pass: %v", err)
			}
			if !slices.ContainsFunc(st.Blockers, isQuotaBlocker) {
				t.Fatalf("the deferred pass raised no blocker: %+v", st.Blockers)
			}

			r.call(t, false)
			r.tickFor(2*time.Second, func() bool {
				return !slices.ContainsFunc(r.f.state(t, holdUX).Blockers, isQuotaBlocker)
			})
			if got := r.f.state(t, holdUX).Blockers; slices.ContainsFunc(got, isQuotaBlocker) {
				t.Errorf("stream held only by the quota kept its blocker: %+v", got)
			}
			if got := r.f.state(t, holdDiscovery).Blockers; !slices.ContainsFunc(got, isQuotaBlocker) {
				t.Errorf("the %s blocker was removed: %+v", reason, got)
			}
			r.end(t, 0)
		})
	}
}
