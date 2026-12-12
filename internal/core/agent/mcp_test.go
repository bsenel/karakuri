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
// This pins the gap Phase 49 exists to close: Decide never reads CanDelegate
// (it checks provenance, delivered work, confidence, the approval set, MCP
// tools and the zero cap), so the plan runs unasked. Step 4 of Phase 49
// inverts this assertion to Escalate true with the reason
// "agent is bounded to no delegation".
func TestDecide_CanDelegateFalseWithDelegatingCapability(t *testing.T) {
	bounds := agent.AuthorityBounds{
		CanDelegate:          false,
		MaxAutonomousActions: agent.UnlimitedActions,
	}
	planned := []capability.CapabilityID{"software.act.delegate_to_cli"}

	v := bounds.Decide(0.95, 0.9, planned, nil, agent.Evidence{})

	// Observed: no escalation, so the declared bound is not kept today.
	if v.Escalate {
		t.Fatalf("Escalate = true (%q); the gap is closed, invert this case to want the reason %q", v.Reason, "agent is bounded to no delegation")
	}
	if v.Reason != "" || v.Refuse {
		t.Errorf("Reason = %q, Refuse = %v, want neither on an unescalated plan", v.Reason, v.Refuse)
	}
	if v.Allowed != 1 {
		t.Errorf("Allowed = %d, want 1", v.Allowed)
	}
}
