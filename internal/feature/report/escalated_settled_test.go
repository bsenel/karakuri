package report

import (
	"context"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/reconcile"
)

// EB-013: an escalated pass whose row is later settled as converged is one
// reconcile, one escalation and one convergence, and no failure.
func TestDigestCountsASettledEscalatedPassOnce(t *testing.T) {
	svc, store, clock := newService(t)
	seedTwin(t, store, "twin-1", "CTO twin")
	obj := seedStanding(t, store, "twin-1", "obj-1", "keep the build green")

	since := clock.Add(-24 * time.Hour)
	escalated := since.Add(time.Hour + 5*time.Minute)
	o := reconcile.Outcome{
		ID: "r1", ObjectiveID: obj.ID, LoopID: "loop-1", Trigger: reconcile.TriggerSchedule,
		Escalated: true, CheckpointID: "cp-1",
		StartedAt: since.Add(time.Hour), EndedAt: escalated,
	}
	mustOutcome(t, store, o)
	o.CriteriaMet, o.Converged, o.Decision = 1, true, "approve"
	o.EscalatedAt, o.EndedAt = &escalated, since.Add(2*time.Hour)
	mustOutcome(t, store, o)

	d, err := svc.Assemble(context.Background(), "twin-1", since, *clock)
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if len(d.Objectives) != 1 {
		t.Fatalf("got %d objectives, want 1", len(d.Objectives))
	}
	got := d.Objectives[0]
	if got.Reconciles != 1 || got.Escalations != 1 || got.Converged != 1 || got.Failures != 0 {
		t.Errorf("reconciles = %d escalations = %d converged = %d failures = %d, want 1/1/1/0",
			got.Reconciles, got.Escalations, got.Converged, got.Failures)
	}
}
