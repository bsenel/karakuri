package handler

import (
	"testing"

	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/objective"
)

// snapshotNamingPack answers only what liveProbe reads; the rest of Pack is nil.
type snapshotNamingPack struct{ domain.Pack }

func (snapshotNamingPack) Capabilities() []capability.Capability    { return nil }
func (snapshotNamingPack) ObjectiveTemplates() []objective.Template { return nil }
func (snapshotNamingPack) AgentDefinitions() []agent.Definition     { return nil }
func (snapshotNamingPack) PlannerHints() []domain.PlannerHint       { return nil }

func (snapshotNamingPack) SnapshotProbe() (capability.CapabilityID, *domain.CallContract) {
	return "naming.snapshot", &domain.CallContract{ObjectiveID: "unseen"}
}

func TestLiveProbeTakesTheSnapshotToolAndBlindContractThePackNames(t *testing.T) {
	probe := liveProbe(snapshotNamingPack{})
	if probe.SnapshotTool != "naming.snapshot" {
		t.Errorf("SnapshotTool = %q, want naming.snapshot", probe.SnapshotTool)
	}
	if probe.Blind == nil || probe.Blind.ObjectiveID != "unseen" {
		t.Errorf("Blind = %+v, want the pack's contract", probe.Blind)
	}
}
