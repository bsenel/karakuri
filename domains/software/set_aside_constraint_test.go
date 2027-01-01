package software

// Phase 40 step 14d: the planner is told a set-aside item is not to be
// repaired, in the same prompt as the unmergeable-prs constraint that says to
// repair it first. The constraint has to hold the exception, or the two
// contradict each other.

import (
	"testing"
	"time"

	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	featureloop "github.com/bsenel/karakuri/internal/feature/loop"
)

func TestTheUnmergeableConstraintExceptsWhatIsSetAside(t *testing.T) {
	const branch = "karakuri/phase-54-model-call-records"
	var delivery string
	for _, c := range streamTemplate(t, roadmapDeliveryTemplateID).Constraints {
		if c.ID == unmergeablePRsConstraint.ID {
			delivery = c.Description
		}
	}
	if delivery == "" {
		t.Fatal("the delivery template has no unmergeable-prs constraint")
	}
	notice := featureloop.SetAsideNotice([]coreloop.SetAside{
		{Kind: "unmergeable_pr", Subject: branch, At: time.Date(2026, 3, 4, 13, 0, 0, 0, time.UTC)},
	})
	requirePhrases(t, "the notice", notice, branch, "set aside", "no action", "repair")

	for where, text := range map[string]string{
		"the delivery template's constraint":  delivery,
		"the constraint of the other streams": unmergeablePRsConstraint.Description,
	} {
		requirePhrases(t, where, text,
			"repairs each one", // the rule the exception is to
			"told is set aside", "not repaired", "taken up again")
	}
}
