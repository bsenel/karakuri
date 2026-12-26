package loop

// Phase 53 step 6: POST /loops/{id}/resume delivers before it records, so the
// quota fields a plan's checkpoint does not take are refused before delivery.

import (
	"context"
	"errors"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
)

func TestResumeRefusesQuotaFieldsOnAPlanCheckpoint(t *testing.T) {
	env := newStopEnv(false)
	svc, req := stopFixture(t, env, coreagent.AuthorityBounds{MaxAutonomousActions: 0})
	ctx := context.Background()
	run, err := svc.Run(ctx, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	waitAtCheckpoint(t, svc, run.LoopID)
	t.Cleanup(func() { _, _ = svc.Stop(context.Background(), run.LoopID, stopPrincipal, "test cleanup") })

	reserve := 20
	_, err = svc.Resume(ctx, run.LoopID, corecheckpoint.Decision{
		Choice: corecheckpoint.ChoiceModify, Approver: stopPrincipal,
		Modifications: &corecheckpoint.Modifications{QuotaReservePriority: &reserve},
	})

	if !errors.Is(err, coreerrors.ErrInvalidInput) {
		t.Fatalf("Resume = %v, want an ErrInvalidInput refusal", err)
	}
	time.Sleep(stopSettle)
	if n := env.startCount(); n != 0 {
		t.Errorf("a refused decision let the plan run: %d action(s) started", n)
	}
	waitAtCheckpoint(t, svc, run.LoopID)
}
