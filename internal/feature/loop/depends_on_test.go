package loop

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
)

// Phase 48 step 1: a plan says which actions depend on which.

func depsOf(idx ...int) *[]int {
	if idx == nil {
		idx = []int{}
	}
	return &idx
}

// A plan with no depends_on anywhere orders exactly as today: each action
// waits for the one before it, and the first waits for nothing.
func TestDependsOnAbsentMeansThePreviousAction(t *testing.T) {
	raw := `{"actions":[{"capability":"a"},{"capability":"b"},{"capability":"c"}],"confidence":0.9}`
	var p plan
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	got := p.resolvedDependencies()
	want := [][]int{{}, {0}, {1}}
	if len(got) != len(want) {
		t.Fatalf("resolved %d dependency lists, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if len(got[i]) != len(want[i]) || (len(want[i]) > 0 && got[i][0] != want[i][0]) {
			t.Errorf("action %d depends on %v, want %v", i, got[i], want[i])
		}
	}
}

// An explicit empty list resolves to no dependency, unlike an absent field.
func TestDependsOnExplicitEmptyMeansNothing(t *testing.T) {
	p := plan{Actions: []plannedAction{{CapabilityID: "a"}, {CapabilityID: "b", DependsOn: depsOf()}}}
	got := p.resolvedDependencies()
	if len(got) != 2 || len(got[1]) != 0 {
		t.Errorf("action 1 with depends_on [] resolved to %v, want no dependency", got)
	}
}

func TestDependsOnEmptyListIsDistinctFromAbsent(t *testing.T) {
	var p plan
	raw := `{"actions":[{"capability":"a"},{"capability":"b","depends_on":[]},{"capability":"c","depends_on":[0]}]}`
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	if p.Actions[0].DependsOn != nil {
		t.Errorf("an absent depends_on parsed as %v, want nil", *p.Actions[0].DependsOn)
	}
	if p.Actions[1].DependsOn == nil || len(*p.Actions[1].DependsOn) != 0 {
		t.Errorf("depends_on [] parsed as %v, want a non-nil empty list", p.Actions[1].DependsOn)
	}
	if p.Actions[2].DependsOn == nil || !reflect.DeepEqual(*p.Actions[2].DependsOn, []int{0}) {
		t.Errorf("depends_on [0] parsed as %v", p.Actions[2].DependsOn)
	}
}

func TestDependsOnSurvivesAJSONRoundTrip(t *testing.T) {
	in := plan{Confidence: 0.9, Actions: []plannedAction{
		{CapabilityID: "a"},
		{CapabilityID: "b", DependsOn: depsOf()},
		{CapabilityID: "c", DependsOn: depsOf(0, 1)},
	}}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out plan
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out.Actions[0].DependsOn != nil {
		t.Errorf("absent became %v after a round trip", *out.Actions[0].DependsOn)
	}
	if out.Actions[1].DependsOn == nil || len(*out.Actions[1].DependsOn) != 0 {
		t.Errorf("[] became %v after a round trip, in %s", out.Actions[1].DependsOn, raw)
	}
	if out.Actions[2].DependsOn == nil || !reflect.DeepEqual(*out.Actions[2].DependsOn, []int{0, 1}) {
		t.Errorf("[0 1] became %v after a round trip", out.Actions[2].DependsOn)
	}
}

