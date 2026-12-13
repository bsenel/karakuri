package loop

// Phase 46 review: a loop that read third-party text and was paused at a
// checkpoint must still say so after a restart and an approval. ResumeStoredLoops
// rebuilds the loopState from the stored row; an approval of a checkpoint whose
// plan was recorded skips stepObserve, so nothing sets the mark again and the
// pass would be allowed to promote.

import (
	"context"
	"testing"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/event"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	featurecp "github.com/bsenel/karakuri/internal/feature/checkpoint"
)

func TestResumeKeepsReadThirdPartyAcrossRestartAtApprovedCheckpoint(t *testing.T) {
	before, _, obj := traceLoopFixture(t)
	before.tracer = nil
	planProcess(t, before, shownPlan)
	ctx := context.Background()

	run, err := before.Run(ctx, coreloop.Request{
		Objective: obj,
		Agent:     traceAgent(coreagent.AuthorityBounds{MaxAutonomousActions: 0}),
		MaxIter:   1,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	cpID := waitAtCheckpoint(t, before, run.LoopID)
	waitStoredPausedAt(t, before.store, run.LoopID, cpID)

	// The run read third-party text before it paused: the stored row says so.
	st, err := before.store.GetLoopState(ctx, run.LoopID)
	if err != nil {
		t.Fatalf("get loop state: %v", err)
	}
	st.ReadThirdParty = true
	if err := before.store.SaveLoopState(ctx, st); err != nil {
		t.Fatalf("save loop state: %v", err)
	}

	// Restart: a fresh service over the same store.
	hub := event.NewHub()
	cpSvc := featurecp.NewService(before.store, hub)
	next := &serviceImpl{
		store:  before.store,
		memSvc: before.memSvc,
		cpSvc:  cpSvc,
		hub:    hub,
		otel:   before.otel,
		states: map[string]*loopState{},
	}
	cpSvc.SetResumer(next)
	planProcess(t, next, replannedPlan)
	if err := next.ResumeStoredLoops(ctx); err != nil {
		t.Fatalf("ResumeStoredLoops: %v", err)
	}

	approve := corecheckpoint.Decision{Choice: corecheckpoint.ChoiceApprove, Approver: "user:ada"}
	if err := next.cpSvc.Resolve(ctx, cpID, approve); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	stored := waitStoredCompleted(t, next.store, run.LoopID)

	next.mu.RLock()
	state := next.states[run.LoopID]
	next.mu.RUnlock()
	if state == nil {
		t.Fatal("the restart did not register the loop")
	}
	state.mu.RLock()
	result := state.result
	state.mu.RUnlock()

	if !stored.ReadThirdParty {
		t.Error("stored loop state ReadThirdParty = false after a restart and an approval of a checkpoint whose plan was recorded, want true: ResumeStoredLoops dropped the mark")
	}
	if !result.ReadThirdParty {
		t.Error("Result.ReadThirdParty = false after a restart and an approval of a checkpoint whose plan was recorded, want true: ResumeStoredLoops dropped the mark")
	}
}
