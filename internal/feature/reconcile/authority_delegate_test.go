package reconcile

import (
	"testing"

	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/objective"
)

// Phase 49 step 3. Only the sense and unknown levels write CanDelegate false;
// a standing objective at act_with_notice or act keeps the agent's own bound,
// so an Implementer planning write_code does not escalate for delegation.
func TestEffectiveAuthorityKeepsCanDelegateWhereTheAgentActs(t *testing.T) {
	def := agent.Definition{Authority: agent.AuthorityBounds{
		MaxAutonomousActions: 20, ConfidenceThreshold: 0.75, CanDelegate: true,
	}}
	planned := []capability.CapabilityID{"software.act.write_code"}
	ev := agent.Evidence{Delegating: planned}

	for _, level := range []objective.AutonomyLevel{objective.AutonomyActWithNotice, objective.AutonomyAct, objective.AutonomyPropose} {
		if !effectiveAuthority(def, objective.Template{}, level).CanDelegate {
			t.Errorf("%s: CanDelegate dropped", level)
		}
	}
	for _, level := range []objective.AutonomyLevel{objective.AutonomyActWithNotice, objective.AutonomyAct} {
		b := effectiveAuthority(def, objective.Template{}, level)
		if v := b.Decide(0.95, b.ConfidenceThreshold, planned, nil, ev); v.Escalate {
			t.Errorf("%s: a delegating plan escalated: %q", level, v.Reason)
		}
	}
}
