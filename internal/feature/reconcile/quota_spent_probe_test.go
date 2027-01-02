package reconcile

// EB-031: a probe whose pass ended is spent, and the probe is picked among the
// streams with no pass running.

import (
	"context"
	"slices"
	"testing"
	"time"

	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/core/event"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

// A probe whose pass ended with neither an answer nor a quota refusal is spent
// too: triggered by hand after another stream is refused, its answered call
// releases nobody in mid-pass.
func TestAProbeThatEndedWithNoAnswerTriggeredByHandReleasesNobodyInMidPass(t *testing.T) {
	r := startProbe(t, Config{MaxConcurrent: 3})
	ctx := context.Background()
	before := r.f.loops.count()
	// The model provider's rate limit: no recorded answer, and not the quota.
	err := r.f.store.SaveLoopState(ctx, coreloop.State{LoopID: r.probe.id(), ObjectiveID: r.probe.stream,
		Completed: true, Status: objective.StatusFailed, Error: coreerrors.ErrProviderRateLimited.Error()})
	if err != nil {
		t.Fatalf("end the probe's loop: %v", err)
	}
	if !waitFor(5*time.Second, r.f.idle) {
		t.Fatal("the probe's pass did not end")
	}
	// Another stream's pass is refused, which puts the hold further out.
	r.f.svc.noteQuota(ctx, reconcile.Outcome{ObjectiveID: holdUX, Deferred: outcomeWaitingForQuota,
		DeferredUntil: r.t0.Add(5 * time.Hour)}, *r.now.Load())

	r.probe.mu.Lock()
	r.probe.held, r.probe.loopID = false, ""
	r.probe.mu.Unlock()
	// Past the cadence floor, and well inside the new hold.
	r.at(r.t0.Add(3 * time.Hour))
	if err := r.f.svc.Trigger(ctx, holdDelivery); err != nil {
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

// The probe is the highest-priority due stream that has no pass running, and
// there is none while every due stream has one.
func TestTheProbeSkipsAStreamWithAPassRunning(t *testing.T) {
	f := newFixture(t, Config{})
	now := f.clock
	ids := []objective.ObjectiveID{holdDelivery, holdUX, holdDiscovery}
	f.svc.quotaOut, f.svc.quotaUntil = true, now
	f.svc.running[holdDelivery] = true

	if probe, _, held := f.svc.quotaHold(now, ids); !held || probe != holdUX {
		t.Errorf("probe = %q, held = %v; want %q and held", probe, held, holdUX)
	}

	f.svc.quotaProbe = ""
	f.svc.running[holdUX], f.svc.running[holdDiscovery] = true, true
	if probe, _, held := f.svc.quotaHold(now, ids); !held || probe != "" {
		t.Errorf("probe = %q, held = %v with every due stream running; want none and held", probe, held)
	}
}
