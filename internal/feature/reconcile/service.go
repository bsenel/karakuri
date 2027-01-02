// Package reconcile holds standing objectives at the state they declare.
//
// The loop converges once. This is the thing that keeps calling it: a single
// supervisor goroutine that asks which objectives are due, senses cheaply
// whether the world has moved, and spends a model call only when it has — or
// when a clock said to look anyway.
//
// It is a caller of the loop, not a change to it. The six steps are untouched;
// what the supervisor contributes is *when* to run them, *how far* the
// objective is trusted this time (written into the request's authority bounds,
// which the decide step has enforced since Phase 1), and what to do with the
// answer. That boundary is the reason this feature adds no second policy
// engine and no second execution path.
package reconcile

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"os"
	"slices"
	"sort"
	"sync"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/core/event"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	featurecp "github.com/bsenel/karakuri/internal/feature/checkpoint"
	featureloop "github.com/bsenel/karakuri/internal/feature/loop"
	"github.com/bsenel/karakuri/internal/platform/schedule"
	"github.com/bsenel/karakuri/internal/platform/storage"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// LoopRunner is the slice of the loop service this package needs.
//
// Declared here rather than imported wholesale so the supervisor's own tests
// can run a fake loop, and so the dependency reads as what it is: the
// supervisor starts loops and does not otherwise reach into them.
type LoopRunner interface {
	Run(ctx context.Context, req coreloop.Request) (coreloop.Result, error)
	Stop(ctx context.Context, loopID, principal, reason string) (featureloop.StopResult, error)
}

// CheckpointSweeper is the slice of the checkpoint service the tick needs to
// end checkpoints nobody answered. Declared here for the reason LoopRunner is.
type CheckpointSweeper interface {
	ExpireDue(ctx context.Context, now time.Time) (int, error)
}

// Config is the operator's ceiling on everything the supervisor does.
type Config struct {
	Tick               time.Duration
	MaxConcurrent      int
	LeaseTTL           time.Duration
	BreakerFailures    int
	StallReconciles    int
	DefaultMinInterval time.Duration
	MaxBackoff         time.Duration

	// LoopPoll is how often a running reconcile checks whether its loop has
	// finished, and doubles as the lease heartbeat. Not exposed in the config
	// file: it trades a little polling against how long a finished loop goes
	// unnoticed, and neither side of that is an operator's decision. Tests
	// set it so they do not pay two seconds per loop.
	LoopPoll time.Duration

	// MaxLoopWait bounds how long one pass will watch a single loop before
	// letting go of it. The lease heartbeat rides on the same ticker, so a
	// loop whose goroutine has died — a panic, a wedged adapter, a provider
	// socket that never answers — leaves a row that is neither completed nor
	// paused, and a watcher that renews its own claim forever. Without a
	// ceiling that pass holds one of MaxConcurrent slots for the life of the
	// process, and four of them stop the supervisor dead.
	MaxLoopWait time.Duration

	// QuotaProbeBackoff is how long the deployment waits before probing the
	// quota again when a probe found it still out and the provider gave no
	// return time (Phase 40 step 9).
	QuotaProbeBackoff time.Duration

	// The quota reserve settings (Phase 53 step 4), as in
	// config.ReconcileConfig.
	QuotaReservePriority     int
	QuotaProjectionMargin    float64
	QuotaShortWindowMaxShare float64
	// QuotaCheckpointAfter is as in config.ReconcileConfig (step 6).
	QuotaCheckpointAfter time.Duration
}

func (c Config) withDefaults() Config {
	if c.Tick <= 0 {
		c.Tick = 30 * time.Second
	}
	if c.MaxConcurrent <= 0 {
		c.MaxConcurrent = 4
	}
	if c.LeaseTTL <= 0 {
		c.LeaseTTL = 5 * time.Minute
	}
	if c.BreakerFailures <= 0 {
		c.BreakerFailures = 3
	}
	if c.StallReconciles <= 0 {
		c.StallReconciles = 3
	}
	if c.DefaultMinInterval <= 0 {
		c.DefaultMinInterval = 10 * time.Minute
	}
	if c.MaxBackoff <= 0 {
		c.MaxBackoff = time.Hour
	}
	if c.MaxLoopWait <= 0 {
		// Generous on purpose: a real reconcile can run for hours, and
		// cutting a working loop loose is worse than watching a dead one
		// for a while. This is a stuck-detector, not a timeout.
		c.MaxLoopWait = 6 * time.Hour
	}
	if c.LoopPoll <= 0 {
		c.LoopPoll = 2 * time.Second
	}
	if c.QuotaProbeBackoff <= 0 {
		c.QuotaProbeBackoff = 15 * time.Minute
	}
	return c
}

