package loop

// Phase 48 step 5: delivery plans independent groups in parallel when the
// owner allows it.
//
// What the code does today, read before writing these (2026-12-13): the
// planning prompt (stepReason, reason.go) always offers depends_on: [] and
// paths, and never tells the planner a ceiling or an allowance; the act step
// (stepAct, act.go) bounds the actions at once by serviceImpl.maxParallelActions
// alone and reads nothing from the objective. So a brief cannot lower what a
// deployment's ceiling allows, and a planner is never told how many groups it
// may plan.
//
// The seam these tests pin, chosen as the smallest real one: the owner's brief
// is the objective's Description, and it allows parallel groups by a line
// "parallel_groups: N" (N a whole number). The number of groups one pass runs
// at once is min(N, loop.max_parallel_actions). A brief without that line
// leaves the ceiling alone, as every objective has today (the step 2 tests
// hold that); the delivery template's description carries the line's rule so
// the owner's brief can add it.
//
// The planning prompt names the number ("at most N groups at once") only when
// it is above 1, that is when the brief allows more than one AND the ceiling is
// above 1; otherwise it says nothing of the sort.

import (
	"context"
	"fmt"
	"strings"
	"testing"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/loop"
)

// threeGroupsPlan is what a fake planner returns for an order of three
// independent groups: three write actions on three branches, each with
// depends_on [] and disjoint paths.
func threeGroupsPlan() string {
	var acts []string
	for i := 0; i < 3; i++ {
		acts = append(acts, fmt.Sprintf(
			`{"capability":%q,"params":{"branch":"karakuri/phase-9-step-%02d-g"},"reason":"group %d","env_id":"test.env.par","depends_on":[],"paths":["own/a%d.txt"]}`,
			parCap(i), i, i, i))
	}
	return `{"actions":[` + strings.Join(acts, ",") + `],"confidence":0.9,"reasoning":"three independent groups"}`
}

// planAndAct runs the fake planner, then the act step on what it planned, with
// the given brief and ceiling. It returns the prompt the planner saw.
func planAndAct(t *testing.T, brief string, ceiling int) (*parEnv, string) {
	t.Helper()
	env := newParEnv()
	sc, _ := parFixture(t, env, ceiling)
	sc.obj.Description = brief
	planner := &scriptedAgent{scripted: []coreagent.Output{{Content: threeGroupsPlan(), Confidence: 0.9}}}
	sc.agent = planner

	p := stepReason(context.Background(), sc, loop.WorldState{})
	if len(p.Actions) != 3 {
		t.Fatalf("planner's plan has %d actions, want the three groups", len(p.Actions))
	}
	out := stepAct(context.Background(), sc, p)
	if len(out) != 3 {
		t.Fatalf("act produced %d outcomes, want 3", len(out))
	}
	if len(planner.tasksSeen) == 0 {
		t.Fatal("the planner was never asked")
	}
	return env, planner.tasksSeen[0]
}

// (a) The brief allows two, the ceiling is 3, the order holds three
// independent groups: two start together and the third waits for a slot.
func TestParallelGroupsBriefAllowingTwoStartsTwoAndTheThirdWaitsForASlot(t *testing.T) {
	env, _ := planAndAct(t, "Deliver the roadmap in order.\nparallel_groups: 2\n", 3)

	s0, s1, s2 := env.mustSpan(t, 0), env.mustSpan(t, 1), env.mustSpan(t, 2)
	if !overlaps(s0, s1) {
		t.Error("groups 0 and 1 did not run together though the brief allows two")
	}
	firstFree := s0.end
	if s1.end.Before(firstFree) {
		firstFree = s1.end
	}
	if s2.start.Before(firstFree) {
		t.Errorf("group 2 started %s before a slot freed; the brief allows only two at once (ceiling 3)",
			firstFree.Sub(s2.start))
	}
}

