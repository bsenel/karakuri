package reconcile

import (
	"context"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/event"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

// EB-012 (docs/roadmap.md), next to TestRateLimitedPassIsRecordedAsADeferral,
// which holds the case with no reset: no DeferredUntil, and the cadence
// decides. Where the loop row carries the reset the provider named, the pass is
// deferred until then and the stream is not due before it.
//
// Nothing here says whether a planner's refusal holds other streams: noteQuota
// does that only for waiting_for_quota.
func TestRateLimitedPassIsDeferredUntilTheResetTheProviderNamed(t *testing.T) {
	const retryAfter = 3 * time.Hour // past the 1h cadence
	f, obj := rateLimitFixture(t, Config{BreakerFailures: 2})
	f.loops.outcome = coreloop.RunErrored
	f.loops.retryAfter = retryAfter
	ctx := context.Background()
	// One short of the breaker, so a deferral counted as a failure trips it.
	st := f.state(t, obj.ID)
	st.ConsecutiveFailures = 1
	if err := f.store.SaveReconcileState(ctx, st); err != nil {
		t.Fatalf("seed consecutive failures: %v", err)
	}
	events, unsub := f.svc.hub.Subscribe(ctx, "obj:"+string(obj.ID))
	defer unsub()

	f.pass(t, obj.ID, reconcile.TriggerManual)

	history, err := f.svc.History(ctx, obj.ID, 10)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("recorded %d outcomes, want 1", len(history))
	}
	o := history[0]
	if o.Deferred != "provider_rate_limited" {
		t.Errorf("outcome.Deferred = %q, want provider_rate_limited", o.Deferred)
	}
	if o.Error != "" || o.Failed() {
		t.Errorf("outcome.Error = %q, want empty: a provider's rate limit is not the objective failing", o.Error)
	}
	reset := o.EndedAt.Add(retryAfter)
	if !o.DeferredUntil.Equal(reset) {
		t.Errorf("outcome.DeferredUntil = %v, want %v: the pass's end plus the retry-after", o.DeferredUntil, reset)
	}

	after := f.state(t, obj.ID)
	if after.ConsecutiveFailures != 1 || after.Paused {
		t.Errorf("consecutive_failures = %d, paused = %v; want 1 unchanged and not paused", after.ConsecutiveFailures, after.Paused)
	}
	dueAt := func(at time.Time) bool {
		due, err := f.store.ListDueReconcileStates(ctx, f.svc.Holder(), at, 10)
		if err != nil {
			t.Fatalf("list due: %v", err)
		}
		return len(due) > 0
	}
	if dueAt(reset.Add(-time.Second)) {
		t.Errorf("the objective is due before the reset at %v (next due %v)", reset, after.NextDueAt)
	}
	if !dueAt(reset) {
		t.Errorf("the objective is not due at the reset %v (next due %v)", reset, after.NextDueAt)
	}

	for _, e := range drainEvents(events) {
		if e.Type == event.TypeReconcileFailed {
			t.Errorf("a rate-limited pass published %s: %v", e.Type, e.Payload)
		}
	}
}
