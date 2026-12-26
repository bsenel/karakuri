package reconcile

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	featurecp "github.com/bsenel/karakuri/internal/feature/checkpoint"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

const (
	// quotaResetTolerance is how far a provider's reported reset may move
	// between reads and still count as the same reset.
	quotaResetTolerance = time.Minute
	// quotaLookback bounds the search for answered checkpoints. One whose
	// reset is still ahead was answered within one window of now, and no
	// window is taken to be longer than a month.
	quotaLookback = 32 * 24 * time.Hour
)

// reaches says whether a checkpoint that expires at until covers reset.
func reaches(until, reset time.Time) bool {
	return !until.Add(quotaResetTolerance).Before(reset)
}

// asksAbout says whether one of the checkpoints already asks about reset.
func asksAbout(cps []corecheckpoint.Checkpoint, reset time.Time) bool {
	return slices.ContainsFunc(cps, func(cp corecheckpoint.Checkpoint) bool {
		return reaches(*cp.ExpiresAt, reset)
	})
}

// quotaAsk is the window the owner is asked about, and why.
type quotaAsk struct {
	window providerquota.Window
	why    string
}

// askAboutQuota raises a quota_tradeoff checkpoint of the deployment, one for
// each reset (Phase 53 step 6), when this pass's quota_reserved hold would last longer
// than the bound, or the streams at or above the reserve priority are projected
// to run out before a reset. The pass does not wait for the answer, and the
// hold stands without one.
func (s *Service) askAboutQuota(ctx context.Context, obj objective.Objective, held quotaHeld, now time.Time) {
	after := s.cfg.QuotaCheckpointAfter
	if after <= 0 || s.cfg.QuotaReservePriority <= 0 || s.quotaReader == nil {
		return
	}
	long := held.reason == reconcile.DeferredQuotaReserved && held.window.ResetsAt.Sub(now) > after
	var running []providerquota.Window
	if !long {
		// quotaDeferral has already logged a quota that cannot be read.
		windows, err := s.quotaReader.Windows(ctx)
		if err != nil {
			return
		}
		// The priority streams cannot run out where all streams together
		// do not.
		for _, w := range windows {
			if share, ok := providerquota.ProjectedShare(w); ok && s.runsOut(share) && w.ResetsAt.After(now) {
				running = append(running, w)
			}
		}
		if len(running) == 0 {
			return
		}
	}

	// The latest reset this pass could ask about.
	var horizon time.Time
	if long {
		horizon = *held.window.ResetsAt
	}
	for _, w := range running {
		if w.ResetsAt.After(horizon) {
			horizon = *w.ResetsAt
		}
	}

	// Passes run at the same time: one of them looks and creates at a time.
	s.quotaAskMu.Lock()
	defer s.quotaAskMu.Unlock()

	warn := func(msg string, err error) {
		slog.Warn(msg, "objective", string(obj.ID), "error", err)
	}
	// The remembered rows first; the store is searched, for one another
	// replica raised, only if none of them asks.
	earlier, err := s.knownQuotaCheckpoints(ctx, now)
	if err == nil && !asksAbout(earlier, horizon) {
		earlier, err = s.searchQuotaCheckpoints(ctx, now)
	}
	if err != nil {
		warn("could not look for an earlier quota checkpoint; raising none", err)
		return
	}
	if asksAbout(earlier, horizon) {
		return
	}
	streams, err := s.standingObjectives(ctx)
	if err != nil {
		warn("could not read the streams; raising no quota checkpoint", err)
		return
	}
	ask := quotaAsk{window: held.window, why: fmt.Sprintf("The hold would last longer than %s.", after)}
	if !long {
		if ask, err = s.priorityRunOut(ctx, streams, running); err != nil {
			warn("could not count the passes; raising no quota checkpoint", err)
			return
		}
		if ask.why == "" {
			return
		}
	}
	if asksAbout(earlier, *ask.window.ResetsAt) {
		return
	}
	cp, err := s.cpSvc.Create(ctx, obj.ID, obj.TwinID, corecheckpoint.ReasonQuotaTradeoff,
		s.quotaSummary(obj, ask, streams),
		[]string{corecheckpoint.ChoiceApprove, corecheckpoint.ChoiceModify, corecheckpoint.ChoiceReject},
		featurecp.CreateOptions{ExpiresAt: ask.window.ResetsAt},
	)
	if err != nil {
		warn("could not raise the quota checkpoint", err)
		return
	}
	s.rememberQuotaCheckpoint(cp.ID)
	// None of the earlier ones reaches this reset, so a pending one asks
	// about a shorter window: one question stays open.
	for _, old := range earlier {
		if old.Status != corecheckpoint.StatusPending {
			continue
		}
		if err := s.cpSvc.Supersede(ctx, old.ID, cp.ID); err != nil {
			warn("could not close the shorter quota checkpoint", err)
		}
	}
}