// (b) A brief that does not allow it, or a ceiling of 1, gives one group at a
// time; the act step enforces it, whatever the planner wrote.
func TestParallelGroupsOneAtATimeWhenTheBriefOrTheCeilingSaysOne(t *testing.T) {
	cases := []struct {
		name    string
		brief   string
		ceiling int
	}{
		{"brief says one, ceiling 3", "parallel_groups: 1", 3},
		{"brief allows 2, ceiling 1", "parallel_groups: 2", 1},
		{"brief allows 3, ceiling 1", "Deliver in order.\nparallel_groups: 3", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env, _ := planAndAct(t, c.brief, c.ceiling)
			for i := 0; i < 3; i++ {
				for j := i + 1; j < 3; j++ {
					if overlaps(env.mustSpan(t, i), env.mustSpan(t, j)) {
						t.Errorf("groups %d and %d overlapped; want one group at a time", i, j)
					}
				}
			}
		})
	}
}

// (b) The brief may allow fewer than the ceiling but never more: allowing 5
// under a ceiling of 2 still starts two.
func TestParallelGroupsTheCeilingStillBoundsWhatTheBriefAllows(t *testing.T) {
	env, _ := planAndAct(t, "parallel_groups: 5", 2)
	s0, s1, s2 := env.mustSpan(t, 0), env.mustSpan(t, 1), env.mustSpan(t, 2)
	if !overlaps(s0, s1) {
		t.Error("groups 0 and 1 did not run together under a ceiling of 2")
	}
	if overlaps(s0, s2) && overlaps(s1, s2) {
		t.Error("all three groups ran together under a ceiling of 2")
	}
}

// (c) What the planner is told appears only when both conditions hold.
func TestParallelGroupsPlannerIsToldTheNumberOnlyWhenBothConditionsHold(t *testing.T) {
	const told = "at most %d groups at once"
	cases := []struct {
		name    string
		brief   string
		ceiling int
		want    int // 0: the prompt says nothing about groups at once
	}{
		{"brief 2, ceiling 2", "parallel_groups: 2", 2, 2},
		{"brief 2, ceiling 3", "Order.\nparallel_groups: 2\nMore.", 3, 2},
		{"brief 4, ceiling 3", "parallel_groups: 4", 3, 3},
		{"brief 2, ceiling 1", "parallel_groups: 2", 1, 0},
		{"brief 1, ceiling 3", "parallel_groups: 1", 3, 0},
		{"brief silent, ceiling 3", "Deliver the roadmap in order.", 3, 0},
		{"brief 0, ceiling 3", "parallel_groups: 0", 3, 0},
		{"brief not a number, ceiling 3", "parallel_groups: many", 3, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sc := scriptedReasonContext(t, &scriptedAgent{scripted: []coreagent.Output{{Content: goodPlan, Confidence: 0.8}}})
			sc.obj.Description = c.brief
			sc.svc.maxParallelActions = c.ceiling
			stepReason(context.Background(), sc, loop.WorldState{})
			task := sc.agent.(*scriptedAgent).tasksSeen[0]

			if c.want == 0 {
				if strings.Contains(task, "groups at once") {
					t.Errorf("the prompt speaks of groups at once though not both conditions hold:\n%s", task)
				}
				return
			}
			if want := fmt.Sprintf(told, c.want); !strings.Contains(task, want) {
				t.Errorf("the prompt does not say %q:\n%s", want, task)
			}
		})
	}
}

// A planner told the number must also be told what such a group is: the first
// groups of the owner's order that are independent of each other, each as its
// own action with depends_on [] and declared paths.
func TestParallelGroupsNoticeSaysWhichGroupsMayRunTogether(t *testing.T) {
	sc := scriptedReasonContext(t, &scriptedAgent{scripted: []coreagent.Output{{Content: goodPlan, Confidence: 0.8}}})
	sc.obj.Description = "parallel_groups: 2"
	sc.svc.maxParallelActions = 2
	stepReason(context.Background(), sc, loop.WorldState{})
	task := sc.agent.(*scriptedAgent).tasksSeen[0]

	for _, want := range []string{"its own action", "owner's order", "independent of each other", "groups at once"} {
		if !strings.Contains(task, want) {
			t.Errorf("the prompt does not mention %q", want)
		}
	}
}
