package conformance

import (
	"fmt"

	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
)

// decideFunc is the policy under test, so a check can be shown to fail a
// policy that ignores a bound.
type decideFunc func(b agent.AuthorityBounds, confidence, threshold float64, planned []capability.CapabilityID, writes []string, ev agent.Evidence) agent.Verdict

// checkDelegationBound runs each agent with CanDelegate false against every
// capability it holds that declares Delegates, and fails the pack when the
// policy does not escalate the plan (Phase 49 step 5). The bounds are copied
// with the action cap lifted and the approval list emptied, so a plan the
// policy escalates for one of those reasons does not pass the check for the
// wrong one.
func checkDelegationBound(p domain.Pack, decide decideFunc) Result {
	const name = "agent_bounds_behave"

	delegating := make(map[capability.CapabilityID]bool)
	for _, c := range p.Capabilities() {
		if c.Delegates {
			delegating[c.ID] = true
		}
	}

	for _, def := range p.AgentDefinitions() {
		if def.Authority.CanDelegate {
			continue
		}
		b := def.Authority
		b.MaxAutonomousActions = agent.UnlimitedActions
		b.RequiresApprovalFor = nil
		for _, id := range def.Capabilities {
			if !delegating[id] {
				continue
			}
			planned := []capability.CapabilityID{id}
			if v := decide(b, 1.0, 0, planned, nil, agent.Evidence{Delegating: planned}); !v.Escalate {
				return Result{Check: name, Passed: false, Message: fmt.Sprintf(
					"agent %q declares CanDelegate false and plans %q, which hands its task to a CLI, without asking", def.ID, id)}
			}
		}
	}
	return Result{Check: name, Passed: true}
}
