package software

import (
	"testing"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
)

// Phase 49 step 2. The three capabilities cliPrompt routes to a CLI declare
// Delegates, as does the diff judge that starts one itself (EB-018), and no
// other does: the field is declared rather than inferred from the name, so this
// is the one place the two are tied together.
func TestExactlyTheCliCapabilitiesDeclareDelegates(t *testing.T) {
	want := map[capability.CapabilityID]bool{
		"software.act.delegate_to_cli": true,
		"software.act.write_code":      true,
		"software.act.write_test":      true,
		CapJudgeDiff:                   true,
	}
	seen := map[capability.CapabilityID]bool{}
	for _, c := range New().Capabilities() {
		seen[c.ID] = true
		if c.Delegates != want[c.ID] {
			t.Errorf("%s: Delegates = %v, want %v", c.ID, c.Delegates, want[c.ID])
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("%s is not registered by the software pack", id)
		}
	}
	if !seen["software.verify.run_tests"] {
		t.Error("software.verify.run_tests is not registered; the non-delegating case checks nothing")
	}
}

// Phase 49 step 3 and the acceptance. An Implementer plan of one write_code at
// its current autonomy escalates exactly as often once the bound is kept as it
// did before, because the pack declares the Implementer may delegate.
func TestImplementerPlanOfWriteCodeEscalatesAsBefore(t *testing.T) {
	var def *coreagent.Definition
	defs := New().AgentDefinitions()
	for i := range defs {
		if defs[i].ID == "software.agent.implementer" {
			def = &defs[i]
		}
	}
	if def == nil {
		t.Fatal("software.agent.implementer is not defined")
	}
	if !def.Authority.CanDelegate {
		t.Fatal("the Implementer writes through a CLI and must declare CanDelegate true, or every plan of its escalates")
	}

	planned := []capability.CapabilityID{"software.act.write_code"}
	for _, confidence := range []float64{0.5, 0.75, 0.95} {
		before := def.Authority.Decide(confidence, def.Authority.ConfidenceThreshold, planned, nil, coreagent.Evidence{})
		after := def.Authority.Decide(confidence, def.Authority.ConfidenceThreshold, planned, nil, coreagent.Evidence{Delegating: planned})
		if before.Escalate != after.Escalate || before.Reason != after.Reason {
			t.Errorf("confidence %.2f: escalation changed from (%v, %q) to (%v, %q)",
				confidence, before.Escalate, before.Reason, after.Escalate, after.Reason)
		}
	}
}