type Service struct {
	store  storage.StorageAdapter
	loops  LoopRunner
	envReg *environment.Registry
	domReg *domain.Registry
	cpSvc  *featurecp.Service
	hub    *event.Hub
	cfg    Config

	// quota answers what an objective has spent today. Zero value is a
	// deployment with no ledger, in which case a declared budget cannot be
	// enforced and says so rather than silently permitting everything.
	quota karakuriquota.Deps

	// quotaReader is what Quota reads; nil until WithQuotaReader.
	quotaReader providerquota.Reader

	// holder identifies this replica in the lease. Hostname and PID rather
	// than a random value alone, so an operator looking at a stuck lease can
	// tell which process is holding it.
	holder string

	// inflight bounds concurrent reconciles. Loops today are unbounded
	// detached goroutines; a hundred standing objectives coming due together
	// would start a hundred concurrent model-calling loops, and the failure
	// mode arrives as a bill and a rate-limit wall at the same moment.
	inflight chan struct{}

	// running guards against a second pass over an objective this replica is
	// already working on. The lease covers other replicas; this covers this
	// one, where a slow reconcile would otherwise be picked up again by the
	// next tick before its lease was even close to expiring.
	mu      sync.Mutex
	running map[objective.ObjectiveID]bool
	// cancels holds the cancel function of each running pass, under the same
	// lock as running, so a pause can stop the pass in flight (Phase 37).
	cancels map[objective.ObjectiveID]context.CancelCauseFunc

	// The deployment's coding-agent quota, as the last pass that ran a loop
	// found it (Phase 40 step 9), under the same lock as running. The quota is
	// the deployment's, not one stream's: while it is out Tick starts no pass
	// until quotaUntil, then one probe, by quotaProbe, and nothing beside it
	// until that probe has an answer or ends. Once the probe is refused, or
	// its pass ends with the quota still out, quotaRefused is set: quotaProbe
	// still keeps a second probe off while that stream has a pass running, but
	// none of its passes releases the hold in mid-pass. Held in memory only: a
	// restart forgets it, so a restarted server learns the quota is out again
	// from the first pass it starts, at the cost of one more refusal, until
	// step 9a reads the stored deferral back instead.
	quotaOut     bool
	quotaUntil   time.Time
	quotaProbe   objective.ObjectiveID
	quotaRefused bool
	// quotaStale is the passes that were running when the quota went out.
	// Their end says nothing about the quota now (EB-031). Under the same lock.
	quotaStale map[objective.ObjectiveID]bool
	// quotaHeld is the streams a quota hold stopped that have not finished a
	// pass since, under the same lock (Phase 53 step 5). Held in memory only,
	// like quotaOut.
	quotaHeld map[objective.ObjectiveID]heldStream
	// quotaCheckpoints is the IDs of the quota checkpoints this replica knows
	// of whose reset is ahead, quotaLooked says the store has been searched for
	// them since the start, and quotaWoken is the decision whose released
	// streams have been woken (Phase 53 step 6). Under the same lock.
	quotaCheckpoints []string
	quotaLooked      bool
	quotaWoken       string

	// quotaAskMu makes looking for the quota checkpoint and creating it one
	// step (Phase 53 step 6). It is apart from mu, which is never held over a
	// store call.
	quotaAskMu sync.Mutex

	// sweeper expires unanswered checkpoints on the tick. Nil means expiry is
	// off, which is what a deployment that configured no duration gets.
	sweeper CheckpointSweeper

	// now is injectable so tests can drive the schedule without sleeping.
	now func() time.Time

	// refCommits reads the stream's ref and the commits on it ahead of
	// its base (Phase 40 step 9a).
	refCommits func(ctx context.Context, obj objective.Objective) (ref string, commits []string, err error)
}

func NewService(
	store storage.StorageAdapter,
	loops LoopRunner,
	envReg *environment.Registry,
	domReg *domain.Registry,
	cpSvc *featurecp.Service,
	hub *event.Hub,
	quotaDeps karakuriquota.Deps,
	cfg Config,
) *Service {
	cfg = cfg.withDefaults()
	return &Service{
		store:     store,
		loops:     loops,
		envReg:    envReg,
		domReg:    domReg,
		cpSvc:     cpSvc,
		hub:       hub,
		quota:     quotaDeps,
		cfg:       cfg,
		holder:    newHolderID(),
		inflight:  make(chan struct{}, cfg.MaxConcurrent),
		running:   map[objective.ObjectiveID]bool{},
		cancels:   map[objective.ObjectiveID]context.CancelCauseFunc{},
		quotaHeld: map[objective.ObjectiveID]heldStream{},
		now:       func() time.Time { return time.Now().UTC() },
	}
}

// WithQuotaReader sets what reads the provider's quota windows.
func (s *Service) WithQuotaReader(r providerquota.Reader) *Service {
	s.quotaReader = r
	return s
}

// Quota is what the deployment knows about the provider's quota windows.
func (s *Service) Quota(ctx context.Context) providerquota.Status {
	return providerquota.ReadStatus(ctx, s.quotaReader)
}

// WithCheckpointSweeper sets what the tick asks to expire unanswered
// checkpoints.
func (s *Service) WithCheckpointSweeper(sw CheckpointSweeper) *Service {
	s.sweeper = sw
	return s
}

// Holder is this replica's identity in the lease, exposed for diagnostics.
func (s *Service) Holder() string { return s.holder }

// Start launches the supervisor.
//
// One goroutine and one ticker for the whole deployment, not one per
// objective: the due-wheel is a single indexed query, so a thousand standing
// objectives cost one statement every tick rather than a thousand sleeping
// goroutines. It follows the shape the retention sweeps in bootstrap.go
// already use, including their reason for an early first pass — a server that
// restarts more often than its interval would otherwise never get round to
// any work at all.
func (s *Service) Start(ctx context.Context) {
	slog.Info("reconcile supervisor started",
		"holder", s.holder,
		"tick", s.cfg.Tick.String(),
		"max_concurrent", s.cfg.MaxConcurrent,
		"lease_ttl", s.cfg.LeaseTTL.String())

	go func() {
		// Adopt before the first tick so standing objectives declared by a
		// previous process — or by another replica — have state rows to be
		// due on.
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
			if err := s.Adopt(ctx); err != nil {
				slog.Warn("reconcile adoption failed", "err", err)
			}
			s.Tick(ctx)
		}

		ticker := time.NewTicker(s.cfg.Tick)
		defer ticker.Stop()
		// Adoption is far cheaper than a reconcile but not free, so it runs
		// on its own slower beat rather than on every tick.
		adopt := time.NewTicker(maxDuration(s.cfg.Tick*10, time.Minute))
		defer adopt.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-adopt.C:
				if err := s.Adopt(ctx); err != nil {
					slog.Warn("reconcile adoption failed", "err", err)
				}
			case <-ticker.C:
				s.Tick(ctx)
			}
		}
	}()
}

