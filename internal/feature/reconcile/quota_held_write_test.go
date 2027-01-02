package reconcile

// EB-031: what the hold writes about a held stream, and who may release it.

import (
	"context"
	"slices"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

// showHeld decides and writes from the stored row, not from the due row the
// tick read: a pass still running then may have saved newer state since.
func TestAHeldStreamIsShownFromItsStoredState(t *testing.T) {
	f := newFixture(t, Config{})
	holdStreams(t, f)
	ctx := context.Background()
	now := f.clock
	old := reconcile.Blocker{Kind: reconcile.BlockerVerifyFailed, Subject: "old", Count: 1, FirstSeen: now, LastSeen: now}
	stale := f.state(t, holdUX)
	stale.Phase, stale.Blockers = reconcile.PhaseReconciling, []reconcile.Blocker{old}

	newer := []reconcile.Blocker{
		{Kind: reconcile.BlockerVerifyFailed, Subject: "new", Count: 3, Attempts: 2, FirstSeen: now, LastSeen: now},
		{Kind: reconcile.BlockerUnmergeable, Subject: "ref", Count: 1, FirstSeen: now, LastSeen: now, SetAsideAt: &now},
	}
	stored := f.state(t, holdUX)
	stored.Phase, stored.Blockers = reconcile.PhaseIdle, newer
	if err := f.store.SaveReconcileState(ctx, stored); err != nil {
		t.Fatalf("save the finished pass's state: %v", err)
	}

	f.svc.mu.Lock()
	f.svc.quotaOut = true
	f.svc.mu.Unlock()
	f.svc.deferHeld(ctx, now, now.Add(time.Hour), "", []reconcile.State{stale})

	got := f.state(t, holdUX).Blockers
	if len(got) != 3 {
		t.Fatalf("blockers = %+v, want the two stored ones and a %q one", got, reconcile.BlockerDeferredQuota)
	}
	for i, w := range newer {
		g := got[i]
		if g.Subject != w.Subject || g.Count != w.Count || g.Attempts != w.Attempts || (g.SetAsideAt == nil) != (w.SetAsideAt == nil) {
			t.Errorf("blockers[%d] = %+v, want the stored %+v", i, g, w)
		}
	}
	if !isQuotaBlocker(got[2]) {
		t.Errorf("blockers[2] = %+v, want a %q one", got[2], reconcile.BlockerDeferredQuota)
	}
}

// After the release no stream without a pass reads as waiting for quota: not
// the one whose own pass was refused, nor one a pass that ran no loop reported
// on meanwhile.
func TestNoReleasedStreamStillReadsAsWaitingForQuota(t *testing.T) {
	r := startProbe(t, Config{MaxConcurrent: 1})
	ids := []objective.ObjectiveID{holdUX, holdDiscovery}
	waiting := func(id objective.ObjectiveID) bool {
		return slices.ContainsFunc(r.f.state(t, id).Blockers, isQuotaBlocker)
	}
	for _, id := range ids {
		if !waiting(id) {
			t.Fatalf("%s before the answer: blockers %+v, want a quota one", id, r.f.state(t, id).Blockers)
		}
	}
	// A look at discovery, which runs no loop and says nothing about quota.
	r.f.svc.noteQuota(context.Background(), reconcile.Outcome{ObjectiveID: holdDiscovery}, *r.now.Load())

	r.call(t, false)
	r.tickFor(2*time.Second, func() bool { return !waiting(holdUX) && !waiting(holdDiscovery) })
	for _, id := range ids {
		if waiting(id) {
			t.Errorf("released stream %s still reads as waiting for quota: %+v", id, r.f.state(t, id).Blockers)
		}
	}
	r.end(t, 0)
}

// Only the probe's own loop answers for it: not an earlier loop of the same
// objective, and not a pass that is not the probe.
func TestOnlyTheProbesOwnLoopReleases(t *testing.T) {
	r := startProbe(t, Config{MaxConcurrent: 3})
	before := r.f.loops.count()
	record := func(id objective.ObjectiveID, loopID string) {
		t.Helper()
		err := r.f.store.RecordModelCall(context.Background(), coreagent.ModelCallRecord{
			Call:     coreagent.Call{Kind: coreagent.CallPlan, ObjectiveID: string(id), LoopID: loopID, Iteration: 1},
			Provider: "claude_code",
			At:       *r.now.Load(),
		})
		if err != nil {
			t.Fatalf("record model call: %v", err)
		}
	}

	record(holdDelivery, "an-earlier-loop")
	record(holdUX, "ux-loop")
	r.f.svc.releaseOnAnswer(context.Background(), holdUX, "ux-loop")
	// Longer than the loop poll, so the probe's watch has read the records.
	r.tickFor(2500*time.Millisecond, func() bool { return r.f.loops.count() > before })
	if ran := r.f.ranSince(before); len(ran) != 0 {
		t.Errorf("the ticks started %v, want nothing", ran)
	}
	if got := r.events(event.TypeQuotaReturned); len(got) != 0 {
		t.Errorf("published %+v, want no quota_returned", got)
	}
	r.end(t, 0)
}

// A dispatch that finds no free slot started no pass, so it leaves no mark of
// one that was running when the quota went out.
func TestADispatchWithNoSlotLeavesNoStaleMark(t *testing.T) {
	f := newFixture(t, Config{MaxConcurrent: 1})
	f.svc.inflight <- struct{}{}
	f.svc.quotaStale = map[objective.ObjectiveID]bool{holdUX: true}
	f.svc.dispatch(context.Background(), holdUX, "")
	if f.svc.quotaStale[holdUX] {
		t.Error("the stale mark of a pass that never started is still there")
	}
}
