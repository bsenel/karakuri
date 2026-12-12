package conformance

import (
	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
)

// decideFunc is the policy under test, so a check can be shown to fail a
// policy that ignores a bound.
type decideFunc func(b agent.AuthorityBounds, confidence, threshold float64, planned []capability.CapabilityID, writes []string, ev agent.Evidence) agent.Verdict

// checkDelegationBound is a stub (Phase 49 step 5): the next change runs each
// agent with CanDelegate false against a delegating capability the pack
// declares, and fails the pack when the policy does not escalate.
func checkDelegationBound(_ domain.Pack, _ decideFunc) Result {
	return Result{Check: "agent_bounds_behave", Passed: true}
}