// Tick runs one due-wheel pass. Exported so tests can drive the supervisor
// deterministically instead of waiting on wall time.
func (s *Service) Tick(ctx context.Context) {
	now := s.now()
	// Deferred, so it runs after the due passes and a stream a look starts
	// again waits for the next tick.
	defer s.lookAtStopped(ctx, now)
	if s.sweeper != nil {
		if n, err := s.sweeper.ExpireDue(ctx, now); err != nil {
			slog.Warn("checkpoint expiry sweep failed", "err", err)
		} else if n > 0 {
			slog.Info("expired unanswered checkpoints", "count", n)
		}
	}
	rule := s.quotaRuleInForce(ctx, now)
	s.wakeReleased(ctx, now, rule)
	due, err := s.store.ListDueReconcileStates(ctx, s.holder, now, s.dueLimit(rule.order))
	if err != nil {
		slog.Warn("reconcile due query failed", "err", err)
		return
	}
	ids := s.byPriority(ctx, due, rule.order)
	if probe, until, held := s.quotaHold(now, ids); held {
		s.deferHeld(ctx, now, until, probe, due)
		if probe == "" {
			return
		}
		ids = []objective.ObjectiveID{probe}
	} else {
		ids = afterThePassItWaitedFor(due, ids)
	}
	for _, id := range ids {
		s.dispatch(ctx, id, "")
	}
}

// heldStream is a stream a quota hold stopped.
type heldStream struct {
	twin, reason string
	// until is the reset a step 4 hold waits for. A deployment-wide hold
	// waits for quotaUntil instead.
	until time.Time
	// told is set once quota_returned has been published for the hold.
	told bool
	// postponedTo is the next due time deferHeld stored, zero if it stored
	// none. reconcileWas is the next reconcile time it moved with it, nil if
	// it left that alone. A hold that ends early moves back only these.
	postponedTo  time.Time
	reconcileWas *time.Time
	// otherDeferral is set when the stream's own later pass was deferred for
	// a budget or a rate limit, which raise the same blocker kind as the
	// quota, so a release leaves its blocker.
	otherDeferral bool
}

// dropHeld forgets a stream that is no longer the hold's to start or report.
func (s *Service) dropHeld(id objective.ObjectiveID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.quotaHeld, id)
}

// wakeHeld makes a stream the hold postponed due now. A reconcile time the
// hold moved goes back to reconcileWas, or to now if that has passed. The
// update is conditional, so a pause or another holder's lease is left as it is.
func (s *Service) wakeHeld(ctx context.Context, id objective.ObjectiveID, now time.Time, reconcileWas *time.Time) {
	var reconcileAt *time.Time
	if reconcileWas != nil {
		at := now
		if reconcileWas.After(now) {
			at = *reconcileWas
		}
		reconcileAt = &at
	}
	if _, err := s.store.PostponeReconcileState(ctx, id, s.holder, now, now, reconcileAt); err != nil {
		slog.Warn("could not wake a held stream", "objective", string(id), "error", err)
	}
}

// dueLimit caps the due query. While a stream is held, many share one due
// time, and a cut by that time could drop the highest-priority one before
// byPriority sees it, so then every due row is read (Phase 53 step 5). The same
// goes while the owner's order is in force (step 6).
func (s *Service) dueLimit(order []string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.quotaOut || len(s.quotaHeld) > 0 || len(order) > 0 {
		return math.MaxInt32
	}
	return s.cfg.MaxConcurrent * 4
}

// quotaHold says whether the quota being out holds this tick's dispatch, until
// when, and which one objective, if any, may probe it: the first of ids, which
// byPriority put first, that has no pass running, once the return time has
// come and no earlier probe is still running (Phase 40 step 9).
func (s *Service) quotaHold(now time.Time, ids []objective.ObjectiveID) (objective.ObjectiveID, time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.quotaOut {
		return "", time.Time{}, false
	}
	i := slices.IndexFunc(ids, func(id objective.ObjectiveID) bool { return !s.running[id] })
	if s.running[s.quotaProbe] || now.Before(s.quotaUntil) || i < 0 {
		return "", s.quotaUntil, true
	}
	s.quotaProbe, s.quotaRefused = ids[i], false
	return s.quotaProbe, s.quotaUntil, true
}

// deferHeld records the due streams the hold does not start and, while the
// hold has time left, stores when they continue (Phase 53 step 5). A stored
// stream is no longer due, so it is written once for each hold time.
func (s *Service) deferHeld(ctx context.Context, now, until time.Time, probe objective.ObjectiveID, due []reconcile.State) {
	for _, st := range due {
		id := st.ObjectiveID
		s.mu.Lock()
		running := s.running[id]
		s.mu.Unlock()
		if id == probe || running {
			continue
		}
		held := heldStream{twin: st.TwinID, reason: outcomeWaitingForQuota}
		if now.Before(until) {
			var reconcileAt, was *time.Time
			if st.NextReconcileAt != nil && st.NextReconcileAt.Before(until) {
				reconcileAt, was = &until, st.NextReconcileAt
			}
			stored, err := s.store.PostponeReconcileState(ctx, id, s.holder, now, until, reconcileAt)
			if err != nil {
				slog.Warn("could not store when a held stream continues", "objective", string(id), "error", err)
				continue
			}
			if !stored {
				continue
			}
			held.postponedTo, held.reconcileWas = until, was
		}
		s.showHeld(ctx, id, now)
		s.mu.Lock()
		// A pass may have brought the quota back since quotaHold said it was
		// out, too early to see what was stored just now.
		ended := !s.quotaOut
		if !ended {
			s.quotaHeld[id] = held
		}
		s.mu.Unlock()
		if ended {
			if !held.postponedTo.IsZero() {
				s.wakeHeld(ctx, id, now, held.reconcileWas)
			}
			s.unshowHeld(ctx, id, now)
		}
	}
}

