package loop

// Phase 53 step 6: the quota trade-off checkpoint asks about the deployment,
// not about a plan, so a new plan for the objective it hangs on leaves it open.

import (
	"context"
	"testing"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	featurecp "github.com/bsenel/karakuri/internal/feature/checkpoint"
)

func TestAPlanCheckpointDoesNotSupersedeTheQuotaCheckpoint(t *testing.T) {
	ctx := context.Background()
	svc, _, obj := traceLoopFixture(t)
	svc.tracer = nil
	planProcess(t, svc, shownPlan)

	open := func(reason string) corecheckpoint.Checkpoint {
		t.Helper()
		cp, err := svc.cpSvc.Create(ctx, obj.ID, obj.TwinID, reason, reason,
			[]string{"approve", "modify", "reject"}, featurecp.CreateOptions{})
		if err != nil {
			t.Fatalf("create %s checkpoint: %v", reason, err)
		}
		return cp
	}
	quota := open("quota_tradeoff")
	// An older plan's, which shows the new plan does supersede in this scope.
	stale := open("older_plan")

	run, err := svc.Run(ctx, coreloop.Request{
		Objective: obj,
		Agent:     traceAgent(coreagent.AuthorityBounds{MaxAutonomousActions: 0}),
		MaxIter:   1,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	waitStoredPausedAt(t, svc.store, run.LoopID, waitAtCheckpoint(t, svc, run.LoopID))

	for _, tc := range []struct {
		cp   corecheckpoint.Checkpoint
		want corecheckpoint.Status
	}{
		{stale, corecheckpoint.StatusSuperseded},
		{quota, corecheckpoint.StatusPending},
	} {
		got, err := svc.store.GetCheckpoint(ctx, tc.cp.ID)
		if err != nil {
			t.Fatalf("get %s checkpoint: %v", tc.cp.Reason, err)
		}
		if got.Status != tc.want {
			t.Errorf("%s checkpoint status = %q after the plan checkpoint, want %q", tc.cp.Reason, got.Status, tc.want)
		}
	}
}