// runsOut says whether a projected share counts as running out.
func (s *Service) runsOut(share float64) bool {
	return share >= 1-s.cfg.QuotaProjectionMargin
}

// searchQuotaCheckpoints reads from the store the quota checkpoints, answered
// or not, whose reset is still ahead, and remembers them. It reads the store so
// a restart does not ask again and keeps the answers.
func (s *Service) searchQuotaCheckpoints(ctx context.Context, now time.Time) ([]corecheckpoint.Checkpoint, error) {
	pending, err := s.store.ListPendingCheckpoints(ctx, "")
	if err != nil {
		return nil, err
	}
	resolved, err := s.store.ListResolvedCheckpoints(ctx,
		storage.ResolvedCheckpointFilter{Since: now.Add(-quotaLookback)})
	if err != nil {
		return nil, err
	}
	var ahead []corecheckpoint.Checkpoint
	for _, cp := range append(pending, resolved...) {
		if quotaAhead(cp, now) {
			ahead = append(ahead, cp)
			s.rememberQuotaCheckpoint(cp.ID)
		}
	}
	s.mu.Lock()
	s.quotaLooked = true
	s.mu.Unlock()
	return ahead, nil
}

// knownQuotaCheckpoints reads the rows of the remembered checkpoints, after one
// search of the store since the start. It forgets those whose reset has passed.
func (s *Service) knownQuotaCheckpoints(ctx context.Context, now time.Time) ([]corecheckpoint.Checkpoint, error) {
	s.mu.Lock()
	ids, looked := slices.Clone(s.quotaCheckpoints), s.quotaLooked
	s.mu.Unlock()
	if !looked {
		return s.searchQuotaCheckpoints(ctx, now)
	}
	var ahead []corecheckpoint.Checkpoint
	for _, id := range ids {
		cp, err := s.store.GetCheckpoint(ctx, id)
		if err != nil {
			return nil, err
		}
		if quotaAhead(cp, now) {
			ahead = append(ahead, cp)
			continue
		}
		s.mu.Lock()
		s.quotaCheckpoints = slices.DeleteFunc(s.quotaCheckpoints, func(known string) bool { return known == id })
		s.mu.Unlock()
	}
	return ahead, nil
}

// quotaAhead says whether cp is a quota checkpoint, pending or resolved, whose
// reset has not passed.
func quotaAhead(cp corecheckpoint.Checkpoint, now time.Time) bool {
	return cp.Reason == corecheckpoint.ReasonQuotaTradeoff &&
		(cp.Status == corecheckpoint.StatusPending || cp.Status == corecheckpoint.StatusResolved) &&
		cp.ExpiresAt != nil && cp.ExpiresAt.Add(quotaResetTolerance).After(now)
}

// rememberQuotaCheckpoint records a checkpoint found or raised.
func (s *Service) rememberQuotaCheckpoint(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Contains(s.quotaCheckpoints, id) {
		s.quotaCheckpoints = append(s.quotaCheckpoints, id)
	}
}