// showHeld stores a held stream as waiting for quota (EB-031): idle, whatever
// phase a cut-off pass left, with a deferred_quota blocker, which
// reconcile-status and the oversight view read. It reads the row again, since a
// pass still running when the due rows were read may have saved newer blockers,
// and writes only what differs.
func (s *Service) showHeld(ctx context.Context, id objective.ObjectiveID, now time.Time) {
	st, err := s.store.GetReconcileState(ctx, id)
	if err == nil {
		raised := !slices.ContainsFunc(st.Blockers, isQuotaBlocker)
		if !raised && st.Phase == reconcile.PhaseIdle {
			return
		}
		if raised {
			raiseBlocker(&st, reconcile.BlockerDeferredQuota, string(id), now)
		}
		_, err = s.store.SetReconcileStateHeld(ctx, id, now, st.Blockers)
	}
	if err != nil {
		slog.Warn("could not store that a held stream waits for quota",
			"objective", string(id), "error", err)
	}
}

// unshowHeld takes the quota blocker off a released stream, so that one waiting
// only for a slot or its cadence no longer reads as waiting for quota. A
// stream without one is not written, which keeps its phase.
func (s *Service) unshowHeld(ctx context.Context, id objective.ObjectiveID, now time.Time) {
	st, err := s.store.GetReconcileState(ctx, id)
	if err == nil && slices.ContainsFunc(st.Blockers, isQuotaBlocker) {
		_, err = s.store.SetReconcileStateHeld(ctx, id, now, slices.DeleteFunc(st.Blockers, isQuotaBlocker))
	}
	if err != nil {
		slog.Warn("could not store that a held stream no longer waits for quota",
			"objective", string(id), "error", err)
	}
}

func isQuotaBlocker(b reconcile.Blocker) bool { return b.Kind == reconcile.BlockerDeferredQuota }

// noteQuota folds what a pass found about the quota into the deployment's
// state. A loop that ended waiting_for_quota puts it out until the provider's
// time, or for the declared backoff where it gave none; a loop that ran and
// was not deferred brings it back, unless its pass was already running when
// the quota went out (EB-031). A pass that ran no loop, or one deferred for
// another reason, says nothing about the coding agent's quota.
//
// It also publishes quota_returned for the streams that were held (Phase 53
// step 5): for the deployment-wide hold when the quota comes back, for a step
// 4 hold when the stream's pass at or after the reset is not held again.
func (s *Service) noteQuota(ctx context.Context, outcome reconcile.Outcome, now time.Time) {
	back := quotaRelease{now: now}
	id := outcome.ObjectiveID

	s.mu.Lock()
	// This pass schedules its own stream, so no time of the hold's is left on
	// it to move back.
	if h, held := s.quotaHeld[id]; held {
		h.postponedTo = time.Time{}
		switch {
		case outcome.Deferred == "budget_exhausted" || outcome.Deferred == "provider_rate_limited":
			h.otherDeferral = true
		case outcome.LoopID != "":
			h.otherDeferral = false
		}
		s.quotaHeld[id] = h
	}
	switch {
	case outcome.Deferred == outcomeWaitingForQuota:
		until := outcome.DeferredUntil
		if until.IsZero() {
			until = now.Add(s.cfg.QuotaProbeBackoff)
		}
		if !s.quotaOut {
			s.quotaStale = maps.Clone(s.running)
		}
		s.quotaOut, s.quotaUntil = true, until
		if id == s.quotaProbe {
			s.quotaRefused = true
		}
		s.quotaHeld[id] = heldStream{twin: outcome.TwinID, reason: outcomeWaitingForQuota}
		slog.Info("coding agent quota out; holding every stream", "objective", string(id), "until", until)
	case outcome.LoopID != "" && outcome.Deferred == "" && s.quotaOut && !s.quotaStale[id]:
		s.releaseQuotaLocked(id, &back)
	}
	switch outcome.Deferred {
	case reconcile.DeferredQuotaReserved, reconcile.DeferredQuotaWindowFull:
		s.quotaHeld[id] = heldStream{twin: outcome.TwinID, reason: outcome.Deferred, until: outcome.DeferredUntil}
	case outcomeWaitingForQuota, outcomeStopped:
	default:
		h, held := s.quotaHeld[id]
		switch {
		case !held:
		case h.told:
			delete(s.quotaHeld, id)
		case h.reason != outcomeWaitingForQuota && !s.quotaOut && !now.Before(h.until):
			back.returned(id, h)
			delete(s.quotaHeld, id)
		}
	}
	s.mu.Unlock()

	s.announceQuota(ctx, back)
}

// releaseOnAnswer brings the quota back as soon as the running probe's loop
// has one answer from the provider, without waiting for its pass to end
// (EB-031). The answer is a stored model call record of that loop that did not
// fail: a server's model call or a coding agent's run. Records that cannot be
// read release nobody.
func (s *Service) releaseOnAnswer(ctx context.Context, id objective.ObjectiveID, loopID string) {
	if !s.probing(id) {
		return
	}
	sums, err := s.store.SumModelCalls(ctx, coreagent.ModelCallFilter{ObjectiveID: string(id), LoopID: loopID})
	if err != nil {
		slog.Warn("could not read the probe's model calls", "objective", string(id), "loop", loopID, "error", err)
		return
	}
	if !slices.ContainsFunc(sums, func(k coreagent.ModelCallSum) bool { return k.Calls > k.Failed }) {
		return
	}
	back := quotaRelease{now: s.now()}
	s.mu.Lock()
	if s.probingLocked(id) {
		s.releaseQuotaLocked(id, &back)
	}
	s.mu.Unlock()
	s.announceQuota(ctx, back)
}

