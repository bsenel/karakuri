package conformance_test

import (
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/conformance"
	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
)

func delegationPack(canDelegate bool) *boundsPack {
	p := packWith(agent.AuthorityBounds{MaxAutonomousActions: agent.UnlimitedActions, CanDelegate: canDelegate})
	p.agents[0].Capabilities = []capability.CapabilityID{"software.act.delegate_to_cli"}
	c := routingCap("software.act.delegate_to_cli", true)
	c.Delegates = true
	p.caps = append(p.caps, c)
	return p
}

func realDecide(b agent.AuthorityBounds, c, th float64, planned []capability.CapabilityID, w []string, ev agent.Evidence) agent.Verdict {
	return b.Decide(c, th, planned, w, ev)
}

// A policy that never reads CanDelegate is the defect Phase 49 closes; the
// check fails a pack whose agent plans a delegating capability under false and
// is not asked.
func TestDelegationBoundFailsAPolicyThatDoesNotEscalate(t *testing.T) {
	ignoring := func(_ agent.AuthorityBounds, _, _ float64, planned []capability.CapabilityID, _ []string, _ agent.Evidence) agent.Verdict {
		return agent.Verdict{Allowed: len(planned)}
	}
	got := conformance.CheckDelegationBound(delegationPack(false), ignoring)
	if got.Passed {
		t.Fatal("check passed an agent with CanDelegate false that plans software.act.delegate_to_cli without escalating")
	}
	for _, want := range []string{"fixture.agent.one", "software.act.delegate_to_cli"} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("message %q does not name %q", got.Message, want)
		}
	}
}

// The real policy passes both honest declarations, so the check cannot be
// satisfied by failing everything.
func TestDelegationBoundPassesTheRealPolicy(t *testing.T) {
	for _, can := range []bool{false, true} {
		if got := conformance.CheckDelegationBound(delegationPack(can), realDecide); !got.Passed {
			t.Errorf("CanDelegate=%v: check failed an honest pack: %s", can, got.Message)
		}
	}
}
