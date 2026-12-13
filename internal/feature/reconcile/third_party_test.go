package reconcile

import (
	"context"
	"testing"
	"time"

	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/event"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	featurecp "github.com/bsenel/karakuri/internal/feature/checkpoint"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// approvedConvergedPass leaves the store as a human finds it after answering a
// checkpoint with "approve": the loop ran on to convergence and the
// supervisor is about to read its row. readThirdParty is what the loop's state
// says about the text the run read (Phase 46, ADR 021: carried from the
// payload's Trust, never inferred here).
func approvedConvergedPass(t *testing.T, f *fixture, obj objective.Objective, readThirdParty bool) {
	t.Helper()
	approvedConvergedPassAt(t, f, obj, objective.AutonomyPropose, 1, readThirdParty)
}

// approvedConvergedPassAt is the same pass with the objective standing on
// rung `from` with `cleanRuns` already counted.
func approvedConvergedPassAt(t *testing.T, f *fixture, obj objective.Objective, from objective.AutonomyLevel, cleanRuns int, readThirdParty bool) {
	t.Helper()
	ctx := context.Background()
	cp, err := featurecp.NewService(f.store, event.NewHub()).Create(
		ctx, obj.ID, obj.TwinID, "authority_exceeded", "wants to merge the pull request",
		[]string{"approve", "reject"}, featurecp.CreateOptions{})
	if err != nil {
		t.Fatalf("create checkpoint: %v", err)
	}
	if err := f.store.ResolveCheckpoint(ctx, cp.ID, corecheckpoint.Decision{Choice: "approve"}); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if err := f.store.SaveLoopState(ctx, coreloop.State{
		LoopID: "loop-x", ObjectiveID: obj.ID, Completed: true,
		Status: objective.StatusCompleted, CriteriaMet: 1.0, CheckpointID: cp.ID,
		ReadThirdParty: readThirdParty,
	}); err != nil {
		t.Fatalf("save loop state: %v", err)
	}
	st := f.state(t, obj.ID)
	st.ActiveLoopID = "loop-x"
	st.Autonomy = from
	st.CleanRuns = cleanRuns // one more clean run would earn the rung
	if err := f.store.SaveReconcileState(ctx, st); err != nil {
		t.Fatalf("save state: %v", err)
	}
}

func declareClimber(t *testing.T, f *fixture) objective.Objective {
	t.Helper()
	return declareClimberFrom(t, f, objective.AutonomyPropose, objective.AutonomyActWithNotice)
}

func declareClimberFrom(t *testing.T, f *fixture, level, ceiling objective.AutonomyLevel) objective.Objective {
	t.Helper()
	f.use(t, map[string]string{"git": "aaa"})
	return f.declare(t, objective.Objective{
		Cadence: &objective.Cadence{Every: "1h"},
		Autonomy: &objective.Autonomy{
			Level:        level,
			Ceiling:      ceiling,
			PromoteAfter: 2,
		},
	})
}

// One approval after the run read third-party text buys the approved action,
// and nothing else: the pass is not a clean run, so it counts toward no rung.
func TestApprovedPassAfterThirdPartyTextDoesNotCountAsClean(t *testing.T) {
	f := newFixture(t, Config{})
	obj := declareClimber(t, f)
	approvedConvergedPass(t, f, obj, true)

	f.clock = f.clock.Add(time.Hour)
	f.pass(t, obj.ID, "")

	st := f.state(t, obj.ID)
	if st.CleanRuns != 1 {
		t.Errorf("clean_runs = %d after a pass that read third-party text, want 1 (unchanged)", st.CleanRuns)
	}
	if st.Autonomy != objective.AutonomyPropose {
		t.Errorf("autonomy = %q, want propose: an approval after third-party text must not earn a rung", st.Autonomy)
	}
	promotions, err := f.store.ListToolEvents(context.Background(), storage.ToolEventFilter{
		ObjectiveID: string(obj.ID),
		Kind:        storage.ToolEventPromotion,
	})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if len(promotions) != 0 {
		t.Errorf("%d promotion rows written for a pass that read third-party text, want 0", len(promotions))
	}
}

// Control: the same pass with no third-party text counts and promotes as it
// does today, so the test above fails for the mark and not for the setup.
func TestApprovedPassWithoutThirdPartyTextPromotes(t *testing.T) {
	f := newFixture(t, Config{})
	obj := declareClimber(t, f)
	approvedConvergedPass(t, f, obj, false)

	f.clock = f.clock.Add(time.Hour)
	f.pass(t, obj.ID, "")

	st := f.state(t, obj.ID)
	if st.Autonomy != objective.AutonomyActWithNotice {
		t.Errorf("autonomy = %q, want act_with_notice after the second clean run with PromoteAfter 2", st.Autonomy)
	}
	promotions, err := f.store.ListToolEvents(context.Background(), storage.ToolEventFilter{
		ObjectiveID: string(obj.ID),
		Kind:        storage.ToolEventPromotion,
	})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if len(promotions) == 0 {
		t.Error("the promotion left no audit trail")
	}
}

// One case per rung a pass can climb from: a marked pass never promotes, and
// its unmarked twin promotes to the next rung as today (Phase 46 step 4).
func TestThirdPartyTextNeverPromotesFromAnyRung(t *testing.T) {
	rungs := []struct{ from, next objective.AutonomyLevel }{
		{objective.AutonomySense, objective.AutonomyPropose},
		{objective.AutonomyPropose, objective.AutonomyActWithNotice},
		{objective.AutonomyActWithNotice, objective.AutonomyAct},
	}
	count := func(t *testing.T, f *fixture, id string, kind string) int {
		t.Helper()
		rows, err := f.store.ListToolEvents(context.Background(), storage.ToolEventFilter{
			ObjectiveID: id, Kind: kind,
		})
		if err != nil {
			t.Fatalf("list %s: %v", kind, err)
		}
		return len(rows)
	}
	for _, r := range rungs {
		t.Run(string(r.from)+"_marked", func(t *testing.T) {
			f := newFixture(t, Config{})
			obj := declareClimberFrom(t, f, r.from, objective.AutonomyAct)
			approvedConvergedPassAt(t, f, obj, r.from, 1, true)
			f.clock = f.clock.Add(time.Hour)
			f.pass(t, obj.ID, "")

			st := f.state(t, obj.ID)
			if st.Autonomy != r.from {
				t.Errorf("autonomy = %q, want %q unchanged", st.Autonomy, r.from)
			}
			if st.CleanRuns != 1 {
				t.Errorf("clean_runs = %d, want 1 unchanged", st.CleanRuns)
			}
			if n := count(t, f, string(obj.ID), storage.ToolEventPromotion); n != 0 {
				t.Errorf("%d promotion rows, want 0", n)
			}
			if n := count(t, f, string(obj.ID), storage.ToolEventCleanRunWithheld); n != 1 {
				t.Errorf("%d withheld rows, want 1", n)
			}
		})
		t.Run(string(r.from)+"_unmarked", func(t *testing.T) {
			f := newFixture(t, Config{})
			obj := declareClimberFrom(t, f, r.from, objective.AutonomyAct)
			approvedConvergedPassAt(t, f, obj, r.from, 1, false)
			f.clock = f.clock.Add(time.Hour)
			f.pass(t, obj.ID, "")

			st := f.state(t, obj.ID)
			if st.Autonomy != r.next {
				t.Errorf("autonomy = %q, want %q", st.Autonomy, r.next)
			}
			if n := count(t, f, string(obj.ID), storage.ToolEventPromotion); n != 1 {
				t.Errorf("%d promotion rows, want 1", n)
			}
			if n := count(t, f, string(obj.ID), storage.ToolEventCleanRunWithheld); n != 0 {
				t.Errorf("%d withheld rows, want 0", n)
			}
		})
	}
}