// probing says whether id's pass is the probe the quota hold waits for.
func (s *Service) probing(id objective.ObjectiveID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.probingLocked(id)
}

// probingLocked is probing for a caller that holds s.mu.
func (s *Service) probingLocked(id objective.ObjectiveID) bool {
	return s.quotaOut && s.quotaProbe == id && !s.quotaRefused
}

// quotaRelease is what bringing the quota back leaves to do outside s.mu.
type quotaRelease struct {
	now    time.Time
	events []event.Event
	// wake is the postponed streams to make due; the value is reconcileWas.
	wake   map[objective.ObjectiveID]*time.Time
	unshow []objective.ObjectiveID
}

// returned adds the quota_returned event of one held stream.
func (r *quotaRelease) returned(id objective.ObjectiveID, h heldStream) {
	r.events = append(r.events, event.Event{
		Type:        event.TypeQuotaReturned,
		ObjectiveID: string(id),
		TwinID:      h.twin,
		Payload:     map[string]any{"reason": h.reason, "held_until": h.until},
		Timestamp:   r.now,
	})
}

// releaseQuotaLocked ends the deployment-wide hold, which the pass of by
// found over. A quota that comes back before the time deferHeld stored also
// makes the streams it postponed due now. The caller holds s.mu.
func (s *Service) releaseQuotaLocked(by objective.ObjectiveID, back *quotaRelease) {
	back.wake = map[objective.ObjectiveID]*time.Time{}
	for id, h := range s.quotaHeld {
		if h.reason != outcomeWaitingForQuota || h.told {
			continue
		}
		if back.now.Before(h.postponedTo) {
			back.wake[id] = h.reconcileWas
		}
		// The blocker, raised by the hold or by the stream's own refused
		// pass, ends with the hold, unless a later pass of the stream was
		// deferred for another reason.
		if !s.running[id] && !h.otherDeferral {
			back.unshow = append(back.unshow, id)
		}
		h.until, h.told = s.quotaUntil, true
		s.quotaHeld[id] = h
		back.returned(id, h)
	}
	s.quotaOut, s.quotaUntil, s.quotaProbe = false, time.Time{}, ""
	slog.Info("coding agent quota back; releasing the streams", "objective", string(by))
}

// announceQuota does what a release left to do once s.mu is free.
func (s *Service) announceQuota(ctx context.Context, back quotaRelease) {
	for id, reconcileWas := range back.wake {
		s.wakeHeld(ctx, id, back.now, reconcileWas)
	}
	for _, id := range back.unshow {
		s.unshowHeld(ctx, id, back.now)
	}
	if s.hub == nil {
		return
	}
	for _, e := range back.events {
		s.hub.Publish(ctx, e)
	}
}

// byPriority orders the due objectives the way slots are handed out: highest
// priority first, and among equals the most overdue first, which is the order
// ListDueReconcileStates returns them in (Phase 40 step 9). An objective that
// cannot be read keeps its place among priority 0; its pass reports the error.
// The streams in order, the owner's decision at the quota checkpoint, come
// first, in that order (Phase 53 step 6).
func (s *Service) byPriority(ctx context.Context, due []reconcile.State, order []string) []objective.ObjectiveID {
	ids := make([]objective.ObjectiveID, len(due))
	priority := make(map[objective.ObjectiveID]int, len(due))
	for i, st := range due {
		ids[i] = st.ObjectiveID
		if obj, err := s.store.GetObjective(ctx, st.ObjectiveID); err == nil {
			priority[st.ObjectiveID] = obj.Priority
		}
	}
	// rank is a stream's place in the owner's order; the rest share the last.
	rank := func(id objective.ObjectiveID) int {
		if i := slices.Index(order, string(id)); i >= 0 {
			return i
		}
		return len(order)
	}
	sort.SliceStable(ids, func(i, j int) bool {
		if a, b := rank(ids[i]), rank(ids[j]); a != b {
			return a < b
		}
		return priority[ids[i]] > priority[ids[j]]
	})
	return ids
}

// afterThePassItWaitedFor keeps the priority order from starving a fixed
// cadence (Phase 40 step 9): an objective that was already due when the last
// pass of one ahead of it in ids ended has waited for that pass, so it goes
// ahead of that objective's next one. Without it a continuous stream, due again
// right after every pass, would hold the slot for as long as it has work. It
// waits for a running pass to end, never for the pipeline to drain. Among the
// objectives that waited, and among the rest, ids keeps its order.
//
// Applied only outside the quota hold: under it the probe is simply the
// highest-priority waiting stream. The hold ends at the probe's first answer,
// while its pass still runs, or else when that pass ends; the ticks after
// either apply this order again.
func afterThePassItWaitedFor(due []reconcile.State, ids []objective.ObjectiveID) []objective.ObjectiveID {
	states := make(map[objective.ObjectiveID]reconcile.State, len(due))
	for _, st := range due {
		states[st.ObjectiveID] = st
	}
	var waited, rest []objective.ObjectiveID
	// lastEnded is the latest end of a pass of any objective ahead in ids.
	var lastEnded time.Time
	for _, id := range ids {
		st := states[id]
		if st.NextDueAt != nil && !lastEnded.IsZero() && !st.NextDueAt.After(lastEnded) {
			waited = append(waited, id)
		} else {
			rest = append(rest, id)
		}
		if st.LastReconciledAt != nil && st.LastReconciledAt.After(lastEnded) {
			lastEnded = *st.LastReconciledAt
		}
	}
	return append(waited, rest...)
}

