package reconcile

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

// shortWindow is the longest window the short window rule looks at.
const shortWindow = 24 * time.Hour

// quotaHeld is why the provider's quota holds a pass, and the window that does.
type quotaHeld struct {
	reason    string
	window    providerquota.Window
	threshold any
}

// audit is the payload of the deferral's audit row (Phase 53 step 4).
func (h quotaHeld) audit(priority int) map[string]any {
	row := map[string]any{
		"reason":     h.reason,
		"window":     h.window.Name,
		"used_share": *h.window.UsedShare,
		"priority":   priority,
		"threshold":  h.threshold,
		"resets_at":  h.window.ResetsAt.UTC().Format(time.RFC3339Nano),
	}
	if projected, ok := providerquota.ProjectedShare(h.window); ok {
		row["projected_share"] = projected
	}
	return row
}

// quotaDeferral says whether the provider's quota holds this stream's pass
// (Phase 53 step 4). A short window above the declared share holds every
// stream. Otherwise a stream is held by a window projected to run out, if the
// reserve rule for that window holds it. Of several windows the one that resets last is the one
// waited for. A quota that cannot be read holds nobody.
func (s *Service) quotaDeferral(ctx context.Context, obj objective.Objective, now time.Time) (quotaHeld, bool) {
	maxShare := s.cfg.QuotaShortWindowMaxShare
	rule := s.quotaRuleInForce(ctx, now)
	if s.quotaReader == nil || (maxShare <= 0 && s.cfg.QuotaReservePriority <= 0) {
		return quotaHeld{}, false
	}
	windows, err := s.quotaReader.Windows(ctx)
	if err != nil {
		if !errors.Is(err, providerquota.ErrUnsupported) {
			slog.Warn("could not read the provider quota; holding nobody this pass",
				"objective", string(obj.ID), "error", err)
		}
		return quotaHeld{}, false
	}

	var full, projected quotaHeld
	for _, w := range windows {
		if w.UsedShare == nil || w.ResetsAt == nil || !w.ResetsAt.After(now) {
			continue
		}
		if maxShare > 0 && w.StartsAt != nil && w.ResetsAt.Sub(*w.StartsAt) <= shortWindow && *w.UsedShare > maxShare {
			if full.reason == "" || w.ResetsAt.After(*full.window.ResetsAt) {
				full = quotaHeld{reconcile.DeferredQuotaWindowFull, w, maxShare}
			}
		}
		applied := rule.at(*w.ResetsAt)
		if share, ok := providerquota.ProjectedShare(w); ok && s.runsOut(share) && applied.holds(obj) {
			if projected.reason == "" || w.ResetsAt.After(*projected.window.ResetsAt) {
				projected = quotaHeld{reconcile.DeferredQuotaReserved, w, applied.reserve}
			}
		}
	}
	if full.reason != "" {
		return full, true
	}
	return projected, projected.reason != ""
}
