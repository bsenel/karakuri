package software

import (
	"testing"

	"github.com/bsenel/karakuri/internal/core/capability"
)

// Phase 55 step 2: these are the capabilities whose cut call has an unknown
// outcome. The declaration is its own field: Writes, which the authority
// policy and the pack's worktrees read, stays on the four it was on.
func TestExactlyTheseCapabilitiesDeclareChangesOutside(t *testing.T) {
	changes := map[capability.CapabilityID]bool{
		"software.act.create_pr":       true,
		CapMarkReady:                   true,
		CapPostReview:                  true,
		CapJudgeDiff:                   true,
		"software.act.create_ticket":   true,
		"software.act.send_message":    true,
		"software.act.write_code":      true,
		"software.act.write_test":      true,
		"software.act.delegate_to_cli": true,
		"software.act.shell_exec":      true,
		CapRunRemediation:              true,
	}
	writes := map[capability.CapabilityID]bool{
		"software.act.create_pr":       true,
		"software.act.write_code":      true,
		"software.act.write_test":      true,
		"software.act.delegate_to_cli": true,
	}
	seen := map[capability.CapabilityID]bool{}
	for _, c := range New().Capabilities() {
		seen[c.ID] = true
		if c.ChangesOutside != changes[c.ID] {
			t.Errorf("%s: ChangesOutside = %v, want %v", c.ID, c.ChangesOutside, changes[c.ID])
		}
		if c.Writes != writes[c.ID] {
			t.Errorf("%s: Writes = %v, want %v", c.ID, c.Writes, writes[c.ID])
		}
	}
	for id := range changes {
		if !seen[id] {
			t.Errorf("%s is not registered by the software pack", id)
		}
	}
}