// dispatch runs one objective's pass in the background, under both the
// concurrency bound and the this-replica guard.
//
// A slot that is not free means the objective is left due; the next tick picks
// it up, and Tick dispatches in byPriority order, so the highest-priority and
// then most overdue objectives are the ones that get the slots.
func (s *Service) dispatch(ctx context.Context, id objective.ObjectiveID, forced reconcile.Trigger) {
	s.mu.Lock()
	if s.running[id] {
		s.mu.Unlock()
		return
	}
	s.running[id] = true
	s.mu.Unlock()

	select {
	case s.inflight <- struct{}{}:
	default:
		s.mu.Lock()
		delete(s.running, id)
		// A refusal may have marked it meanwhile, though no pass started.
		delete(s.quotaStale, id)
		s.mu.Unlock()
		return
	}

	// Derived from the context dispatch holds, so shutdown still stops the
	// pass; the cause tells a pause apart from a shutdown.
	passCtx, cancel := context.WithCancelCause(ctx)
	s.mu.Lock()
	s.cancels[id] = cancel
	s.mu.Unlock()

	go func() {
		defer func() {
			cancel(nil)
			<-s.inflight
			s.mu.Lock()
			delete(s.running, id)
			delete(s.cancels, id)
			delete(s.quotaStale, id)
			// A probe that got no answer is spent with its pass (EB-031).
			if s.quotaOut && s.quotaProbe == id {
				s.quotaRefused = true
			}
			s.mu.Unlock()
		}()
		if err := s.pass(passCtx, id, forced); err != nil {
			slog.Warn("reconcile pass failed", "objective", string(id), "err", err)
		}
		// A pause that cancelled this pass is recorded here, after the pass
		// has filed the paused state, with the loop it stopped.
		if p, stopped := stoppedBy(passCtx); stopped {
			payload := map[string]any{
				"control":        "pause",
				"reason":         p.reason,
				"pass_cancelled": true,
			}
			if p.stopAllID != "" {
				payload["stop_all_id"] = p.stopAllID
			}
			if p.stopped != nil {
				addStopActions(payload, *p.stopped)
			}
			s.recordStop(context.WithoutCancel(passCtx), id, p.loopID, p.principal, payload)
		}
	}()
}

// Adopt gives every standing objective a control-loop state row, and takes it
// away from every objective that is no longer standing.
//
// It runs at boot and on a slow beat afterwards rather than only when an
// objective is declared, because a declaration can be written by any replica
// and by a migration and by a hand-edited row. Making adoption idempotent and
// periodic means the supervisor converges on its own inputs the same way it
// converges on everything else, instead of depending on having been told.
func (s *Service) Adopt(ctx context.Context) error {
	standing, err := s.store.ListObjectives(ctx, storage.ObjectiveFilter{Mode: string(objective.ModeStanding)})
	if err != nil {
		return fmt.Errorf("list standing objectives: %w", err)
	}
	for _, obj := range standing {
		_, err := s.store.GetReconcileState(ctx, obj.ID)
		if err == nil {
			continue
		}
		if !errors.Is(err, coreerrors.ErrNotFound) {
			// A database that answered "I cannot tell you" is not a
			// database that said "there is no such row". Adopting on this
			// error would rebuild the state from scratch and throw away
			// earned autonomy, the failure counters and the converged
			// fingerprint. Skip; adoption is periodic and will retry.
			slog.Warn("could not read reconcile state; leaving it alone",
				"objective", string(obj.ID), "err", err)
			continue
		}
		if err := s.Declare(ctx, obj); err != nil {
			slog.Warn("could not adopt standing objective", "objective", string(obj.ID), "err", err)
		}
	}

	// And the other half of the promise: take the control loop away from
	// anything that has stopped being standing. Undeclaring through the API
	// already does this, but a mode changed by a migration or a hand-edited
	// row leaves a state row nothing else will ever collect — the due query
	// only returns rows that are due, so an orphan parked far in the future
	// is invisible to every other path.
	ids, err := s.store.ListReconcileStateIDs(ctx)
	if err != nil {
		// Adoption already did its useful half; sweeping is best effort.
		return nil
	}
	keep := make(map[objective.ObjectiveID]struct{}, len(standing))
	for _, obj := range standing {
		keep[obj.ID] = struct{}{}
	}
	for _, id := range ids {
		if _, ok := keep[id]; ok {
			continue
		}
		if err := s.store.DeleteReconcileState(ctx, id); err != nil {
			slog.Warn("could not drop orphaned reconcile state", "objective", string(id), "err", err)
			continue
		}
		s.dropHeld(id)
	}
	return nil
}

// Declare creates or refreshes the control-loop state for a standing
// objective, and removes it for one that has stopped being standing.
//
// A freshly declared objective is due immediately. Somebody has just written
// down a state they want held, and the first useful thing to tell them is
// whether the world already matches it.
func (s *Service) Declare(ctx context.Context, obj objective.Objective) error {
	if !obj.IsStanding() {
		return s.Forget(ctx, obj.ID)
	}
	cadence := obj.CadenceDeclaration()
	if err := schedule.Validate(cadence); err != nil {
		return err
	}

	now := s.now()
	existing, err := s.store.GetReconcileState(ctx, obj.ID)
	if err != nil && !errors.Is(err, coreerrors.ErrNotFound) {
		// Creating a fresh state here would silently discard whatever the
		// existing row holds — earned autonomy, the breaker's pause, the
		// converged fingerprint. A read that failed for any reason other
		// than absence is a reason to stop, not to start over.
		return fmt.Errorf("read reconcile state: %w", err)
	}
	if err != nil {
		st := reconcile.State{
			ObjectiveID: obj.ID,
			TwinID:      obj.TwinID,
			Phase:       reconcile.PhaseIdle,
			NextDueAt:   &now,
			Autonomy:    obj.AutonomyDeclaration().EffectiveLevel(),
			CreatedAt:   now,
		}
		plan, perr := schedule.Next(cadence, schedule.Reference{Now: now})
		if perr == nil {
			applyPlan(&st, plan)
		}
		return s.store.SaveReconcileState(ctx, st)
	}

	// An edited declaration re-plans from the same history. The earned
	// autonomy is re-clamped rather than reset: lowering a ceiling should cut
	// an objective back immediately, and raising one should not hand it the
	// new headroom it has not earned.
	existing.TwinID = obj.TwinID
	existing.Autonomy = existing.EffectiveAutonomy(obj.AutonomyDeclaration())
	if plan, perr := schedule.Next(cadence, s.reference(existing, now)); perr == nil {
		applyPlan(&existing, plan)
	}
	return s.store.SaveReconcileState(ctx, existing)
}

