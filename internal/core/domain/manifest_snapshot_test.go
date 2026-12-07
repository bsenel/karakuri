package domain_test

import (
	"testing"

	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/objective"
)

// quietPack answers only what ManifestOf reads; the rest of Pack is nil.
type quietPack struct{ domain.Pack }

func (quietPack) Capabilities() []capability.Capability    { return nil }
func (quietPack) ObjectiveTemplates() []objective.Template { return nil }
func (quietPack) AgentDefinitions() []agent.Definition     { return nil }
func (quietPack) PlannerHints() []domain.PlannerHint       { return nil }

type namingPack struct{ quietPack }

func (namingPack) SnapshotProbe() (capability.CapabilityID, *domain.CallContract) {
	return "naming.snapshot", &domain.CallContract{ObjectiveID: "unseen"}
}

var _ domain.SnapshotNamer = namingPack{}

func TestManifestOfCarriesTheSnapshotToolAndBlindContractAPackNames(t *testing.T) {
	m := domain.ManifestOf(namingPack{})
	if m.SnapshotTool != "naming.snapshot" {
		t.Errorf("SnapshotTool = %q, want naming.snapshot", m.SnapshotTool)
	}
	if m.BlindContract == nil || m.BlindContract.ObjectiveID != "unseen" {
		t.Errorf("BlindContract = %+v, want the pack's", m.BlindContract)
	}
}

func TestManifestOfNamesNoSnapshotForAPackThatNamesNone(t *testing.T) {
	m := domain.ManifestOf(quietPack{})
	if m.SnapshotTool != "" || m.BlindContract != nil {
		t.Errorf("SnapshotTool = %q, BlindContract = %+v, want neither", m.SnapshotTool, m.BlindContract)
	}
}
