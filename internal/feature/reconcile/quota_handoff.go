package reconcile

import (
	"context"

	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

// passesBefore reads the stream's latest outcomes, both lists newest first:
// held is the passes the provider's quota held since its last other pass, and
// before is the outcomes that were not held. It reads the latest 5, and further
// only as far as held outcomes go.
func (s *Service) passesBefore(ctx context.Context, id objective.ObjectiveID) (held, before []reconcile.Outcome, err error) {
	for limit := 5; ; limit *= 2 {
		outcomes, err := s.store.ListReconcileOutcomes(ctx, id, limit)
		if err != nil {
			return nil, nil, err
		}
		held, before = nil, nil
		for _, o := range outcomes {
			switch {
			case o.Deferred != reconcile.DeferredQuotaReserved && o.Deferred != reconcile.DeferredQuotaWindowFull:
				before = append(before, o)
			// One that shares its start with the last other pass is ordered
			// by nothing, so it counts as after it.
			case len(before) == 0 || !o.StartedAt.Before(before[0].StartedAt):
				held = append(held, o)
			}
		}
		if len(outcomes) == limit && (len(before) == 0 || !outcomes[limit-1].StartedAt.Before(before[0].StartedAt)) {
			continue
		}
		return held, before, nil
	}
}

// heldBrief is what the pass after held ones is told (Phase 53 step 6): what
// had been due and since when from the first held pass, and why and until when
// from the last. Nil where the quota held nothing since the last other pass.
func (s *Service) heldBrief(ctx context.Context, obj objective.Objective) *coreloop.Held {
	held, _, err := s.passesBefore(ctx, obj.ID)
	if err != nil || len(held) == 0 {
		return nil
	}
	first, last := held[len(held)-1], held[0]
	return &coreloop.Held{
		Reason:  last.Deferred,
		Trigger: string(first.Trigger),
		Drift:   first.Drift.Changed,
		Since:   first.StartedAt,
		Until:   last.DeferredUntil,
	}
}