// Forget drops the control loop for an objective that is no longer standing.
// Missing rows are not an error: this is called on every update of every
// oneshot objective too.
func (s *Service) Forget(ctx context.Context, id objective.ObjectiveID) error {
	if _, err := s.store.GetReconcileState(ctx, id); err != nil {
		return nil
	}
	s.dropHeld(id)
	return s.store.DeleteReconcileState(ctx, id)
}

// Pause takes an objective out of rotation. Used by an operator, and by the
// circuit breaker and the stall detector.
//
// A pass this replica is running is cancelled, after the paused state is
// stored, so a crash between the two still leaves the objective paused. The
// pass ends with outcomeStopped, which is not a failure (Phase 37 step 1).
//
// principal is who paused it, taken from the caller's authentication and
// passed apart from the reason, so the audit record never has to parse it back
// out of free text (Phase 37 step 5).
func (s *Service) Pause(ctx context.Context, id objective.ObjectiveID, principal, reason string) error {
	_, err := s.pause(ctx, id, principal, reason, "")
	return err
}

// pause is Pause, and reports whether it cancelled a pass in flight.
// stopAllID, when not empty, is the ID of the stop_all row of the StopAll call
// this pause is part of, and the pause's own row points to it.
func (s *Service) pause(ctx context.Context, id objective.ObjectiveID, principal, reason, stopAllID string) (bool, error) {
	st, err := s.store.GetReconcileState(ctx, id)
	if err != nil {
		return false, err
	}
	// A pause of an objective already paused changes nothing, so it keeps the
	// first pause's reason and writes no row: the export counts only presses
	// that stopped something. A stream stopped on a blocker is the exception:
	// it would start again by itself, so the person's pause is recorded.
	if st.Paused && !stoppedOnBlocker(st) {
		return false, nil
	}
	dropStoppedMarks(&st)
	pausedAt := s.now()
	st.Paused = true
	st.PausedReason = reason
	st.PausedBy, st.PausedAt = principal, &pausedAt
	st.Phase = reconcile.PhasePaused
	if err := s.store.SaveReconcileState(ctx, st); err != nil {
		return false, err
	}
	s.dropHeld(id)
	s.mu.Lock()
	cancel := s.cancels[id]
	s.mu.Unlock()
	if cancel == nil {
		payload := map[string]any{
			"control":        "pause",
			"reason":         reason,
			"pass_cancelled": false,
		}
		if stopAllID != "" {
			payload["stop_all_id"] = stopAllID
		}
		s.recordStop(ctx, id, "", principal, payload)
		return false, nil
	}
	// The pass's goroutine records this pause once the pass has ended, because
	// only then is the loop it cancelled known (see dispatch).
	cancel(&pausedInFlight{principal: principal, reason: reason, stopAllID: stopAllID})
	return true, nil
}

// pausedInFlight is the cause a pause cancels a running pass with. It carries
// the operator's reason so the ending pass re-applies the pause even when its
// own copy of the state predates it, and the principal so the pass can record
// the pause with the loop it cancelled, and stopAllID the StopAll call's row
// that row points to, if any. loopID, and stopped when the loop's
// stop took its ending, are set by finishStopped and read by the same
// goroutine once the pass returns.
type pausedInFlight struct {
	principal string
	reason    string
	stopAllID string
	loopID    string
	stopped   *featureloop.StopResult
}

func (p *pausedInFlight) Error() string { return "paused: " + p.reason }

// stoppedBy reports whether a pause cancelled ctx, and the pause that did. A
// cancellation for any other cause (shutdown) is not a stop.
func stoppedBy(ctx context.Context) (*pausedInFlight, bool) {
	var p *pausedInFlight
	if errors.As(context.Cause(ctx), &p) {
		return p, true
	}
	return nil, false
}

// recordStop writes one storage.ToolEventStop audit row (Phase 37 step 5):
// who stopped or resumed work, why, and which objective and/or loop it
// touched. It is called after the state it records is stored; a write that
// fails is logged and undoes nothing, because the pause already holds.
func (s *Service) recordStop(ctx context.Context, id objective.ObjectiveID, loopID, principal string, payload map[string]any) {
	s.recordStopAs(ctx, newStopRowID(), id, loopID, principal, payload)
}

// newStopRowID is the ID of a new stop audit row.
func newStopRowID() string { return "audit-" + newOutcomeID() }

// recordStopAs is recordStop with the row's ID chosen by the caller, so a
// StopAll can name its call's row in the rows of the runs it touched before
// the call's row, written last, exists.
func (s *Service) recordStopAs(ctx context.Context, rowID string, id objective.ObjectiveID, loopID, principal string, payload map[string]any) {
	payload["principal"] = principal
	if id != "" {
		payload["objective_id"] = string(id)
	}
	if loopID != "" {
		payload["loop_id"] = loopID
	}
	reason, _ := payload["reason"].(string)
	pj, _ := json.Marshal(payload)
	if err := s.store.SaveToolEvent(ctx, storage.ToolEvent{
		ID:               rowID,
		ObjectiveID:      string(id),
		Kind:             storage.ToolEventStop,
		EscalationReason: reason,
		Approver:         principal,
		PayloadJSON:      string(pj),
		Success:          true,
	}); err != nil {
		slog.Warn("could not record a stop in the audit log",
			"objective", string(id), "loop", loopID, "control", payload["control"], "error", err)
	}
}

