package agent_test

import (
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
)

// The third bound: on a fresh deployment — bounds that name nothing, an agent
// with unlimited autonomy and full confidence — an MCP action still escalates.
// Nobody could have listed it in RequiresApprovalFor; the policy lists it.
func TestMCPActionEscalatesWithBoundsThatNameNothing(t *testing.T) {
	bounds := agent.AuthorityBounds{MaxAutonomousActions: agent.UnlimitedActions}
	mcpTool := capability.MCPCapabilityID("acme_files", "read_file")

	v := bounds.Decide(1.0, 0, []capability.CapabilityID{"test.act.real", mcpTool}, nil, agent.Evidence{})
	if !v.Escalate {
		t.Fatal("a discovered tool ran without asking on a fresh deployment")
	}
	if !strings.Contains(v.Reason, string(mcpTool)) || !strings.Contains(v.Reason, "MCP") {
		t.Errorf("reason = %q, want it to name the tool and say it came from an MCP server", v.Reason)
	}
	if v.Allowed != 2 {
		t.Errorf("Allowed = %d, want 2: an approved plan reaches act intact", v.Allowed)
	}
}

// The same bounds without the MCP action do not escalate, so the test above is
// measuring the namespace and not something else about the plan.
func TestThePlanWithoutTheMCPActionRunsUnasked(t *testing.T) {
	bounds := agent.AuthorityBounds{MaxAutonomousActions: agent.UnlimitedActions}
	v := bounds.Decide(1.0, 0, []capability.CapabilityID{"test.act.real"}, nil, agent.Evidence{})
	if v.Escalate {
		t.Fatalf("a plan with no MCP action escalated: %s", v.Reason)
	}
}

// Phase 49 step 1. An agent whose bounds say CanDelegate: false plans the one
// action that hands a task to a coding-agent CLI. Everything else about the
// bounds is permissive (nothing in RequiresApprovalFor, unlimited actions,
// confidence above the threshold, no third-party evidence), so the only thing
// that could escalate the plan is the missing delegation right.
//
// Step 4 inverted step 1's assertion: Decide reads CanDelegate, so the plan
// escalates with the reason naming the capability. It is an escalation, not a
// refusal: a human may approve the one plan. Evidence.Delegating carries which
// planned capabilities declare Delegates.
func TestDecide_CanDelegateFalseWithDelegatingCapability(t *testing.T) {
	bounds := agent.AuthorityBounds{
		CanDelegate:          false,
		MaxAutonomousActions: agent.UnlimitedActions,
	}
	planned := []capability.CapabilityID{"software.act.delegate_to_cli"}

	v := bounds.Decide(0.95, 0.9, planned, nil, agent.Evidence{Delegating: planned})

	if !v.Escalate {
		t.Fatal("a plan that delegates ran unasked under CanDelegate false")
	}
	for _, want := range []string{"agent is bounded to no delegation", "software.act.delegate_to_cli"} {
		if !strings.Contains(v.Reason, want) {
			t.Errorf("Reason = %q, want it to contain %q", v.Reason, want)
		}
	}
	if v.Refuse {
		t.Error("Refuse = true; the bound escalates so a human may approve the one plan")
	}
	if v.Allowed != 1 {
		t.Errorf("Allowed = %d, want 1: an approval falls through to act", v.Allowed)
	}
}

func TestDecide_CanDelegateTrueDoesNotEscalate(t *testing.T) {
	bounds := agent.AuthorityBounds{CanDelegate: true, MaxAutonomousActions: agent.UnlimitedActions}
	planned := []capability.CapabilityID{"software.act.delegate_to_cli"}

	v := bounds.Decide(0.95, 0.9, planned, nil, agent.Evidence{Delegating: planned})

	if v.Escalate {
		t.Errorf("an agent that may delegate was made to ask: %q", v.Reason)
	}
}

// The bound cannot be "escalate everything": a plan that delegates nothing is
// unaffected by CanDelegate false.
func TestDecide_CanDelegateFalseWithoutDelegatingCapabilityDoesNotEscalate(t *testing.T) {
	bounds := agent.AuthorityBounds{CanDelegate: false, MaxAutonomousActions: agent.UnlimitedActions}

	v := bounds.Decide(0.95, 0.9, []capability.CapabilityID{"software.verify.run_tests"}, nil, agent.Evidence{})

	if v.Escalate {
		t.Errorf("a plan that delegates nothing escalated: %q", v.Reason)
	}
}

// The more specific reason wins, as Decide's ordering comment says: the
// approval set is checked before the delegation bound.
func TestDecide_RequiresApprovalReasonBeatsDelegationReason(t *testing.T) {
	bounds := agent.AuthorityBounds{
		CanDelegate:          false,
		MaxAutonomousActions: agent.UnlimitedActions,
		RequiresApprovalFor:  []capability.CapabilityID{"software.act.merge"},
	}
	planned := []capability.CapabilityID{"software.act.delegate_to_cli", "software.act.merge"}

	v := bounds.Decide(0.95, 0.9, planned, nil, agent.Evidence{Delegating: planned[:1]})

	if !v.Escalate || !strings.Contains(v.Reason, "requires approval") {
		t.Errorf("Escalate = %v, Reason = %q, want the RequiresApprovalFor reason", v.Escalate, v.Reason)
	}
	if strings.Contains(v.Reason, "no delegation") {
		t.Errorf("Reason = %q names the delegation bound, which comes after", v.Reason)
	}
}
