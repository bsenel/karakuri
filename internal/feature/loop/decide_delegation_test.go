package loop

import (
	"context"
	"testing"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
)

// delegationFixture is decideFixture with a registry that declares which
// capability hands its task to a CLI, since the loop reads that off the
// registry rather than the name (Phase 49 step 4).
func delegationFixture(t *testing.T, canDelegate bool) *stepContext {
	t.Helper()
	sc := decideFixture(t, coreagent.AuthorityBounds{
		CanDelegate:          canDelegate,
		MaxAutonomousActions: coreagent.UnlimitedActions,
	})
	reg := capability.NewRegistry()
	for _, c := range []capability.Capability{
		{ID: "software.act.delegate_to_cli", Domain: "software", Writes: true, Delegates: true},
		{ID: "software.verify.run_tests", Domain: "software"},
	} {
		if err := reg.Register(c); err != nil {
			t.Fatal(err)
		}
	}
	sc.svc.capReg = reg
	return sc
}

func delegatingPlan(capID string) plan {
	return plan{Confidence: 0.99, Actions: []plannedAction{{CapabilityID: capID}}}
}

// A plan whose capability declares Delegates reaches a checkpoint under
// CanDelegate false, with the plan intact for the reviewer.
func TestDelegatingPlanUnderNoDelegationEscalates(t *testing.T) {
	sc := delegationFixture(t, false)

	got, paused := stepDecide(context.Background(), sc, delegatingPlan("software.act.delegate_to_cli"), nil)

	if !paused {
		t.Fatal("an agent with CanDelegate false handed a task to a CLI without asking")
	}
	if len(got.Actions) != 1 {
		t.Errorf("escalated plan carries %d actions, want 1 for the reviewer to see", len(got.Actions))
	}
}

func TestDelegatingPlanUnderCanDelegateDoesNotEscalate(t *testing.T) {
	sc := delegationFixture(t, true)

	if _, paused := stepDecide(context.Background(), sc, delegatingPlan("software.act.delegate_to_cli"), nil); paused {
		t.Error("an agent that may delegate was made to ask")
	}
}

func TestNonDelegatingPlanUnderNoDelegationDoesNotEscalate(t *testing.T) {
	sc := delegationFixture(t, false)

	if _, paused := stepDecide(context.Background(), sc, delegatingPlan("software.verify.run_tests"), nil); paused {
		t.Error("a plan that delegates nothing was made to ask")
	}
}
