package gateway

import (
	"context"
	"errors"
	"testing"

	"github.com/bsenel/karakuri/internal/core/environment"
)

// Phase 55 step 2: at its own timeout the gateway does not know whether a call
// that may change something did, and says so for that call alone.

func TestACallThePackDidNotAnswerInTimeHasAnUnknownOutcomeOnlyIfItMayChangeSomething(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changes bool
	}{
		{"declared", true},
		{"not declared", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newTimedServer()
			h, _ := timed(t, server)
			defer func() {
				server.free()
				waitDone(t, server)
			}()
			call := actingCall()
			call.ChangesOutside = tc.changes

			result, err := h.gw.Call(context.Background(), call, notInProcess(t))

			if err == nil {
				t.Fatal("the call did not time out, so this pins nothing")
			}
			if result.Success {
				t.Error("Success = true for a call that outlived its timeout")
			}
			if result.OutcomeUnknown != tc.changes {
				t.Errorf("OutcomeUnknown = %v, want %v (error %q)", result.OutcomeUnknown, tc.changes, result.Error)
			}
		})
	}
}

// Nothing was sent to the pack, or the pack answered with an ordinary failure:
// the outcome is known.
func TestAGatewayFailureThatIsNotACutCallHasAKnownOutcome(t *testing.T) {
	known := func(t *testing.T, result environment.ActionResult, err error) {
		t.Helper()
		if err == nil {
			t.Fatal("the call did not fail, so this pins nothing")
		}
		if result.Success || result.OutcomeUnknown {
			t.Errorf("result = %+v, want a failure whose outcome is known", result)
		}
	}
	declared := func() Call {
		call := actingCall()
		call.ChangesOutside = true
		return call
	}

	t.Run("credential not issued", func(t *testing.T) {
		server := newTimedServer()
		h, issuer := timed(t, server)
		// A deadline, so only where the error arose tells it from a cut call.
		issuer.err = context.DeadlineExceeded

		result, err := h.gw.Call(context.Background(), declared(), notInProcess(t))

		known(t, result, err)
		if server.calls != 0 {
			t.Errorf("the pack was called %d times without a credential", server.calls)
		}
	})
	t.Run("tenant not told", func(t *testing.T) {
		h, _ := timed(t, newTimedServer())
		call := declared()
		call.TenantErr = context.DeadlineExceeded

		result, err := h.gw.Call(context.Background(), call, notInProcess(t))

		known(t, result, err)
	})
	t.Run("the pack's own ordinary error", func(t *testing.T) {
		server := newTimedServer()
		server.err = errors.New("403 forbidden")
		server.free()
		h, _ := timed(t, server)

		result, err := h.gw.Call(context.Background(), declared(), notInProcess(t))

		known(t, result, err)
	})
}
