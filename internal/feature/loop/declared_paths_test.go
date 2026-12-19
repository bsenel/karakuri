package loop

// Phase 48 step 3: actions whose declared paths overlap do not run at once.
//
// The fake sleeping environment of parallel_act_test.go reads overlap off the
// clock; the overlap rule itself is a table.

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func pathsOf(p ...string) *[]string { return &p }

func TestPathsOverlap(t *testing.T) {
	cases := []struct {
		name string
		a, b *[]string
		want bool
	}{
		{"same literal path", pathsOf("internal/app/no_target_writer_test.go"), pathsOf("internal/app/no_target_writer_test.go"), true},
		{"file under a ** pattern", pathsOf("docs/roadmap.md"), pathsOf("docs/**"), true},
		{"nested ** patterns", pathsOf("internal/**"), pathsOf("internal/feature/loop/**"), true},
		{"disjoint directories", pathsOf("internal/feature/loop/**"), pathsOf("web/src/**"), false},
		{"sibling files", pathsOf("internal/app/x.go"), pathsOf("internal/app/y.go"), false},
		{"file outside a ** pattern", pathsOf("docs/roadmap.md"), pathsOf("web/**"), false},
		{"undeclared against a path", nil, pathsOf("docs/roadmap.md"), true},
		{"undeclared against undeclared", nil, nil, true},
		{"any pair overlapping is enough", pathsOf("web/src/a.ts", "docs/roadmap.md"), pathsOf("cmd/**", "docs/**"), true},
		{"no pair overlapping", pathsOf("web/src/a.ts", "docs/roadmap.md"), pathsOf("cmd/**", "internal/**"), false},
		{"a wildcard in the middle keeps the prefix", pathsOf("internal/*/x.go"), pathsOf("internal/app/**"), true},
		{"a wildcard file name under a directory", pathsOf("docs/*.md"), pathsOf("docs/roadmap.md"), true},
		{"a pattern that starts with a wildcard overlaps anything", pathsOf("**/x.go"), pathsOf("internal/app/y.go"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pathsOverlap(tc.a, tc.b); got != tc.want {
				t.Errorf("pathsOverlap(%v, %v) = %v, want %v", derefPaths(tc.a), derefPaths(tc.b), got, tc.want)
			}
			if got := pathsOverlap(tc.b, tc.a); got != tc.want {
				t.Errorf("pathsOverlap is not symmetric: reversed gave %v, want %v", got, tc.want)
			}
		})
	}
}

func derefPaths(p *[]string) any {
	if p == nil {
		return "undeclared"
	}
	return *p
}

// declaring is action i, independent of the others, changing paths.
func declaring(i int, paths *[]string) plannedAction {
	a := parAction(i, depsOf())
	a.Paths = paths
	return a
}

const sharedTestFile = "internal/app/no_target_writer_test.go"

// Two actions declaring the same file never run at the same time, though
// neither depends on the other and the ceiling would let them.
func TestDeclaredPathsSameFileNeverOverlaps(t *testing.T) {
	env := newParEnv()
	sc, _ := parFixture(t, env, 2)
	out, took := timedAct(sc, parPlan(declaring(0, pathsOf(sharedTestFile)), declaring(1, pathsOf(sharedTestFile))))

	if len(out) != 2 || !out[0].Result.Success || !out[1].Result.Success {
		t.Fatalf("outcomes = %+v, want two successes", out)
	}
	if limit := time.Duration(1.9 * float64(parSleep)); took < limit {
		t.Errorf("act step took %s, want at least %s: two actions on one file run one after the other", took, limit)
	}
	if overlaps(env.mustSpan(t, 0), env.mustSpan(t, 1)) {
		t.Error("two actions declaring the same file overlapped in time")
	}
	if out[0].CapabilityID != parCap(0) || out[1].CapabilityID != parCap(1) {
		t.Errorf("outcomes are not in plan order: %s, %s", out[0].CapabilityID, out[1].CapabilityID)
	}
}

// Disjoint paths run together.
func TestDeclaredPathsDisjointPathsRunTogether(t *testing.T) {
	env := newParEnv()
	sc, _ := parFixture(t, env, 2)
	out, took := timedAct(sc, parPlan(declaring(0, pathsOf("internal/feature/loop/**")), declaring(1, pathsOf("web/src/**"))))

	if len(out) != 2 || !out[0].Result.Success || !out[1].Result.Success {
		t.Fatalf("outcomes = %+v, want two successes", out)
	}
	if limit := time.Duration(1.6 * float64(parSleep)); took >= limit {
		t.Errorf("act step took %s, want under %s: disjoint paths run together", took, limit)
	}
	if !overlaps(env.mustSpan(t, 0), env.mustSpan(t, 1)) {
		t.Error("two actions declaring disjoint paths did not overlap")
	}
}

// An action that declares nothing runs alone, between two that could
// otherwise have run beside it.
func TestDeclaredPathsUndeclaredActionRunsAlone(t *testing.T) {
	env := newParEnv()
	sc, _ := parFixture(t, env, 3)
	out, took := timedAct(sc, parPlan(
		declaring(0, pathsOf("web/src/**")),
		declaring(1, nil),
		declaring(2, pathsOf("docs/**")),
	))

	if len(out) != 3 {
		t.Fatalf("%d outcomes, want 3", len(out))
	}
	for i, o := range out {
		if !o.Result.Success {
			t.Errorf("outcome %d failed: %+v", i, o)
		}
		if o.CapabilityID != parCap(i) {
			t.Errorf("outcome %d is %s, want plan order", i, o.CapabilityID)
		}
	}
	mid := env.mustSpan(t, 1)
	for _, i := range []int{0, 2} {
		if overlaps(mid, env.mustSpan(t, i)) {
			t.Errorf("the undeclared action overlapped action %d", i)
		}
	}
	if limit := time.Duration(2.9 * float64(parSleep)); took < limit {
		t.Errorf("act step took %s, want at least %s: the undeclared action splits the others apart", took, limit)
	}
}

// An empty path names nothing, so the plan is refused whole, naming the
// action, as a bad depends_on is.
func TestDeclaredPathsDecideRefusesAnEmptyPath(t *testing.T) {
	sc := decideFixture(t, dependsOnBounds())
	p := plan{Confidence: 0.99, Actions: []plannedAction{
		{CapabilityID: "a"},
		{CapabilityID: "b", Paths: pathsOf("")},
	}}

	got, paused := stepDecide(context.Background(), sc, p, nil)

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
	if want := fmt.Sprintf("action %d", 1); !strings.Contains(rows[0].EscalationReason, want) {
		t.Errorf("the refusal's reason %q does not name %q", rows[0].EscalationReason, want)
	}
	if !sc.state.refused {
		t.Error("the run was not marked refused")
	}
}
