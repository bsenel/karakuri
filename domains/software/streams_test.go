package software

import (
	"math"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/core/objective"
)

// The delivery brief tells a pass to mark a ticked group's pull request ready
// and to stack a later group of the same phase on the earlier head (Phase 44
// step 1); the plan follows the brief, so the brief is what carries it.
func TestRoadmapDeliveryBriefMarksReadyAndStacks(t *testing.T) {
	desc := streamTemplate(t, roadmapDeliveryTemplateID).Description
	for _, want := range []string{
		"When a group's checklist is fully ticked, the plan includes software.act.mark_ready with params.branch",
		"a later group of the same phase opens with software.act.create_pr params.base_branch set to the earlier group's head",
		"Once the earlier group's pull request merges, the first action on the later group's branch merges main into it, keeping both sides, never rebasing",
	} {
		if !strings.Contains(desc, want) {
			t.Errorf("the delivery brief does not say %q:\n%s", want, desc)
		}
	}
}

// The delivery brief tells a pass to settle each salvage branch the git
// observation lists: take it onto the item's own branch once that item's tests
// pass, or delete it, and say which (Phase 44 step 2). Like the rule above, the
// plan follows the brief, so the brief is what carries it.
func TestRoadmapDeliveryBriefSettlesSalvageBranches(t *testing.T) {
	desc := streamTemplate(t, roadmapDeliveryTemplateID).Description
	for _, want := range []string{
		"A salvage branch (karakuri/salvage/...) holds a failed coding action's uncommitted work",
		"For each one the git observation lists, the plan either cherry-picks it",
		"cherry-picks it onto the item's branch in a write action that then runs that item's targeted tests and keeps it only if they pass",
		"or discards it with git push origin --delete <branch>",
		"The action's reason says which it chose and why",
		"never onto main",
	} {
		if !strings.Contains(desc, want) {
			t.Errorf("the delivery brief does not say %q:\n%s", want, desc)
		}
	}
}

// streamCases is what each standing stream template is pinned to: how its
// author regards a mistake, and the agent whose bounds it runs under.
var streamCases = []struct {
	id    string
	risk  objective.RiskClass
	agent string
}{
	// The proposal streams run as the proposer (Phase 40 step 10, ADR 030).
	{marketDiscoveryTemplateID, objective.RiskRoutine, string(AgentProposer)},
	{engineeringBacklogTemplateID, objective.RiskRoutine, string(AgentProposer)},
	{uxImprovementTemplateID, objective.RiskConsequential, "software.agent.implementer"},
	{roadmapDeliveryTemplateID, objective.RiskConsequential, "software.agent.implementer"},
}

// streamTemplate goes through the pack rather than streamTemplates(): a
// template the pack does not return is one nobody can instantiate.
func streamTemplate(t *testing.T, id string) objective.Template {
	t.Helper()
	for _, tpl := range New().ObjectiveTemplates() {
		if tpl.ID == id {
			return tpl
		}
	}
	t.Fatalf("the software pack declares no %s template", id)
	return objective.Template{}
}

func TestStreamTemplatesAreDeclaredByThePack(t *testing.T) {
	declared := map[string]int{}
	for _, tpl := range New().ObjectiveTemplates() {
		declared[tpl.ID]++
	}
	for _, tc := range streamCases {
		t.Run(tc.id, func(t *testing.T) {
			if n := declared[tc.id]; n != 1 {
				t.Errorf("the pack returns %s %d times, want 1", tc.id, n)
			}
		})
	}
}

// An unclassified template is one whose author has not said how they regard
// it, which is not an answer a standing objective can run on.
func TestStreamTemplatesAreRiskClassified(t *testing.T) {
	for _, tc := range streamCases {
		t.Run(tc.id, func(t *testing.T) {
			tpl := streamTemplate(t, tc.id)
			if !tpl.Risk.Valid() {
				t.Errorf("Risk = %q, which is not a risk class", tpl.Risk)
			}
			if tpl.Risk == objective.RiskUnclassified {
				t.Error("the template is unclassified")
			}
			if tpl.Risk != tc.risk {
				t.Errorf("Risk = %q, want %q", tpl.Risk, tc.risk)
			}
		})
	}
}

// Without a named agent the objective inherits whichever agent this pack
// declares first.
func TestStreamTemplatesNameTheirAgent(t *testing.T) {
	declared := map[string]bool{}
	for _, a := range New().AgentDefinitions() {
		declared[string(a.ID)] = true
	}
	for _, tc := range streamCases {
		t.Run(tc.id, func(t *testing.T) {
			tpl := streamTemplate(t, tc.id)
			if len(tpl.SuggestedAgents) == 0 {
				t.Fatalf("%s names no agent; it would run under whichever this pack declares first", tc.id)
			}
			for _, a := range tpl.SuggestedAgents {
				if !declared[string(a.ID)] {
					t.Errorf("%s names agent %q, which this pack does not declare", tc.id, a.ID)
				}
			}
			if got := string(tpl.SuggestedAgents[0].ID); got != tc.agent {
				t.Errorf("%s names %q, want %q", tc.id, got, tc.agent)
			}
		})
	}
}

func TestStreamCriteriaWeightsSumToOne(t *testing.T) {
	for _, tc := range streamCases {
		t.Run(tc.id, func(t *testing.T) {
			criteria := streamTemplate(t, tc.id).SuccessCriteria
			var sum float64
			for _, crit := range criteria {
				sum += crit.Weight
			}
			if math.Abs(sum-1.0) > 1e-9 {
				t.Errorf("criterion weights sum to %v, want 1.0", sum)
			}
		})
	}
}

// A stream keeps running, so what it must never do is a hard constraint
// rather than something each iteration is trusted to remember.
func TestStreamTemplatesForbidMerging(t *testing.T) {
	for _, tc := range streamCases {
		t.Run(tc.id, func(t *testing.T) {
			for _, c := range streamTemplate(t, tc.id).Constraints {
				if c.ID != "no-merge" {
					continue
				}
				if !c.Hard {
					t.Error("no-merge is not a hard constraint")
				}
				if c.Expression != "no_merge" {
					t.Errorf("no-merge expression = %q, want %q", c.Expression, "no_merge")
				}
				return
			}
			t.Error("the template carries no no-merge constraint")
		})
	}
}

// Phase 48 step 5: the delivery brief says when a pass may plan the next
// independent groups of the order at once, so the owner's brief can allow it
// with a parallel_groups line. Without that rule in the template the planner
// is never told what the line means.
func TestRoadmapDeliveryBriefPlansIndependentGroupsInParallelOnlyWhenAllowed(t *testing.T) {
	desc := streamTemplate(t, roadmapDeliveryTemplateID).Description
	for _, want := range []string{
		"parallel_groups",
		"the first groups of the order that are independent of each other",
		"each on its own branch with depends_on: [] and declared paths",
		"Without that line, or when the prompt does not name a number of groups at once, plan one group",
	} {
		if !strings.Contains(desc, want) {
			t.Errorf("the delivery brief does not say %q:\n%s", want, desc)
		}
	}
}
