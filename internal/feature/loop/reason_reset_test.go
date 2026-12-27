package loop

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/core/loop"
)

// EB-012: the reset a first refusal names outlives a retry that says less, and
// reconcile reads it only from a run whose error names the rate limit.
func TestStepReasonKeepsTheResetTheFirstRefusalNamed(t *testing.T) {
	const reset = 3 * time.Hour
	for _, c := range []struct {
		name    string
		timeout time.Duration
		turns   []modelTurn
		want    time.Duration
	}{
		{
			name:    "the deadline ends the wait",
			timeout: 200 * time.Millisecond,
			turns:   []modelTurn{{err: rateLimitedFor(reset)}},
			want:    reset,
		},
		{
			name:  "the second refusal names none",
			turns: []modelTurn{{err: rateLimitedFor(reset)}, {err: rateLimitedFor(0)}},
			want:  reset,
		},
		{
			name:  "the second refusal names a later one",
			turns: []modelTurn{{err: rateLimitedFor(reset)}, {err: rateLimitedFor(2 * reset)}},
			want:  2 * reset,
		},
		{
			name:  "the retry succeeds",
			turns: []modelTurn{{err: rateLimitedFor(reset)}, {reply: goodPlan}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			sc := scriptedReasonContext(t, turnAgent{&turnScript{turns: c.turns}})
			sc.state = &loopState{}
			sc.svc.reasonTimeout = c.timeout
			if c.timeout == 0 {
				recordWaits(sc)
			}

			p := stepReason(context.Background(), sc, loop.WorldState{})

			if sc.state.retryAfter != c.want {
				t.Errorf("stored reset = %s, want %s", sc.state.retryAfter, c.want)
			}
			limited := p.endErr != nil && strings.Contains(p.endErr.Error(), coreerrors.ErrProviderRateLimited.Error())
			if limited != (c.want > 0) {
				t.Errorf("endErr = %v; names the rate limit = %v, want %v", p.endErr, limited, c.want > 0)
			}
			if c.timeout > 0 && !errors.Is(p.endErr, context.DeadlineExceeded) {
				t.Errorf("endErr = %v, want it to still name the deadline", p.endErr)
			}
		})
	}
}

// The retry, not the wait, can be what the deadline cuts.
func TestStepReasonKeepsTheResetWhenTheDeadlineCutsTheRetry(t *testing.T) {
	const reset = 3 * time.Hour
	sc := scriptedReasonContext(t, turnAgent{&turnScript{turns: []modelTurn{{err: rateLimitedFor(reset)}}}})
	sc.state = &loopState{}
	sc.svc.reasonTimeout = 200 * time.Millisecond
	recordWaits(sc) // returns at once, so the retry is made and never answers

	p := stepReason(context.Background(), sc, loop.WorldState{})

	if sc.state.retryAfter != reset {
		t.Errorf("stored reset = %s, want %s", sc.state.retryAfter, reset)
	}
	if p.endErr == nil || !strings.Contains(p.endErr.Error(), coreerrors.ErrProviderRateLimited.Error()) ||
		!errors.Is(p.endErr, context.DeadlineExceeded) {
		t.Errorf("endErr = %v, want it to name the rate limit and the deadline", p.endErr)
	}
}

// A retry that fails some other way does not end the pass: it goes on with the
// reason.plan placeholder, and reconcile would not read a reset from it.
func TestStepReasonStoresNoResetWhenTheRetryFailsAndThePassGoesOn(t *testing.T) {
	agent := &rateLimitAgent{
		errs: []error{rateLimitedFor(3 * time.Hour), errors.New("connection reset")},
		out:  coreagent.Output{Content: goodPlan},
	}
	sc := scriptedReasonContext(t, agent)
	sc.state = &loopState{}
	recordWaits(sc)

	p := stepReason(context.Background(), sc, loop.WorldState{})

	if p.endErr != nil || p.endReason != "" || len(p.Actions) != 1 {
		t.Fatalf("plan = %+v, endErr = %v; want the pass to go on", p.Actions, p.endErr)
	}
	if sc.state.retryAfter != 0 {
		t.Errorf("stored reset = %s, want none", sc.state.retryAfter)
	}
}
