package loop

// EB-013: the supervisor reads what a person decided through the checkpoint ID
// on the finished loop's row.

import (
	"context"
	"testing"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
)

// answeredLoop runs a loop to its checkpoint, answers it with choice and waits
// for the finished row.
func answeredLoop(t *testing.T, choice string) (*serviceImpl, string, string) {
	t.Helper()
	svc, req := stopFixture(t, newStopEnv(false), coreagent.AuthorityBounds{MaxAutonomousActions: 0})
	req.MaxIter = 1
	ctx := context.Background()
	run, err := svc.Run(ctx, req)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	cpID := waitAtCheckpoint(t, svc, run.LoopID)
	d := corecheckpoint.Decision{Choice: choice, Approver: stopPrincipal}
	if _, err := svc.Resume(ctx, run.LoopID, d); err != nil {
		t.Fatalf("resume: %v", err)
	}
	waitStoredCompleted(t, svc.store, run.LoopID)
	return svc, run.LoopID, cpID
}

func TestAFinishedLoopKeepsItsCheckpoint(t *testing.T) {
	for _, choice := range []string{"approve", "reject"} {
		t.Run(choice, func(t *testing.T) {
			svc, loopID, cpID := answeredLoop(t, choice)
			st := storedLoop(t, svc.store, loopID)
			if st.CheckpointID != cpID {
				t.Errorf("finished row holds checkpoint %q, want %q", st.CheckpointID, cpID)
			}
			if st.Paused {
				t.Error("finished row reads as still waiting")
			}
		})
	}
}

func TestAFinishedLoopRefusesASecondCheckpointDecision(t *testing.T) {
	svc, loopID, cpID := answeredLoop(t, "approve")
	ctx := context.Background()

	d := corecheckpoint.Decision{Choice: "reject", Approver: stopPrincipal}
	if _, err := svc.Resume(ctx, loopID, d); err == nil {
		t.Error("a finished loop accepted a second decision")
	}
	if delivered, err := svc.ResumeCheckpoint(ctx, cpID, d); err != nil || delivered {
		t.Errorf("ResumeCheckpoint = %v, %v; want nothing delivered", delivered, err)
	}
	cp, err := svc.store.GetCheckpoint(ctx, cpID)
	if err != nil {
		t.Fatalf("get checkpoint: %v", err)
	}
	if cp.Decision == nil || cp.Decision.Choice != "approve" {
		t.Errorf("decision = %+v, want the first one, approve", cp.Decision)
	}
}
