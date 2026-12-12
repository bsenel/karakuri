package loop

// Phase 46 step 2: a run that read text somebody outside the deployment wrote
// says so on its stored row and on its result, so the reconcile pass that
// started it can refuse to count the pass toward a rung. The mark is set from
// the Trust the payload carries (ADR 021), never inferred by the loop.

import (
	"context"
	"testing"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/loop"
)

// runWithTrust runs one iteration against one environment whose observation
// and action result declare the given trust, and returns the stored row and
// the result the run ended with. The approval is pre-loaded because a plan
// drafted with third-party text in evidence goes to a human first.
func runWithTrust(t *testing.T, observeTrust, actTrust environment.Trust, loopID string) (loop.State, loop.Result) {
	t.Helper()
	svc, _, obj := traceLoopFixture(t)

	reg := environment.NewRegistry()
	if err := reg.Register(environment.Factory{
		EnvID:  "test.env.ok",
		Domain: "test",
		Serves: []capability.CapabilityID{"test.act.ok"},
		Build: func(environment.BuildContext) (environment.Environment, error) {
			return &provEnv{id: "test.env.ok", trust: observeTrust, actTrust: actTrust}, nil
		},
	}); err != nil {
		t.Fatalf("register: %v", err)
	}
	svc.envReg = reg

	def := traceAgent(coreagent.AuthorityBounds{MaxAutonomousActions: coreagent.UnlimitedActions})
	approve := corecheckpoint.Decision{Choice: corecheckpoint.ChoiceApprove, Approver: "user:ada"}
	runSync(svc, loopID, loop.Request{Objective: obj, Agent: def, MaxIter: 1}, &approve)

	svc.mu.RLock()
	state := svc.states[loopID]
	svc.mu.RUnlock()
	state.mu.RLock()
	result := state.result
	state.mu.RUnlock()

	stored, err := svc.store.GetLoopState(context.Background(), loopID)
	if err != nil {
		t.Fatalf("get loop state: %v", err)
	}
	return stored, result
}

func TestRunThatObservedThirdPartyTextCarriesTheMark(t *testing.T) {
	stored, result := runWithTrust(t, environment.TrustThirdParty, environment.TrustOperator, "loop-tp-0001")

	if !stored.ReadThirdParty {
		t.Error("stored loop state ReadThirdParty = false after an observation with Trust third_party, want true")
	}
	if !result.ReadThirdParty {
		t.Error("Result.ReadThirdParty = false after an observation with Trust third_party, want true")
	}
}

func TestRunWhoseActionResultCarriedThirdPartyTextCarriesTheMark(t *testing.T) {
	stored, result := runWithTrust(t, environment.TrustOperator, environment.TrustThirdParty, "loop-tp-0002")

	if !stored.ReadThirdParty {
		t.Error("stored loop state ReadThirdParty = false after an action result with Trust third_party, want true")
	}
	if !result.ReadThirdParty {
		t.Error("Result.ReadThirdParty = false after an action result with Trust third_party, want true")
	}
}

func TestRunWithOnlyOperatorTextLeavesTheMarkOff(t *testing.T) {
	stored, result := runWithTrust(t, environment.TrustOperator, environment.TrustOperator, "loop-tp-0003")

	if stored.ReadThirdParty {
		t.Error("stored loop state ReadThirdParty = true for a run that read only operator text, want false")
	}
	if result.ReadThirdParty {
		t.Error("Result.ReadThirdParty = true for a run that read only operator text, want false")
	}
}