// addStopActions names, in a stop row's payload, the actions the stopped loop
// had completed and the one the stop cut (Phase 37 step 5). A cut action is
// recorded as ended only when the loop service saw it end, and as unknown
// otherwise: a stop does not wait for the action it cancels.
func addStopActions(payload map[string]any, stopped featureloop.StopResult) {
	completed := stopped.Completed
	if completed == nil {
		completed = []featureloop.StopAction{}
	}
	payload["completed_actions"] = completed
	if stopped.Cut != nil {
		cut := *stopped.Cut
		if cut.Ended != featureloop.StopActionEndedYes {
			cut.Ended = featureloop.StopActionEndedUnknown
		}
		payload["cut_action"] = cut
	}
}

// Resume puts a paused objective back into rotation and clears the counters
// that stopped it.
//
// Clearing them is the point. An operator resuming an objective is saying they
// have looked at why it broke; leaving the failure count at its ceiling would
// trip the breaker again on the next stumble, and leaving the score streak
// would escalate again before the objective had a chance to make progress.
//
// principal is who resumed it, for the audit record (Phase 37 step 5).
func (s *Service) Resume(ctx context.Context, id objective.ObjectiveID, principal string) error {
	st, err := s.store.GetReconcileState(ctx, id)
	if err != nil {
		return err
	}
	// A resume of an objective that is not paused changes nothing and writes
	// no row, for the same reason as a second pause.
	if !st.Paused {
		return nil
	}
	now := s.now()
	st.Paused = false
	st.PausedReason = ""
	st.PausedBy, st.PausedAt = "", nil
	st.Phase = reconcile.PhaseIdle
	st.ConsecutiveFailures = 0
	st.ScoreStreak = 0
	st.LastError = ""
	st.NextDueAt = &now
	dropStoppedMarks(&st)
	obj, objErr := s.store.GetObjective(ctx, id)
	if objErr == nil {
		tmpl, _ := featureloop.FindTemplate(s.domReg, obj.TemplateID)
		limit, _ := blockerLimits(tmpl)
		refreshSpentBlockers(&st, limit)
	}
	if err := s.store.SaveReconcileState(ctx, st); err != nil {
		return err
	}
	// A stream a bounds violation blocked (Phase 40 step 3) goes back to
	// active only here, when its owner has looked.
	if objErr == nil && obj.Status == objective.StatusBlocked {
		if err := s.store.UpdateObjectiveStatus(ctx, id, objective.StatusActive); err != nil {
			return err
		}
	}
	s.recordStop(ctx, id, "", principal, map[string]any{"control": "resume"})
	return nil
}

// Trigger reconciles an objective now, outside its cadence.
//
// It still goes through the lease and the concurrency bound: "now" means as
// soon as this replica has a slot and nobody else is working on the objective,
// not "in addition to whatever is already running".
func (s *Service) Trigger(ctx context.Context, id objective.ObjectiveID) error {
	st, err := s.store.GetReconcileState(ctx, id)
	if err != nil {
		return err
	}
	if st.Paused {
		return fmt.Errorf("objective %q is paused: %s", id, st.PausedReason)
	}
	// Detached from the caller. This is reached from an HTTP handler that
	// returns 202 the moment dispatch hands off, and net/http cancels the
	// request context at that point — so a pass holding it would be killed
	// before its first query and the operator would be told the reconcile
	// had started when nothing ever ran.
	//
	// Tick's context is deliberately left alone: there, cancellation is how
	// shutdown stops the wheel.
	s.dispatch(context.WithoutCancel(ctx), id, reconcile.TriggerManual)
	return nil
}

// State returns one objective's control-loop state.
func (s *Service) State(ctx context.Context, id objective.ObjectiveID) (reconcile.State, error) {
	return s.store.GetReconcileState(ctx, id)
}

// History returns recent passes, newest first — the cheap sense-only ones
// included, because "checked forty-eight times today and spent nothing" is
// what tells an operator the two-tier split is working.
func (s *Service) History(ctx context.Context, id objective.ObjectiveID, limit int) ([]reconcile.Outcome, error) {
	return s.store.ListReconcileOutcomes(ctx, id, limit)
}

// reference assembles what the scheduler needs from what the state remembers.
func (s *Service) reference(st reconcile.State, now time.Time) schedule.Reference {
	ref := schedule.Reference{Now: now}
	if st.LastRunAt != nil {
		ref.LastSensedAt = *st.LastRunAt
	}
	if st.LastReconciledAt != nil {
		ref.LastReconciledAt = *st.LastReconciledAt
	}
	return ref
}

// applyPlan copies a resolved schedule onto the state. NextDueAt is left alone
// when it is already sooner than the plan — a manual trigger or a backoff has
// asked for something the cadence does not know about.
func applyPlan(st *reconcile.State, plan schedule.Plan) {
	st.NextSenseAt = nilOrTime(plan.Sense)
	st.NextReconcileAt = nilOrTime(plan.Reconcile)
	st.NextDueAt = nilOrTime(plan.Due)
}

func nilOrTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	u := t.UTC()
	return &u
}

func newHolderID() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "unknown"
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s-%d-%s", host, os.Getpid(), hex.EncodeToString(b))
}

func newOutcomeID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func maxDuration(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}

// envsFor builds the environments an objective observes. Delegated to the loop
// package so the set the supervisor hashes is exactly the set the loop
// observes — watching one world and converging another is the kind of bug that
// shows up as "it says nothing changed but it clearly did".
func (s *Service) envsFor(ctx context.Context, obj objective.Objective) []environment.Environment {
	return featureloop.BuildEnvironments(ctx, s.store, s.envReg, s.hub, obj)
}