// standingObjectives is every objective under the control loop.
func (s *Service) standingObjectives(ctx context.Context) ([]objective.Objective, error) {
	ids, err := s.store.ListReconcileStateIDs(ctx)
	if err != nil {
		return nil, err
	}
	slices.Sort(ids)
	streams := make([]objective.Objective, 0, len(ids))
	for _, id := range ids {
		obj, err := s.store.GetObjective(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("objective %s: %w", id, err)
		}
		streams = append(streams, obj)
	}
	return streams, nil
}

// priorityRunOut estimates, for each window, whether the streams at or above
// the reserve priority run out on their own: the used share, plus the burn so
// far times their share of the window's loop-running passes, over the time left.
// Of several it takes the one that resets last. An empty answer is none, which
// includes a window with no pass to count.
func (s *Service) priorityRunOut(
	ctx context.Context, streams []objective.Objective, windows []providerquota.Window,
) (quotaAsk, error) {
	var ask quotaAsk
	for _, w := range windows {
		first, all := 0, 0
		for _, stream := range streams {
			n, err := s.loopPasses(ctx, stream.ID, *w.StartsAt)
			if err != nil {
				return quotaAsk{}, err
			}
			all += n
			if stream.Priority >= s.cfg.QuotaReservePriority {
				first += n
			}
		}
		if all == 0 {
			continue
		}
		projected, _ := providerquota.ProjectedShare(w)
		estimate := *w.UsedShare + (projected-*w.UsedShare)*float64(first)/float64(all)
		if !s.runsOut(estimate) || (ask.why != "" && !w.ResetsAt.After(*ask.window.ResetsAt)) {
			continue
		}
		ask = quotaAsk{window: w, why: fmt.Sprintf(
			"The streams at or above priority %d alone are estimated to reach %.0f%% by the reset, "+
				"from their %d of %d loop-running passes in this window.",
			s.cfg.QuotaReservePriority, math.Round(estimate*100), first, all)}
	}
	return ask, nil
}

// loopPasses counts a stream's passes since start that ran a loop.
func (s *Service) loopPasses(ctx context.Context, id objective.ObjectiveID, start time.Time) (int, error) {
	// The history is newest first and has no time filter, so ask for more
	// until it reaches back past the start.
	for limit := 256; ; limit *= 2 {
		outcomes, err := s.store.ListReconcileOutcomes(ctx, id, limit)
		if err != nil {
			return 0, err
		}
		if len(outcomes) == limit && !outcomes[limit-1].StartedAt.Before(start) {
			continue
		}
		n := 0
		for _, o := range outcomes {
			if o.LoopID != "" && !o.StartedAt.Before(start) {
				n++
			}
		}
		return n, nil
	}
}

// quotaSummary is the question put to the owner. Streams of another twin are
// counted, not named: the checkpoint is read by whoever may see obj.
func (s *Service) quotaSummary(obj objective.Objective, ask quotaAsk, streams []objective.Objective) string {
	var named []string
	others := 0
	for _, stream := range streams {
		switch {
		case stream.Priority >= s.cfg.QuotaReservePriority:
		case stream.TwinID == obj.TwinID:
			named = append(named, string(stream.ID))
		default:
			others++
		}
	}
	below := strings.Join(named, ", ")
	if below == "" {
		below = "none of this twin's"
	}
	if others > 0 {
		below += fmt.Sprintf(" (and %d of other twins)", others)
	}
	w := ask.window
	projected := ""
	if share, ok := providerquota.ProjectedShare(w); ok {
		projected = fmt.Sprintf(", projected %.0f%% at its reset", math.Round(share*100))
	}
	return fmt.Sprintf("Quota window %s is %.0f%% used%s. %s "+
		"Streams below priority %d: %s. By default they are held until %s; no answer is needed for that. "+
		"Approve keeps the hold. "+
		"Modify sets another reserve priority or an order of streams until the reset. "+
		"Reject releases the held streams until the reset.",
		w.Name, math.Round(*w.UsedShare*100), projected, ask.why,
		s.cfg.QuotaReservePriority, below, w.ResetsAt.UTC().Format(time.RFC3339))
}