// The plan a checkpoint records is the plan an approval runs, so depends_on
// must survive being stored there and read back: an absent field must not
// become [] (it would run in parallel) nor [] become absent (it would
// serialize).
func TestDependsOnSurvivesTheCheckpointRecord(t *testing.T) {
	ctx := context.Background()
	sc := delegationFixture(t, false)
	p := plan{Confidence: 0.99, Actions: []plannedAction{
		{CapabilityID: "software.verify.run_tests"},
		{CapabilityID: "software.verify.run_tests", DependsOn: depsOf()},
		{CapabilityID: "software.act.delegate_to_cli", DependsOn: depsOf(0, 1)},
	}}

	if _, paused := stepDecide(ctx, sc, p, nil); !paused {
		t.Fatal("the fixture's plan did not reach a checkpoint")
	}
	if sc.state.result.CheckpointID == nil {
		t.Fatal("no checkpoint recorded")
	}
	got, ok := sc.svc.planShownAt(ctx, *sc.state.result.CheckpointID)
	if !ok || len(got.plan.Actions) != 3 {
		t.Fatalf("plan read back from the checkpoint: ok=%v actions=%d", ok, len(got.plan.Actions))
	}
	a := got.plan.Actions
	if a[0].DependsOn != nil {
		t.Errorf("absent became %v in the checkpoint", *a[0].DependsOn)
	}
	if a[1].DependsOn == nil || len(*a[1].DependsOn) != 0 {
		t.Errorf("[] became %v in the checkpoint", a[1].DependsOn)
	}
	if a[2].DependsOn == nil || !reflect.DeepEqual(*a[2].DependsOn, []int{0, 1}) {
		t.Errorf("[0 1] became %v in the checkpoint", a[2].DependsOn)
	}
}

func dependsOnBounds() coreagent.AuthorityBounds {
	return coreagent.AuthorityBounds{MaxAutonomousActions: coreagent.UnlimitedActions}
}

func TestDependsOnDecideRefusesBadReferences(t *testing.T) {
	cases := []struct {
		name    string
		actions []plannedAction
		index   int
	}{
		{"forward reference", []plannedAction{{CapabilityID: "a", DependsOn: depsOf(1)}, {CapabilityID: "b"}}, 0},
		{"self reference", []plannedAction{{CapabilityID: "a"}, {CapabilityID: "b", DependsOn: depsOf(1)}}, 1},
		{"index that does not exist", []plannedAction{{CapabilityID: "a"}, {CapabilityID: "b", DependsOn: depsOf(7)}}, 1},
		{"negative index", []plannedAction{{CapabilityID: "a"}, {CapabilityID: "b", DependsOn: depsOf(-1)}}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			sc := decideFixture(t, dependsOnBounds())

			got, paused := stepDecide(ctx, sc, plan{Confidence: 0.99, Actions: tc.actions}, nil)

			if paused {
				t.Error("a refused plan paused the loop")
			}
			if len(got.Actions) != 0 {
				t.Errorf("a refused plan still carries %d actions into act", len(got.Actions))
			}
			rows := boundsRows(t, sc)
			if len(rows) != 1 {
				t.Fatalf("bounds rows = %d, want exactly one refusal", len(rows))
			}
			want := fmt.Sprintf("action %d", tc.index)
			if !strings.Contains(rows[0].EscalationReason, want) {
				t.Errorf("the refusal's reason %q does not name %q", rows[0].EscalationReason, want)
			}
			if sc.state.planRefused != rows[0].EscalationReason {
				t.Errorf("plan_refused = %q, want the refusal's %q", sc.state.planRefused, rows[0].EscalationReason)
			}
			if !sc.state.refused {
				t.Error("the run was not marked refused")
			}
		})
	}
}

func TestDependsOnDecideAcceptsABackwardReference(t *testing.T) {
	sc := decideFixture(t, dependsOnBounds())
	p := plan{Confidence: 0.99, Actions: []plannedAction{
		{CapabilityID: "a"}, {CapabilityID: "b"}, {CapabilityID: "c", DependsOn: depsOf(0)},
	}}

	got, paused := stepDecide(context.Background(), sc, p, nil)

	if paused {
		t.Error("a valid plan paused the loop")
	}
	if len(got.Actions) != 3 {
		t.Errorf("a valid plan carries %d actions, want 3", len(got.Actions))
	}
	if rows := boundsRows(t, sc); len(rows) != 0 {
		t.Errorf("a valid plan wrote %d bounds rows", len(rows))
	}
	if sc.state.refused {
		t.Error("a valid plan was marked refused")
	}
}
