package reconcile

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

// quotaRule is the reserve rule: the configured one, or what the owner decided
// at a quota checkpoint for the windows that checkpoint covers (Phase 53 step 6).
type quotaRule struct {
	// checkpointID names the decision, empty while the configured rule applies.
	checkpointID string
	// reserve is the priority below which a stream is held; 0 holds none.
	reserve int
	// order is the streams that run first and that the reserve does not hold.
	order []string
	// until is the reset the decision was made for.
	until time.Time
	// configured is the reserve where the decision does not apply.
	configured int
}

// holds says whether the reserve holds the stream.
func (r quotaRule) holds(obj objective.Objective) bool {
	return r.reserve > 0 && obj.Priority < r.reserve && !slices.Contains(r.order, string(obj.ID))
}

// at is the rule for a window that resets at reset.
func (r quotaRule) at(reset time.Time) quotaRule {
	if r.checkpointID == "" || reaches(r.until, reset) {
		return r
	}
	return quotaRule{reserve: r.configured, configured: r.configured}
}

// quotaRuleInForce reads the decisions from the store, so that a restart keeps
// them. Of several that reject or modify, the one for the latest reset is in
// force: it covers every window the others do. A store that cannot be read
// leaves the configured rule.
func (s *Service) quotaRuleInForce(ctx context.Context, now time.Time) quotaRule {
	configured := s.cfg.QuotaReservePriority
	rule := quotaRule{reserve: configured, configured: configured}
	if configured <= 0 || s.quotaReader == nil {
		return rule
	}
	cps, err := s.knownQuotaCheckpoints(ctx, now)
	if err != nil {
		slog.Warn("could not read the quota decision; keeping the configured reserve", "error", err)
		return rule
	}
	for _, cp := range cps {
		if cp.Status != corecheckpoint.StatusResolved || cp.Decision == nil ||
			!cp.ExpiresAt.After(now) || !cp.ExpiresAt.After(rule.until) {
			continue
		}
		decided := quotaRule{checkpointID: cp.ID, reserve: configured, until: *cp.ExpiresAt, configured: configured}
		switch d := cp.Decision; {
		case d.Choice == corecheckpoint.ChoiceReject:
			decided.reserve = 0
		case d.Choice == corecheckpoint.ChoiceModify && d.Modifications != nil:
			decided.order = d.Modifications.QuotaOrder
			if p := d.Modifications.QuotaReservePriority; p != nil {
				decided.reserve = *p
			}
		default:
			continue
		}
		rule = decided
	}
	return rule
}

// wakeReleased makes due now, once for each decision, the streams the reserve
// stored as due at a reset and the decision no longer holds. A stream that
// could not be woken is tried again on the next tick.
func (s *Service) wakeReleased(ctx context.Context, now time.Time, rule quotaRule) {
	if rule.checkpointID == "" {
		return
	}
	s.mu.Lock()
	done := s.quotaWoken == rule.checkpointID
	s.mu.Unlock()
	if done {
		return
	}
	ids, err := s.store.ListReconcileStateIDs(ctx)
	if err != nil {
		slog.Warn("could not list the streams the quota decision releases", "error", err)
		return
	}
	failed := false
	for _, id := range ids {
		if err := s.wakeIfReleased(ctx, id, now, rule); err != nil {
			slog.Warn("could not wake a released stream", "objective", string(id), "error", err)
			failed = true
		}
	}
	if failed {
		return
	}
	s.mu.Lock()
	s.quotaWoken = rule.checkpointID
	s.mu.Unlock()
}

// wakeIfReleased makes one stream due now if its latest pass was held by the
// reserve until a time still ahead that the decision covers, it is not paused,
// and rule does not hold it.
func (s *Service) wakeIfReleased(ctx context.Context, id objective.ObjectiveID, now time.Time, rule quotaRule) error {
	latest, err := s.store.ListReconcileOutcomes(ctx, id, 1)
	if err != nil {
		return fmt.Errorf("latest outcome: %w", err)
	}
	if len(latest) == 0 || latest[0].Deferred != reconcile.DeferredQuotaReserved || !latest[0].DeferredUntil.After(now) {
		return nil
	}
	obj, err := s.store.GetObjective(ctx, id)
	if err != nil {
		return fmt.Errorf("objective: %w", err)
	}
	if !reaches(rule.until, latest[0].DeferredUntil) || rule.holds(obj) {
		return nil
	}
	st, err := s.store.GetReconcileState(ctx, id)
	if errors.Is(err, coreerrors.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("state: %w", err)
	}
	if st.Paused {
		return nil
	}
	// The update is conditional, so a pause or another holder's lease that
	// landed meanwhile is kept.
	stored, err := s.store.PostponeReconcileState(ctx, id, s.holder, now, now, true)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	if !stored {
		return errors.New("paused or leased elsewhere")
	}
	// The quota did not come back for it, so no quota_returned is due.
	s.dropHeld(id)
	return nil
}
