package loop

import (
	"context"
	"testing"
	"time"

	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/core/loop"
)

// EB-012 (docs/roadmap.md). A planner refused twice ends the run, and the
// reset the provider named has to be on the stored run: reconcile reads the
// row, not the error value. The wait before the one retry stays capped, so a
// reset hours away is never slept through.
func TestRunLoopStoresTheResetARefusedPlannerNames(t *testing.T) {
	for _, tc := range []struct {
		name       string
		retryAfter time.Duration
		wait       time.Duration
	}{
		{"with a reset", 2 * time.Hour, maxRateLimitWait},
		{"without one", 0, defaultRateLimitWait},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const loopID = "loop-reset-0001"
			refusal := &coreerrors.ProviderRateLimitError{Provider: "claude", RetryAfter: tc.retryAfter}
			svc, obj, provider, _, waits := rateLimitLoopFixture(t, refusal, refusal)

			runSync(svc, loopID, loop.Request{Objective: obj, Agent: traceAgent(rateLimitBounds()), MaxIter: 1}, nil)

			if provider.calls != 2 {
				t.Errorf("agent called %d times, want 2", provider.calls)
			}
			if len(*waits) != 1 || (*waits)[0] != tc.wait {
				t.Errorf("waits = %v, want one of %v", *waits, tc.wait)
			}
			persisted, err := svc.store.GetLoopState(context.Background(), loopID)
			if err != nil {
				t.Fatalf("get loop state: %v", err)
			}
			if !persisted.Completed {
				t.Fatal("the run did not end")
			}
			if persisted.RetryAfter != tc.retryAfter {
				t.Errorf("stored retry_after = %v, want %v", persisted.RetryAfter, tc.retryAfter)
			}
		})
	}
}
