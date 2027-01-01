package reconcile

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// endingPassAllowanceSpent names a pass that did all its template's allowance
// admits while items still wait (EB-029). It is progress: no blocker, no failed
// attempt, nothing toward the breaker or the stall detector, and the next pass
// is due at once. The criterion stays not met.
const endingPassAllowanceSpent = "pass_allowance_spent"

// spentPassAllowance reports whether the pass outcome describes did all it may:
// the declared verifier's criterion is the only required one not met, and the
// pass's audit rows hold as many successful actions as the allowance admits and
// no unsuccessful one, so what waits is what it never reached. Audit rows that
// cannot be read prove nothing, and the pass counts as any other.
func (s *Service) spentPassAllowance(ctx context.Context, tmpl objective.Template, outcome reconcile.Outcome, final coreloop.State) bool {
	a := tmpl.PassAllowance
	if a == nil || a.Limit <= 0 || final.Status != objective.StatusFailed || final.Outcome == coreloop.RunErrored ||
		final.PlanRefusedReason != "" || final.BoundsViolation != nil || !onlyWaitingOn(a.Verifier, final.Criteria) {
		return false
	}
	since, before := outcome.StartedAt, outcome.EndedAt.Add(time.Nanosecond)
	events, err := s.store.ListToolEvents(ctx, storage.ToolEventFilter{
		ObjectiveID: string(outcome.ObjectiveID), CreatedAtSince: &since, CreatedAtBefore: &before,
	})
	if err != nil {
		slog.Warn("reconcile: reading what a pass did failed", "objective", outcome.ObjectiveID, "error", err)
		return false
	}
	done := 0
	for _, e := range events {
		if e.Kind != storage.ToolEventExecute && e.Kind != storage.ToolEventRefusal {
			continue
		}
		if !slices.Contains(a.Capabilities, capability.CapabilityID(e.Capability)) {
			continue
		}
		// An item the pass tried and left is not one it never reached.
		if !e.Success {
			return false
		}
		done++
	}
	return done >= a.Limit
}

// onlyWaitingOn reports whether verifier's criterion is not met and every other
// required criterion is met. An inconclusive one, a reading that failed, is
// neither.
func onlyWaitingOn(verifier capability.CapabilityID, criteria []objective.Criterion) bool {
	waiting := false
	for _, c := range criteria {
		switch {
		case c.Verifier == verifier:
			if c.State != objective.CriterionNotMet {
				return false
			}
			waiting = true
		case c.IsRequired() && c.State != objective.CriterionMet:
			return false
		}
	}
	return waiting
}
