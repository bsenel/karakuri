package reconcile

import (
	"testing"

	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

// A pass that broke its bounds and still met its criteria stays blocked: finish
// writes neither the phase nor the status over the pause.
func TestFinishLeavesAPausedStreamsPhaseAndStatus(t *testing.T) {
	q := newQueue(t, true, Config{})
	q.waiting = queueLimit
	q.f.loops.violation = &environment.BoundsViolation{
		Reason: "main moved, outside the action's declared refs",
		Refs:   []string{"refs/heads/main"},
	}
	q.first()

	st := q.state()
	if !st.Paused || st.Phase != reconcile.PhasePaused {
		t.Errorf("paused = %v, phase = %q, want paused", st.Paused, st.Phase)
	}
	if got := q.f.objectiveStatus(t, q.obj.ID); got != objective.StatusBlocked {
		t.Errorf("objective status = %q, want %q", got, objective.StatusBlocked)
	}
}
