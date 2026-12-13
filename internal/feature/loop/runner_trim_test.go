package loop

import (
	"context"
	"reflect"
	"testing"

	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
)

// Phase 48 step 2: a checkpoint "modify" that removes an action must leave
// the kept actions' depends_on pointing at the same actions it pointed at
// before. A reference to a removed action is dropped and replaced by that
// action's own dependencies (renumbered, transitively). DependsOn is a
// *[]int, so nil (absent: waits for the previous action) differs from an
// explicit empty list (waits for nothing); an action whose only dependency
// was removed with no dependencies of its own must end with the latter.

func TestTrimRemovedActionsRenumbersDependsOn(t *testing.T) {
	cases := []struct {
		name    string
		actions []plannedAction
		remove  []string
		want    []plannedAction
	}{
		{
			name: "input 1: a later reference shifts down",
			actions: []plannedAction{
				{CapabilityID: "a"}, {CapabilityID: "b"},
				{CapabilityID: "c", DependsOn: depsOf()},
				{CapabilityID: "d", DependsOn: depsOf(1)},
			},
			remove: []string{"a"},
			want: []plannedAction{
				{CapabilityID: "b"},
				{CapabilityID: "c", DependsOn: depsOf()},
				{CapabilityID: "d", DependsOn: depsOf(0)},
			},
		},
		{
			name: "input 2: the only dependency removed leaves an explicit empty list",
			actions: []plannedAction{
				{CapabilityID: "x"},
				{CapabilityID: "y", DependsOn: depsOf(0)},
			},
			remove: []string{"x"},
			want:   []plannedAction{{CapabilityID: "y", DependsOn: depsOf()}},
		},
		{
			name: "removed action's own dependencies are inherited",
			actions: []plannedAction{
				{CapabilityID: "a"},
				{CapabilityID: "b", DependsOn: depsOf(0)},
				{CapabilityID: "c", DependsOn: depsOf(1)},
			},
			remove: []string{"b"},
			want: []plannedAction{
				{CapabilityID: "a"},
				{CapabilityID: "c", DependsOn: depsOf(0)},
			},
		},
		{
			name: "chain of removed actions is followed transitively",
			actions: []plannedAction{
				{CapabilityID: "a"},
				{CapabilityID: "b", DependsOn: depsOf(0)},
				{CapabilityID: "c", DependsOn: depsOf(1)},
				{CapabilityID: "d", DependsOn: depsOf(2)},
			},
			remove: []string{"b", "c"},
			want: []plannedAction{
				{CapabilityID: "a"},
				{CapabilityID: "d", DependsOn: depsOf(0)},
			},
		},
		{
			name: "chain removed down to nothing leaves an explicit empty list",
			actions: []plannedAction{
				{CapabilityID: "a"},
				{CapabilityID: "b", DependsOn: depsOf(0)},
				{CapabilityID: "c", DependsOn: depsOf(1)},
			},
			remove: []string{"a", "b"},
			want:   []plannedAction{{CapabilityID: "c", DependsOn: depsOf()}},
		},
		{
			name: "a plan with no depends_on is unchanged in kind",
			actions: []plannedAction{
				{CapabilityID: "a"}, {CapabilityID: "b"}, {CapabilityID: "c"},
			},
			remove: []string{"a"},
			want:   []plannedAction{{CapabilityID: "b"}, {CapabilityID: "c"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := trimRemovedActions(plan{Actions: tc.actions}, &corecheckpoint.Modifications{RemovedActions: tc.remove})
			if len(got.Actions) != len(tc.want) {
				t.Fatalf("kept %d actions, want %d: %+v", len(got.Actions), len(tc.want), got.Actions)
			}
			for i, w := range tc.want {
				g := got.Actions[i]
				if g.CapabilityID != w.CapabilityID {
					t.Errorf("action %d is %q, want %q", i, g.CapabilityID, w.CapabilityID)
				}
				switch {
				case w.DependsOn == nil && g.DependsOn != nil:
					t.Errorf("action %d (%s) gained depends_on %v, want it absent", i, g.CapabilityID, *g.DependsOn)
				case w.DependsOn != nil && g.DependsOn == nil:
					t.Errorf("action %d (%s) lost depends_on, want %v", i, g.CapabilityID, *w.DependsOn)
				case w.DependsOn != nil && !reflect.DeepEqual(*g.DependsOn, *w.DependsOn):
					t.Errorf("action %d (%s) depends_on = %v, want %v", i, g.CapabilityID, *g.DependsOn, *w.DependsOn)
				}
			}
		})
	}
}

// Removing x from [x, y depends_on [0]] with no note must not end the run:
// the trimmed plan reaches decide and passes validateDependsOn.
func TestApplyModificationRemovingADependencyIsNotRefused(t *testing.T) {
	sc := decideFixture(t, dependsOnBounds())
	draft := plan{Confidence: 0.99, Actions: []plannedAction{
		{CapabilityID: "x"},
		{CapabilityID: "y", DependsOn: depsOf(0)},
	}}
	dec := corecheckpoint.Decision{
		Choice:        "modify",
		Modifications: &corecheckpoint.Modifications{RemovedActions: []string{"x"}},
	}

	got, paused := sc.svc.applyModification(context.Background(), sc, draft, dec)

	if paused {
		t.Error("the modified plan paused the loop")
	}
	if rows := boundsRows(t, sc); len(rows) != 0 {
		t.Errorf("removing x wrote %d bounds rows, first: %q", len(rows), rows[0].EscalationReason)
	}
	if sc.state.refused {
		t.Errorf("the run was refused: %q", sc.state.planRefused)
	}
	if len(got.Actions) != 1 || got.Actions[0].CapabilityID != "y" {
		t.Fatalf("plan reaching act = %+v, want only y", got.Actions)
	}
	if err := validateDependsOn(got); err != nil {
		t.Errorf("the plan that reached decide fails validateDependsOn: %v", err)
	}
}
