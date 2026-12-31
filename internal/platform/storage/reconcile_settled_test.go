package storage_test

import (
	"context"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/reconcile"
)

// EB-013: an escalated pass's row is saved again when its loop ends, under the
// same ID, and carries the decision and the time it escalated.
func TestReconcileOutcomeSettledOverwritesItsOwnRow(t *testing.T) {
	s := newReconcileStore(t)
	ctx := context.Background()
	started := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	escalated := started.Add(5 * time.Minute)
	ended := started.Add(time.Hour)

	o := reconcile.Outcome{
		ID: "o-1", ObjectiveID: "obj", Trigger: reconcile.TriggerManual, LoopID: "loop-1",
		Escalated: true, CheckpointID: "cp-1", StartedAt: started, EndedAt: escalated,
	}
	save := func() reconcile.Outcome {
		t.Helper()
		if err := s.SaveReconcileOutcome(ctx, o); err != nil {
			t.Fatalf("save outcome: %v", err)
		}
		got, err := s.ListReconcileOutcomes(ctx, "obj", 10)
		if err != nil {
			t.Fatalf("list outcomes: %v", err)
		}
		if len(got) != 1 {
			t.Fatalf("%d rows, want 1", len(got))
		}
		return got[0]
	}

	if got := save(); got.Decision != "" || got.EscalatedAt != nil {
		t.Errorf("before settling: decision = %q escalated_at = %v, want both absent", got.Decision, got.EscalatedAt)
	}

	o.CriteriaMet, o.Converged, o.Decision = 1, true, "approve"
	o.EscalatedAt, o.EndedAt = &escalated, ended
	got := save()
	if got.Decision != "approve" || !got.Converged || got.CriteriaMet != 1 || !got.EndedAt.Equal(ended) {
		t.Errorf("settled row = %+v", got)
	}
	if got.EscalatedAt == nil || !got.EscalatedAt.Equal(escalated) {
		t.Errorf("escalated_at = %v, want %v", got.EscalatedAt, escalated)
	}
}
