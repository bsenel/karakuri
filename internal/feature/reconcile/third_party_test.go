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
func approvedConvergedPass(t *testing.T, f *fixture, obj objective.Objective, level objective.AutonomyLevel, readThirdParty bool) {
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
	st.Autonomy = level
	st.CleanRuns = 1 // one more clean run would earn the rung
	if err := f.store.SaveReconcileState(ctx, st); err != nil {
		t.Fatalf("save state: %v", err)
	}
}

func declareClimber(t *testing.T, f *fixture) objective.Objective {
	t.Helper()
	f.use(t, map[string]string{"git": "aaa"})
	return f.declare(t, objective.Objective{
		Cadence: &objective.Cadence{Every: "1h"},
		Autonomy: &objective.Autonomy{
			Level:        objective.AutonomyPropose,
			Ceiling:      objective.AutonomyActWithNotice,
			PromoteAfter: 2,
		},
	})
}

// One approval after the run read third-party text buys the approved action,
// and nothing else: the pass is not a clean run, so it counts toward no rung.
func TestApprovedPassAfterThirdPartyTextDoesNotCountAsClean(t *testing.T) {
	f := newFixture(t, Config{})
	obj := declareClimber(t, f)
	approvedConvergedPass(t, f, obj, objective.AutonomyPropose, true)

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
	approvedConvergedPass(t, f, obj, objective.AutonomyPropose, false)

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
