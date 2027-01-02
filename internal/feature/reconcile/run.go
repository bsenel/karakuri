package reconcile

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/environment"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/core/event"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	featurecp "github.com/bsenel/karakuri/internal/feature/checkpoint"
	featureloop "github.com/bsenel/karakuri/internal/feature/loop"
	"github.com/bsenel/karakuri/internal/platform/schedule"
	"github.com/bsenel/karakuri/internal/platform/storage"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
	"github.com/bsenel/karakuri/quota"
	"github.com/bsenel/karakuri/quota/cost"
)

// pass is one turn of the outer loop over a single objective.
//
// The shape is: claim it, look cheaply, decide whether looking cheaply was
// enough, and only then spend. Every early return leaves the objective
// rescheduled and the lease released, because the failure that matters here is
// not a crash — it is an objective that quietly stops being watched.
func (s *Service) pass(ctx context.Context, id objective.ObjectiveID, forced reconcile.Trigger) error {
	obj, err := s.store.GetObjective(ctx, id)
	if err != nil {
		return fmt.Errorf("load objective: %w", err)
	}
	if !obj.IsStanding() {
		// The declaration changed under us. Adoption would get here
		// eventually; doing it now stops the supervisor working on
		// something nobody asked it to.
		return s.Forget(ctx, id)
	}

	st, err := s.store.GetReconcileState(ctx, id)
	if err != nil {
		return fmt.Errorf("load reconcile state: %w", err)
	}
	if st.Paused {
		return nil
	}

	now := s.now()
	claimed, err := s.store.ClaimReconcileState(ctx, id, s.holder, now, now.Add(s.cfg.LeaseTTL))
	if err != nil {
		return fmt.Errorf("claim: %w", err)
	}
	if !claimed {
		// Another replica has it. Not an error and not worth logging: on a
		// three-replica deployment two of every three ticks land here.
		return nil
	}
	defer func() {
		_ = s.store.ReleaseReconcileLease(context.WithoutCancel(ctx), id, s.holder)
	}()

	// Re-read under the claim. Between the due query and the claim another
	// replica may have finished a pass and moved everything on.
	if fresh, err := s.store.GetReconcileState(ctx, id); err == nil {
		st = fresh
	}
	if st.Paused {
		return nil
	}

	cadence := s.effectiveCadence(obj.CadenceDeclaration())
	decl := obj.AutonomyDeclaration()
	level := st.EffectiveAutonomy(decl)

	// A loop this objective left running, because a previous pass escalated
	// and let go rather than sit on a human for a day.
	var settledConverged, rerun bool
	if st.ActiveLoopID != "" {
		var done, converged bool
		var err error
		done, converged, rerun, err = s.settleActiveLoop(ctx, &st, obj, decl)
		if err != nil {
			return err
		}
		settledConverged = converged
		if rerun && forced == "" {
			// The pass a restart cut off runs again now, under the trigger
			// it ran under, rather than waiting out the cadence.
			forced = st.LastTrigger
			if forced == "" {
				forced = reconcile.TriggerSchedule
			}
		}
		if !done {
			// Still with the human, or still running. Come back later; do
			// not start a second loop on the same objective.
			//
			// The re-arm has to be persisted, not just held in memory: an
			// unsaved next_due_at leaves the row due on every tick, so a
			// checkpoint nobody answers for a week is a claim, a lease and
			// a concurrency slot burned every thirty seconds for a week.
			s.reschedule(&st, cadence, now.Add(s.cfg.LeaseTTL))
			s.recheckHeldLoop(&st, now)
			return s.store.SaveReconcileState(ctx, st)
		}
		// This tick only came early because recheckHeldLoop brought it
		// forward to read the loop's row. Treating it as a sense would start
		// a drift pass minutes after every pass a stream runs, so an
		// objective that declares no sense interval goes back to its slot.
		if !rerun && forced == "" && st.NextReconcileAt != nil && now.Before(*st.NextReconcileAt) && cadence.SenseInterval() == 0 {
			s.reschedule(&st, cadence, time.Time{})
			st.Phase = reconcile.PhaseIdle
			return s.store.SaveReconcileState(ctx, st)
		}
	}

	started := s.now()
	envs := s.envsFor(ctx, obj)

	// The cheap tier. Always, on every pass, whatever the trigger — a
	// scheduled reconcile still wants to know what moved so its outcome can
	// say so, and it costs the same handful of adapter calls either way.
	fp := fingerprint(ctx, envs)

	// A loop that settled just now converged against the world as it stands
	// at this moment, so the baseline moves here — before the comparison, not
	// after it. Re-baselining afterwards would let the very change that loop
	// was approved to handle read as fresh drift, and a propose-level
	// objective would escalate the same change on every pass forever.
	if settledConverged && fp.SHA != "" {
		st.Converged = fp
		st.Converged.TakenAt = started
		s.publish(ctx, event.TypeConverged, obj, map[string]any{
			"criteria_met": st.CriteriaMet,
			"fingerprint":  fp.SHA,
		})
	}

	drift := compare(st.Converged, fp)
	if drift.Changed && movedOnlyToIdle(drift, fp) {
		// The world moved to a state with nothing to do (a merge finished the
		// work): that is the new baseline, not a reason to run (Phase 40 step 13).
		st.Converged = fp
		drift.Changed = false
		drift.Environments = nil
	}
	st.LastRunAt = &started

	// First sight of a hashable world with no baseline to compare against.
	// Record it, and call it no drift — which it is: nothing has changed
	// since the only observation there has ever been.
	//
	// Without this an objective that never reconciles (one held at sense
	// level, watching and reporting) would never acquire a baseline and so
	// could never report drift, which is the one job it has.
	if st.Converged.SHA == "" && fp.SHA != "" {
		if len(fp.Working) > 0 {
			// An environment that computes "there is work" is not a world
			// with nothing to have drifted from: the first sight of it is the
			// reason to run, and the baseline is left for the pass that
			// converges on it (Phase 40 step 13).
			drift.Changed = true
			drift.Environments = fp.Working
		} else {
			st.Converged = fp
		}
	}

	s.publish(ctx, event.TypeReconcileSensed, obj, map[string]any{
		"drift":        drift.Changed,
		"blind":        drift.Blind,
		"environments": len(fp.Environments),
	})

	trigger := forced
	if trigger == "" {
		switch {
		case st.NextReconcileAt != nil && !started.Before(*st.NextReconcileAt):
			trigger = reconcile.TriggerSchedule
		case drift.Changed:
			trigger = reconcile.TriggerDrift
		}
	}
	if drift.Changed {
		s.publish(ctx, event.TypeDriftDetected, obj, map[string]any{
			"environments": drift.Environments,
			"from":         drift.From,
			"to":           drift.To,
		})
	}

	// Sense-only: nothing is due and nothing moved, or the objective is not
	// trusted to do anything about it yet. This is the common case and the
	// whole reason the split exists — it costs a few adapter calls and no
	// tokens at all.
	if trigger == "" || level == objective.AutonomySense {
		if drift.Changed && level == objective.AutonomySense {
			// Observed and reported, deliberately not acted on. An objective
			// that may not act can still do the one useful thing available
			// to it, which is tell somebody — so drift at this level raises
			// a checkpoint, the way watch mode did before the supervisor
			// subsumed it.
			trigger = reconcile.TriggerDrift
			s.raiseDriftCheckpoint(ctx, obj, drift)
			// Re-baseline, so the same change is reported once rather than
			// on every tick until somebody deals with it.
			st.Converged = fp
		}
		return s.finish(ctx, &st, obj, cadence, reconcile.Outcome{
			ID:          newOutcomeID(),
			ObjectiveID: obj.ID,
			TwinID:      obj.TwinID,
			Trigger:     trigger,
			Drift:       drift,
			Autonomy:    level,
			CriteriaMet: st.CriteriaMet,
			Converged:   st.LastConvergedAt != nil && !drift.Changed,
			StartedAt:   started,
			EndedAt:     s.now(),
		}, nil)
	}

	// The floor and the quiet hours apply to the expensive tier only. Sensing
	// through the night is how the morning reconcile knows what happened.
	allowed, deferUntil, err := schedule.Allowed(cadence, s.reference(st, started), started)
	if err != nil {
		return fmt.Errorf("cadence: %w", err)
	}
	// A re-run of the pass a restart cut off is that pass finishing, and the
	// floor was already measured from it, so the floor does not hold it back.
	if !allowed && !rerun {
		putOff(&st, trigger, deferUntil)
		return s.store.SaveReconcileState(ctx, st)
	}

	// And the ceiling, checked in the same place and for the same reason as
	// the quiet hours: it bounds the expensive tier only. The sense above has
	// already run and its drift is already recorded, so an objective out of
	// money still reports what it saw.
	if over, resetsAt := s.budgetDeferral(ctx, obj, started); over {
		s.publish(ctx, event.TypeReconcileDeferred, obj, map[string]any{
			"reason":    "budget_exhausted",
			"resets_at": resetsAt,
			"daily":     obj.BudgetDeclaration().Daily,
		})
		putOff(&st, trigger, resetsAt)
		// Recorded as an outcome so the history and the digest can say why a
		// reconcile that was due did not happen. Deliberately not a failure:
		// finish() would count it against the breaker, and an objective that
		// ran out of money has not misbehaved.
		deferred := reconcile.Outcome{
			ID:            newOutcomeID(),
			ObjectiveID:   obj.ID,
			TwinID:        obj.TwinID,
			Trigger:       trigger,
			Drift:         drift,
			Autonomy:      level,
			CriteriaMet:   st.CriteriaMet,
			Deferred:      "budget_exhausted",
			DeferredUntil: resetsAt,
			StartedAt:     started,
			EndedAt:       s.now(),
		}
		s.noteBlockers(&st, deferred, coreloop.State{}, nil)
		return s.finish(ctx, &st, obj, cadence, deferred, nil)
	}

	// The provider's quota, held the same way as a spent budget (Phase 53
	// step 4).
	held, over := s.quotaDeferral(ctx, obj, started)
	s.askAboutQuota(ctx, obj, held, started)
	if over {
		resetsAt := *held.window.ResetsAt
		s.publish(ctx, event.TypeReconcileDeferred, obj, map[string]any{
			"reason":    held.reason,
			"resets_at": resetsAt,
			"window":    held.window.Name,
		})
		st.NextDueAt = nilOrTime(resetsAt)
		st.NextReconcileAt = nilOrTime(resetsAt)
		st.Phase = reconcile.PhaseIdle
		deferred := reconcile.Outcome{
			ID:            newOutcomeID(),
			ObjectiveID:   obj.ID,
			TwinID:        obj.TwinID,
			Trigger:       trigger,
			Drift:         drift,
			Autonomy:      level,
			CriteriaMet:   st.CriteriaMet,
			Deferred:      held.reason,
			DeferredUntil: resetsAt,
			StartedAt:     started,
			EndedAt:       s.now(),
		}
		s.saveAudit(ctx, obj, storage.ToolEventQuotaDeferral, held.reason, held.audit(obj.Priority))
		s.noteBlockers(&st, deferred, coreloop.State{}, nil)
		return s.finish(ctx, &st, obj, cadence, deferred, nil)
	}

	return s.reconcileNow(ctx, &st, obj, decl, level, cadence, trigger, drift, fp, started)
}

// putOff re-arms a pass that may not run before until. A drift keeps its cause
// (EB-019): only the due time moves and the reconcile slot stays the cadence's,
// so the tick at until senses again and runs under drift if the change is still
// there. On the budget's path, finish's reschedule recomputes that same slot.
func putOff(st *reconcile.State, trigger reconcile.Trigger, until time.Time) {
	st.NextDueAt = nilOrTime(until)
	if trigger != reconcile.TriggerDrift {
		st.NextReconcileAt = nilOrTime(until)
	}
	st.Phase = reconcile.PhaseIdle
}

// reconcileNow is the expensive half: start a loop under the objective's
// earned authority, wait for it to finish or escalate, and fold the answer
// back into the state.
func (s *Service) reconcileNow(
	ctx context.Context,
	st *reconcile.State,
	obj objective.Objective,
	decl objective.Autonomy,
	level objective.AutonomyLevel,
	cadence objective.Cadence,
	trigger reconcile.Trigger,
	drift reconcile.Drift,
	fp reconcile.Fingerprint,
	started time.Time,
) error {
	twin, _ := s.store.GetTwin(ctx, obj.TwinID)

	// The one place autonomy becomes enforcement. The definition the loop
	// would have chosen for itself, with its bounds rewritten to what this
	// objective has earned — and then the loop enforces those bounds through
	// the decide step it has always used.
	def := featureloop.SelectAgent(s.domReg, obj, coreagent.Definition{})
	// The template's action limits narrow the agent's (Phase 40 step 2). No
	// template, or one no pack declares any more, adds none.
	tmpl, _ := featureloop.FindTemplate(s.domReg, obj.TemplateID)
	def.Authority = effectiveAuthority(def, tmpl, level)

	st.Phase = reconcile.PhaseReconciling
	st.LastTrigger = trigger
	_ = s.store.SaveReconcileState(ctx, *st)

	s.publish(ctx, event.TypeReconcileStarted, obj, map[string]any{
		"trigger":  string(trigger),
		"autonomy": string(level),
		"drift":    drift.Changed,
	})

	outcome := reconcile.Outcome{
		ID:          newOutcomeID(),
		ObjectiveID: obj.ID,
		TwinID:      obj.TwinID,
		Trigger:     trigger,
		Drift:       drift,
		Autonomy:    level,
		CriteriaMet: st.CriteriaMet,
		StartedAt:   started,
	}

	releaseFromMain(st, fp)
	s.takeUpResolved(ctx, st, obj, fp)
	limit, window := blockerLimits(tmpl)
	brief := unblockBrief(st.Blockers, tmpl, fp.ReportOnly, limit)
	if brief != nil {
		brief.Recalled = s.recalledRemedies(ctx, def.ID, brief.Kind)
		// An unmergeable_pr blocker's subject is the ref; the pass posts
		// its diagnosis on the open proposal whose head that ref is.
		if brief.Kind == string(reconcile.BlockerUnmergeable) {
			brief.Proposal = fp.Proposals[brief.Subject]
		}
	}

	res, err := s.loops.Run(ctx, coreloop.Request{
		Objective: obj,
		Twin:      twin,
		Agent:     def,
		MaxIter:   obj.MaxIterations,
		// Beside the bounds it produced, so the audit rows the loop writes can
		// name the rung without the loop working it back out of the bounds.
		AutonomyRung: level,
		Resume:       s.resumeBrief(ctx, obj),
		Unblock:      brief,
		SetAside:     setAsideBrief(st.Blockers),
		Held:         s.heldBrief(ctx, obj),
	})
	if p, stopped := stoppedBy(ctx); stopped {
		outcome.LoopID = res.LoopID
		return s.finishStopped(ctx, st, obj, cadence, outcome, p)
	}
	if err != nil {
		outcome.Error = err.Error()
		outcome.EndedAt = s.now()
		return s.finish(ctx, st, obj, cadence, outcome, &fp)
	}
	outcome.LoopID = res.LoopID

	final, escalated := s.awaitLoop(ctx, res.LoopID, obj.ID)
	if p, stopped := stoppedBy(ctx); stopped {
		// Checked before the loop's row: a loop that honoured the cancel
		// ends failed with the context's error, and that is not a failure.
		return s.finishStopped(ctx, st, obj, cadence, outcome, p)
	}
	outcome.EndedAt = s.now()
	outcome.CriteriaMet = final.CriteriaMet
	outcome.CheckpointID = final.CheckpointID
	outcome.Escalated = escalated
	outcome.ReadThirdParty = res.ReadThirdParty || final.ReadThirdParty

	switch {
	case escalated:
		// Let go. A reconcile that stopped to ask a human could be waiting
		// for days, and a supervisor sitting on it would hold a lease and a
		// concurrency slot for all of them — starving every other standing
		// objective on the deployment to babysit one question.
		st.ActiveLoopID = res.LoopID
		st.Phase = reconcile.PhaseWaiting
	case final.Outcome == coreloop.RunWaitingForQuota:
		// The coding agent's provider refused for quota and the loop stopped
		// spending at once (Phase 40 step 8). Checked before the text match
		// below, which the refusal's text would also satisfy: the named
		// outcome decides. Filed like a spent budget, until the quota
		// returns where the provider said when, and with no time where it
		// did not; the cadence decides then.
		outcome.Deferred = outcomeWaitingForQuota
		if final.RetryAfter > 0 {
			outcome.DeferredUntil = outcome.EndedAt.Add(final.RetryAfter)
		}
		payload := map[string]any{
			"reason":  outcomeWaitingForQuota,
			"loop_id": res.LoopID,
		}
		if !outcome.DeferredUntil.IsZero() {
			payload["resets_at"] = outcome.DeferredUntil
		}
		s.publish(ctx, event.TypeReconcileDeferred, obj, payload)
	case final.Status == objective.StatusFailed && strings.Contains(final.Error, coreerrors.ErrProviderRateLimited.Error()):
		// The model provider refused, twice, and the loop ended rather than
		// plan from it (Phase 36). Filed like a spent budget: nothing here
		// misbehaved, so it is not a failure. Deferred until the reset where
		// the provider named one (EB-012); with none, the cadence decides
		// when the next pass runs.
		outcome.Deferred = "provider_rate_limited"
		payload := map[string]any{
			"reason":  "provider_rate_limited",
			"detail":  final.Error,
			"loop_id": res.LoopID,
		}
		if final.RetryAfter > 0 {
			outcome.DeferredUntil = outcome.EndedAt.Add(final.RetryAfter)
			payload["resets_at"] = outcome.DeferredUntil
		}
		s.publish(ctx, event.TypeReconcileDeferred, obj, payload)
	case final.Outcome == coreloop.RunRefusedByBounds:
		// The bounds refused the plan and the loop ended rather than act
		// outside them (Phase 40 step 7). That is the bounds working, not
		// the stream failing, so it is named and not filed as an error.
		outcome.Ending = string(coreloop.RunRefusedByBounds)
	case s.spentPassAllowance(ctx, tmpl, outcome, final):
		// Items still wait only because one pass may not reach them all
		// (EB-029): named, so the breaker does not count it.
		outcome.Ending = endingPassAllowanceSpent
	case inconclusivePass(final):
		// Checked before failure: the loop ends failed when it cannot
		// complete, and one that could not settle a required criterion has not
		// failed at the work.
		outcome.Inconclusive = true
	case final.Status == objective.StatusFailed:
		outcome.Error = failureReason(final)
	default:
		outcome.Converged = metRequired(final)
	}
	// Only a pass whose loop ran to its end settled anything. An escalated
	// loop is still waiting on a person, and a deferred one never planned, so
	// whatever its row holds is not this pass's answer.
	if !escalated && outcome.Deferred == "" {
		outcome.Criteria = criterionPasses(final.Criteria, outcome.EndedAt)
	}
	if !escalated && final.BoundsViolation != nil {
		s.block(ctx, st, obj, *final.BoundsViolation)
	}
	answered := fp
	answered.Unmergeable = s.answeredRefs(ctx, obj, fp.Unmergeable)
	if fp.WaitingDrafts != nil {
		answered.WaitingDrafts = map[string]string{}
		for _, ref := range s.answeredRefs(ctx, obj, slices.Sorted(maps.Keys(fp.WaitingDrafts))) {
			answered.WaitingDrafts[ref] = fp.WaitingDrafts[ref]
		}
	}
	cleared := s.noteBlockers(st, outcome, final, &answered)
	handed := noteRecurrence(st, cleared, window, outcome.EndedAt)
	// Whatever the loop ended with: what waits is the world's state, not the
	// pass's.
	handed = noteWaitingDrafts(st, &answered, outcome.EndedAt) || handed
	if attempted := s.noteAttempt(ctx, st, outcome, final, brief); attempted != nil {
		b := *attempted
		// A failed diagnose-and-fix pass counts toward the blocker's attempts
		// and not toward the circuit breaker (Phase 40 step 14c): it ends by
		// name, so finish moves no failure counter for it. A pass that made no
		// diagnosis (its planner returned none) did not diagnose anything, and
		// stays a failure the breaker counts.
		if outcome.Failed() && outcome.Ending == "" && final.Diagnosis != "" {
			outcome.Ending = endingBlockerAttemptFailed
			outcome.Error = ""
		}
		if b.Attempts >= limit {
			// The ref's own failure spent them: its clear is evidence again.
			attempted.FailedOnMain = false
			handed = handOverSpent(st, b, outcome.EndedAt) || handed
			s.setAsideOrStop(ctx, st, obj, tmpl, answered, attempted)
		}
	}
	if !escalated && outcome.Deferred == "" {
		handed = s.handOverFailsOnMain(ctx, st, obj, tmpl, answered, outcome.EndedAt) || handed
	}
	if !escalated && outcome.Deferred == "" && !st.Paused {
		s.stopOnSetAside(ctx, st, obj, tmpl, answered, outcome.EndedAt)
	}
	if !escalated && outcome.Deferred == "" && !st.Paused {
		s.stopOnSpent(ctx, st, obj, tmpl, answered, outcome.EndedAt)
	}
	s.keepConfirmedRemedy(ctx, st, def.ID, brief, final.Remedy)
	err = s.finish(ctx, st, obj, cadence, outcome, &fp)
	if err == nil && handed {
		s.wakeHandoverTakers(ctx, obj)
	}
	return err
}

// resumeBrief is what the pass after a cut-off one is given (Phase 40 step
// 9a): the commits already on the stream's ref and the criteria the cut-off
// loop had not settled as met. Nil unless the stream's latest pass ended
// waiting_for_quota or interrupted_by_restart; any other ending starts clean.
// Passes the provider's quota held since ran no loop and are looked past.
func (s *Service) resumeBrief(ctx context.Context, obj objective.Objective) *coreloop.Resume {
	_, last, err := s.passesBefore(ctx, obj.ID)
	if err != nil || len(last) == 0 {
		return nil
	}
	// The latest pass; outcomes that share its start (a restart's cut-off pass
	// is recorded at the instant the supervisor finds it) are ordered by
	// nothing, so the cut-off one among them is the latest.
	var prev reconcile.Outcome
	cutOff := false
	for _, o := range last {
		if !o.StartedAt.Equal(last[0].StartedAt) {
			break
		}
		if o.Deferred == outcomeWaitingForQuota || o.Ending == string(coreloop.RunInterruptedByRestart) {
			prev, cutOff = o, true
			break
		}
	}
	if !cutOff {
		return nil
	}
	resume := &coreloop.Resume{}
	if prev.LoopID != "" {
		if ls, lerr := s.store.GetLoopState(ctx, prev.LoopID); lerr == nil {
			for _, c := range ls.Criteria {
				if c.State != objective.CriterionMet {
					resume.Unsettled = append(resume.Unsettled, c.ID)
				}
			}
		}
	}
	if s.refCommits == nil {
		resume.CommitsUnreadable = "no reader for the stream's ref is configured"
		return resume
	}
	ref, commits, rerr := s.refCommits(withCutLoop(ctx, prev.LoopID), obj)
	resume.Ref = ref
	if rerr != nil {
		resume.CommitsUnreadable = rerr.Error()
		return resume
	}
	resume.Commits = commits
	return resume
}

// outcomeStopped is the reason a pass records when a pause cancelled it in
// flight (Phase 37 step 1). Filed like provider_rate_limited, as a reason that
// is not a failure.
const outcomeStopped = "stopped"

// outcomeWaitingForQuota is the deferral a pass records when its loop ended
// waiting_for_quota (Phase 40 step 8): the loop's outcome string, as Ending
// is for step 7's endings.
const outcomeWaitingForQuota = string(coreloop.RunWaitingForQuota)

// endingBlockerAttemptFailed is the ending of a diagnose-and-fix pass that
// read its blocker's signal still raised (Phase 40 step 14c): an attempt on
// the blocker, counted there, and not a failure for the breaker.
const endingBlockerAttemptFailed = "blocker_attempt_failed"

// stopPrincipal is who the loop service records as having stopped a pass's
// loop: the supervisor that carried the pause out. The person who paused is on
// the pause's own audit row, which names this loop, so this stop adds no row
// of its own (Phase 37 step 5).
const stopPrincipal = "reconcile"

// finishStopped files a pass a pause cancelled. The pass's context is done, so
// the record is written on one that is not; the pause is re-applied from the
// cancel's cause, because st was read before the pause and saving it as it is
// would undo the pause.
//
// The pass's loop is stopped too (Phase 37 step 3): the loop service runs each
// loop on a context only its own Stop cancels, so the pass's cancel alone
// leaves it running. Pause stored the paused state before it cancelled, so a
// Stop that fails only leaves the loop to end on its own; it is logged and the
// pass is filed all the same.
func (s *Service) finishStopped(
	ctx context.Context,
	st *reconcile.State,
	obj objective.Objective,
	cadence objective.Cadence,
	outcome reconcile.Outcome,
	p *pausedInFlight,
) error {
	ctx = context.WithoutCancel(ctx)
	reason := p.reason
	p.loopID = outcome.LoopID
	if outcome.LoopID != "" {
		stopped, err := s.loops.Stop(ctx, outcome.LoopID, stopPrincipal, reason)
		switch {
		case err != nil:
			slog.Warn("could not stop the loop of a paused reconcile",
				"objective", obj.ID, "loop", outcome.LoopID, "error", err)
		case stopped.Found == featureloop.StopFoundRunning:
			// What the loop had done, for the pause's row (Phase 37 step 5).
			p.stopped = &stopped
		}
	}
	outcome.Deferred = outcomeStopped
	outcome.EndedAt = s.now()
	st.Paused = true
	st.PausedReason = reason
	dropStoppedMarks(st)
	// The pause stored these before it cancelled the pass; this copy of the
	// state predates them.
	pausedAt := s.now()
	st.PausedBy, st.PausedAt = p.principal, &pausedAt
	st.Phase = reconcile.PhasePaused
	s.publish(ctx, event.TypeReconcileDeferred, obj, map[string]any{
		"reason":  outcomeStopped,
		"loop_id": outcome.LoopID,
	})
	return s.finish(ctx, st, obj, cadence, outcome, nil)
}

// criterionPasses records each criterion state a loop settled with the time of
// the pass, for sustain to read later.
func criterionPasses(criteria []objective.Criterion, at time.Time) []objective.CriterionPass {
	if len(criteria) == 0 {
		return nil
	}
	passes := make([]objective.CriterionPass, len(criteria))
	for i, c := range criteria {
		passes[i] = objective.CriterionPass{CriterionID: c.ID, At: at, State: c.State, Reason: c.Reason}
	}
	return passes
}

// sustainHistoryLimit bounds how many recorded passes a sustain evaluation
// reads, as the report does.
const sustainHistoryLimit = 2000

// evaluateSustain settles the sustain state of every criterion the objective
// declares one for, over the objective's recorded passes. It sits beside
// ScoreStreak and moves nothing the breaker or the stall detector read.
//
// A history it cannot read leaves each sustained criterion inconclusive,
// no_data, rather than keeping a state that is no longer known to hold
// (AGENTS.md rule 10).
func (s *Service) evaluateSustain(ctx context.Context, st *reconcile.State, obj objective.Objective, now time.Time) {
	var sustained []objective.Criterion
	for _, c := range obj.SuccessCriteria {
		if c.Sustain != nil {
			sustained = append(sustained, c)
		}
	}
	if len(sustained) == 0 {
		st.Sustain = nil
		return
	}

	history, err := s.store.ListReconcileOutcomes(ctx, obj.ID, sustainHistoryLimit)
	if err != nil {
		slog.Warn("could not read reconcile history for sustain",
			"objective", string(obj.ID), "error", err)
	}

	out := make([]reconcile.CriterionSustain, 0, len(sustained))
	for _, c := range sustained {
		entry := reconcile.CriterionSustain{CriterionID: c.ID}
		// A person's change through the API restarts the window, recorded
		// on the criterion as SustainSince; zero is never restarted.
		var since time.Time
		if c.SustainSince != nil {
			since = *c.SustainSince
		}
		if window, werr := objective.ParseWindow(c.Sustain.Window); werr == nil {
			entry.WindowStart = now.Add(-window)
			if since.After(entry.WindowStart) {
				entry.WindowStart = since
			}
		}
		if err != nil {
			entry.State, entry.Reason = objective.CriterionInconclusive, objective.ReasonNoData
			out = append(out, entry)
			continue
		}
		var passes []objective.CriterionPass
		for _, o := range history {
			for _, p := range o.Criteria {
				if p.CriterionID == c.ID {
					passes = append(passes, p)
				}
			}
		}
		r := c.Sustain.Evaluate(passes, now, since)
		entry.State, entry.Reason = r.State, r.Reason
		entry.Settled, entry.NotMet = r.Settled, r.NotMet
		entry.BudgetLeft, entry.Latest = r.BudgetLeft, r.Latest
		out = append(out, entry)
	}
	st.Sustain = out
}

// awaitLoop waits for a loop to finish or to stop at a checkpoint, renewing
// the lease as it goes.
//
// It watches the persisted loop state rather than holding a channel, because
// the row is the thing that survives this process. Polling is honest here: a
// reconcile lasts minutes to hours, so a two-second poll is a rounding error
// against it, and it buys a wait that a restart can simply redo. The same
// ticker renews the lease, so a reconcile that is making progress keeps its
// claim alive by the very act of watching itself.
func (s *Service) awaitLoop(ctx context.Context, loopID string, objID objective.ObjectiveID) (coreloop.State, bool) {
	ticker := time.NewTicker(s.cfg.LoopPoll)
	defer ticker.Stop()

	// The displacement check below cannot rescue a wedged watch on its own:
	// this pass renews its own lease on every tick, so it can never be
	// displaced by anybody. The deadline is what stops a loop whose goroutine
	// died from holding a concurrency slot until the process restarts.
	deadline := s.now().Add(s.cfg.MaxLoopWait)

	var last coreloop.State
	for {
		select {
		case <-ctx.Done():
			return last, false
		case <-ticker.C:
			if s.now().After(deadline) {
				slog.Warn("gave up watching a reconcile loop",
					"objective", string(objID), "loop", loopID,
					"waited", s.cfg.MaxLoopWait.String())
				// Let go the same way an escalation does: the objective
				// keeps ActiveLoopID, so a later pass settles it if it ever
				// finishes, and the slot is freed meanwhile.
				return last, true
			}
			ls, err := s.store.GetLoopState(ctx, loopID)
			if err != nil {
				continue
			}
			last = ls
			if ls.Completed {
				return ls, false
			}
			if ls.Paused {
				return ls, true
			}
			now := s.now()
			if ok, err := s.store.RenewReconcileLease(ctx, objID, s.holder, now, now.Add(s.cfg.LeaseTTL)); err == nil && !ok {
				// Displaced. Somebody else owns this objective now, and
				// continuing to write its state would be two supervisors
				// disagreeing about one row.
				return last, false
			}
		}
	}
}

// settleActiveLoop folds in a loop that a previous pass left running.
//
// Returns whether the objective is free to be worked on again, and whether the
// loop that just settled reached its criteria. A loop still waiting on a human
// is not free, and neither is one still executing.
//
// The caller needs the second answer because a loop that converged while the
// supervisor was away converged against the world as it stands now. Its
// baseline has to move with it, and only the caller holds the fresh
// fingerprint to move it to.
func (s *Service) settleActiveLoop(ctx context.Context, st *reconcile.State, obj objective.Objective, decl objective.Autonomy) (done, converged, rerun bool, err error) {
	ls, err := s.store.GetLoopState(ctx, st.ActiveLoopID)
	if err != nil {
		// The row is gone — a pruned database, or a loop that never
		// persisted. Nothing to wait for.
		st.ActiveLoopID = ""
		return true, false, false, nil
	}
	if !ls.Completed {
		if ls.Paused {
			st.Phase = reconcile.PhaseWaiting
			return false, false, false, nil
		}
		st.Phase = reconcile.PhaseReconciling
		return false, false, false, nil
	}

	// A restart ended it at boot (Phase 40 step 4). The pass it belonged to
	// never finished, so nothing about it is a clean run, a rejection or a
	// failure; the stream is free, and the caller runs that pass again.
	//
	// The cut-off pass is recorded once, by name (Phase 40 step 7), so the
	// history and the digest can say a restart ended it. It goes straight to
	// the store rather than through finish: no counter moves for it, and the
	// pass run again next is the one that schedules the stream. Its times
	// are when the supervisor found it ended, the only time it knows.
	if ls.Outcome == coreloop.RunInterruptedByRestart {
		now := s.now()
		cutOff := reconcile.Outcome{
			ID:           newOutcomeID(),
			ObjectiveID:  obj.ID,
			TwinID:       obj.TwinID,
			Trigger:      st.LastTrigger,
			LoopID:       ls.LoopID,
			Autonomy:     st.EffectiveAutonomy(decl),
			CriteriaMet:  st.CriteriaMet,
			CheckpointID: ls.CheckpointID,
			Ending:       string(coreloop.RunInterruptedByRestart),
			StartedAt:    now,
			EndedAt:      now,
		}
		if err := s.store.SaveReconcileOutcome(ctx, cutOff); err != nil {
			return false, false, false, fmt.Errorf("record the pass a restart cut off: %w", err)
		}
		st.ActiveLoopID = ""
		st.Phase = reconcile.PhaseIdle
		return true, false, true, nil
	}

	// The human answered and the loop ran on to its end. What they answered
	// is the part that matters for trust: a rejection is the strongest signal
	// the system gets that it was about to do the wrong thing.
	choice := ""
	if ls.CheckpointID != "" {
		if cp, cerr := s.store.GetCheckpoint(ctx, ls.CheckpointID); cerr == nil && cp.Decision != nil {
			choice = cp.Decision.Choice
		}
	}
	rejected := choice == "reject"

	now := s.now()
	s.recordEscalatedEnd(ctx, obj, ls, choice, now)
	st.ActiveLoopID = ""
	st.Phase = reconcile.PhaseIdle
	st.LastReconciledAt = &now
	st.CriteriaMet = ls.CriteriaMet

	if rejected {
		s.applyDemotion(ctx, st, obj, decl, "checkpoint_rejected")
		st.CleanRuns = 0
		return true, false, false, s.store.SaveReconcileState(ctx, *st)
	}

	// The escalated pass recorded no criteria, so what the approved loop went
	// on to meet is read here, or its blocker outlives the fix.
	converged = metRequired(ls)
	tmpl, _ := featureloop.FindTemplate(s.domReg, obj.TemplateID)
	_, window := blockerLimits(tmpl)
	handed := noteRecurrence(st, clearMetCriteria(st, ls.Criteria, converged, now), window, now)

	if converged {
		st.LastConvergedAt = &now
		st.ScoreStreak = 0
		s.applyCleanRun(ctx, st, obj, decl, ls.LoopID, ls.ReadThirdParty)
		_ = s.store.UpdateObjectiveStatus(ctx, obj.ID, objective.StatusConverged)
	}
	err = s.store.SaveReconcileState(ctx, *st)
	if err == nil && handed {
		s.wakeHandoverTakers(ctx, obj)
	}
	return true, converged, false, err
}

// recordEscalatedEnd writes how a loop ended onto the row of the pass that
// escalated it (EB-013), which until then holds the score from before any work.
// It is history only and moves no counter, so a row that cannot be read or
// saved is logged and the stream goes on.
func (s *Service) recordEscalatedEnd(
	ctx context.Context,
	obj objective.Objective,
	ls coreloop.State,
	choice string,
	now time.Time,
) {
	// The stream records no further pass while it holds a loop, so the row is
	// among the newest.
	history, err := s.store.ListReconcileOutcomes(ctx, obj.ID, 50)
	if err != nil {
		slog.Warn("could not read the history of an escalated pass",
			"objective", string(obj.ID), "loop", ls.LoopID, "error", err)
		return
	}
	for _, o := range history {
		if o.LoopID != ls.LoopID || !o.Escalated {
			continue
		}
		// Until now ended_at has held when the pass escalated; keep that time
		// before it is overwritten.
		if o.EscalatedAt == nil {
			at := o.EndedAt
			o.EscalatedAt = &at
		}
		o.CriteriaMet = ls.CriteriaMet
		o.Converged = metRequired(ls)
		// A loop can stop at more than one checkpoint and then holds the last,
		// so the row takes the one this choice answered.
		if choice != "" {
			o.CheckpointID, o.Decision = ls.CheckpointID, choice
		}
		o.EndedAt = now
		if err := s.store.SaveReconcileOutcome(ctx, o); err != nil {
			slog.Warn("could not record how an escalated pass ended",
				"objective", string(obj.ID), "loop", ls.LoopID, "error", err)
		}
		return
	}
	slog.Warn("no history row for an escalated pass",
		"objective", string(obj.ID), "loop", ls.LoopID)
}

// finish records the pass, moves the counters, and re-arms the schedule. It is
// the single exit from a pass, so every path that can leave an objective
// unscheduled has to go through the place that schedules it.
func (s *Service) finish(
	ctx context.Context,
	st *reconcile.State,
	obj objective.Objective,
	cadence objective.Cadence,
	outcome reconcile.Outcome,
	fp *reconcile.Fingerprint,
) error {
	now := s.now()
	decl := obj.AutonomyDeclaration()
	s.noteQuota(ctx, outcome, now)

	// The score this pass has to beat, captured before st.CriteriaMet is
	// overwritten below. Comparing the outcome against the field it was just
	// written into compares a value with itself, which is always "no
	// improvement" — and stalls objectives that are converging nicely.
	previousScore := st.CriteriaMet

	st.LastOutcomeID = outcome.ID
	st.CriteriaMet = outcome.CriteriaMet
	if outcome.Trigger != "" {
		st.LastTrigger = outcome.Trigger
	}

	// A pass that a bounds violation or a person stopped keeps the phase that
	// paused it, whatever the pass itself ended with.
	phase := st.Phase
	spent := outcome.Ending == endingPassAllowanceSpent

	switch {
	// Failure is tested before the sense-only case, and the order matters: a
	// loop that could not be *started* never gets a loop ID, so asking "was
	// there a loop" first would file a broken objective as a quiet one and
	// leave the circuit breaker at zero forever.
	case outcome.Failed():
		st.ConsecutiveFailures++
		st.LastError = outcome.Error
		st.CleanRuns = 0
		st.Phase = reconcile.PhaseIdle
		st.LastReconciledAt = &now
		if decl.DemoteOnFailure {
			s.applyDemotion(ctx, st, obj, decl, "reconcile_failed")
		}
		s.publish(ctx, event.TypeReconcileFailed, obj, map[string]any{
			"error":                outcome.Error,
			"consecutive_failures": st.ConsecutiveFailures,
		})

	case outcome.Deferred == outcomeStopped:
		// Stopped by a pause: not a failure for the breaker or for
		// autonomy, and no counter moves. The phase stays paused, as
		// finishStopped set it; the attempt still dates the cadence.
		st.LastReconciledAt = &now

	case outcome.LoopID == "":
		// A sense-only pass changes no counters. It is a look, not an
		// attempt, and counting looks as attempts would trip the stall
		// detector on an objective that is simply quiet.
		st.Phase = reconcile.PhaseIdle

	case outcome.Deferred != "":
		// A loop the provider refused never planned, so it is neither a
		// failure for the breaker nor a stall, and no counter moves. It was
		// an attempt, though: the cadence measures from it, or with no
		// DeferredUntil to floor it the objective would be due again on
		// the next tick and ask the refusing provider every thirty seconds.
		st.Phase = reconcile.PhaseIdle
		st.LastReconciledAt = &now

	case outcome.Escalated:
		// Neither a success nor a failure: the loop did exactly what a
		// bounded agent should do. The counters wait for the human.
		st.LastError = ""
		st.LastReconciledAt = &now

	case spent:
		// Progress (EB-029): the failures and flat scores before it are no
		// longer in a row. It met nothing, so it is no clean run.
		st.ConsecutiveFailures = 0
		st.ScoreStreak = 0
		st.LastError = ""
		st.LastReconciledAt = &now
		st.Phase = reconcile.PhaseIdle

	case outcome.Ending != "":
		// A loop its bounds refused (Phase 40 step 7) ended by name: the
		// breaker does not count it, and it is not a clean run either, so
		// no counter moves.
		st.LastError = ""
		st.LastReconciledAt = &now
		st.Phase = reconcile.PhaseIdle

	case outcome.Inconclusive:
		// Neither either: a required criterion could not be settled, so
		// nothing is known about the work. The failure count stays where it
		// was — a verifier that is down must not trip the breaker on work
		// that may well be done — and so does the stall count.
		st.LastError = ""
		st.LastReconciledAt = &now
		st.Phase = reconcile.PhaseIdle

	default:
		st.ConsecutiveFailures = 0
		st.LastError = ""
		st.LastReconciledAt = &now
		st.Phase = reconcile.PhaseIdle

		if outcome.Converged {
			// The fingerprint is recorded at the moment of convergence,
			// not at the moment of observation. Drift then means "moved
			// since it was last right", which is the question worth
			// asking.
			if fp != nil {
				st.Converged = *fp
				st.Converged.TakenAt = now
				// What the pass itself did to the world (a proposal it
				// opened) is part of what it converged on; read again, or the
				// next tick sees its own work as drift and plans against an
				// item only a merge can finish (Phase 40 step 13). A world
				// that cannot be read now keeps the pre-pass baseline.
				if again := fingerprint(ctx, s.envsFor(ctx, obj)); again.SHA != "" {
					st.Converged = again
					st.Converged.TakenAt = now
				}
			}
			st.LastConvergedAt = &now
			st.ScoreStreak = 0
			s.applyCleanRun(ctx, st, obj, decl, outcome.LoopID, outcome.ReadThirdParty)
			if !st.Paused {
				_ = s.store.UpdateObjectiveStatus(ctx, obj.ID, objective.StatusConverged)
			}
			s.publish(ctx, event.TypeConverged, obj, map[string]any{
				"criteria_met": outcome.CriteriaMet,
				"fingerprint":  st.Converged.SHA,
			})
		} else if outcome.CriteriaMet <= previousScore {
			st.ScoreStreak++
		} else {
			st.ScoreStreak = 0
		}
	}

	if st.Paused {
		st.Phase = phase
	}

	if err := s.store.SaveReconcileOutcome(ctx, outcome); err != nil {
		return fmt.Errorf("record outcome: %w", err)
	}
	// Read, never sensed: only a pass that settled criteria moves sustain,
	// and a change in it is not drift (sense.go stays the only trigger).
	if len(outcome.Criteria) > 0 {
		s.evaluateSustain(ctx, st, obj, outcome.EndedAt)
	}

	// A stopped pass is already paused by a person, and a blocked one by a
	// bounds violation; the breaker must not replace that reason with its own.
	if !st.Paused && s.trip(ctx, st, obj) {
		return s.store.SaveReconcileState(ctx, *st)
	}

	var retryAt time.Time
	if st.ConsecutiveFailures > 0 {
		retryAt = now.Add(backoff(st.ConsecutiveFailures, s.cfg.MaxBackoff))
	}
	// A deferral sets a floor the cadence must not schedule over: without it,
	// reschedule would recompute the next due time from the cadence alone and
	// an objective deferred until midnight would be due again in an hour,
	// re-reading the ledger every hour to rediscover it is still out of money.
	if !outcome.DeferredUntil.IsZero() && outcome.DeferredUntil.After(retryAt) {
		retryAt = outcome.DeferredUntil
	}
	s.reschedule(st, cadence, retryAt)
	// What the pass never reached is waiting now (EB-029). The next pass still
	// meets the floor, the quiet hours, the budget and the quota hold.
	if spent && !st.Paused {
		st.NextReconcileAt, st.NextDueAt = &now, &now
	}
	// A pass the quota held is next reconciled at the reset, not at the
	// cadence's slot that reschedule just computed, and is due then even when
	// that slot is later. With no time from the provider there is none to set.
	switch outcome.Deferred {
	case outcomeWaitingForQuota, reconcile.DeferredQuotaReserved, reconcile.DeferredQuotaWindowFull:
		if !outcome.DeferredUntil.IsZero() {
			st.NextReconcileAt = nilOrTime(outcome.DeferredUntil)
			st.NextDueAt = nilOrTime(retryAt)
		}
	}
	s.recheckHeldLoop(st, now)
	return s.store.SaveReconcileState(ctx, *st)
}

// recheckHeldLoop brings the next pass forward to one lease from now while the
// stream holds a loop it let go of. That pass only reads the loop's row, so it
// costs no tokens, and it is how a loop a restart ended (Phase 40 step 4) has
// its pass re-run within minutes instead of at the next cadence.
func (s *Service) recheckHeldLoop(st *reconcile.State, now time.Time) {
	if st.ActiveLoopID == "" {
		return
	}
	at := now.Add(s.cfg.LeaseTTL)
	if st.NextDueAt == nil || at.Before(*st.NextDueAt) {
		st.NextDueAt = &at
	}
}

// trip is the circuit breaker and the stall detector, which are the same
// decision reached two ways: this objective should stop costing money until a
// person looks at it.
//
// Both raise a checkpoint rather than only setting a flag. An objective that
// went quiet with no explanation is indistinguishable from one that is
// converged and content, and that is the failure mode worth spending a
// checkpoint to avoid.
func (s *Service) trip(ctx context.Context, st *reconcile.State, obj objective.Objective) bool {
	var reason, summary string
	switch {
	case st.ConsecutiveFailures >= s.cfg.BreakerFailures:
		reason = "reconcile_circuit_breaker"
		summary = fmt.Sprintf("%d consecutive failed reconciles; last error: %s",
			st.ConsecutiveFailures, st.LastError)
	case st.ScoreStreak >= s.cfg.StallReconciles:
		reason = "reconcile_stalled"
		summary = fmt.Sprintf("%d reconciles without improving the criteria score (holding at %.2f)",
			st.ScoreStreak, st.CriteriaMet)
	default:
		return false
	}

	pausedAt := s.now()
	st.Paused = true
	st.PausedReason = summary
	dropStoppedMarks(st)
	st.PausedBy, st.PausedAt = "", &pausedAt
	st.Phase = reconcile.PhasePaused
	st.NextDueAt = nil

	if s.cpSvc != nil {
		_, _ = s.cpSvc.Create(ctx, obj.ID, obj.TwinID, reason, summary,
			[]string{"resume", "pause", "investigate"}, featurecp.CreateOptions{})
	}
	s.publish(ctx, event.TypeObjectiveSuspended, obj, map[string]any{
		"reason":  reason,
		"summary": summary,
	})
	return true
}

// block takes a stream out of rotation after one of its actions did something
// outside its declared bounds, such as a push to a ref it never named (Phase
// 40 step 3). The objective moves to blocked and the pass's state to paused,
// so no further pass starts until the owner resumes it through Resume. The
// loop already wrote the bounds row when the action's result came back; this
// writes none of its own.
func (s *Service) block(ctx context.Context, st *reconcile.State, obj objective.Objective, v environment.BoundsViolation) {
	pausedAt := s.now()
	st.Paused = true
	st.PausedReason = v.Reason
	if st.PausedReason == "" {
		st.PausedReason = "an action went outside its declared bounds"
	}
	dropStoppedMarks(st)
	st.PausedBy, st.PausedAt = "", &pausedAt
	st.Phase = reconcile.PhasePaused
	st.NextDueAt = nil
	_ = s.store.UpdateObjectiveStatus(ctx, obj.ID, objective.StatusBlocked)
	s.publish(ctx, event.TypeObjectiveSuspended, obj, map[string]any{
		"reason":  "bounds_violation",
		"summary": st.PausedReason,
		"refs":    v.Refs,
	})
}

// applyCleanRun counts a reconcile nobody objected to and promotes if the
// declaration says that is now enough.
//
// A pass whose loop read third-party text does not count (Phase 46, ADR 021):
// an approval after text somebody outside wrote buys the approved action and
// nothing else. The streak is left where it is, neither grown nor reset, and
// an audit row says why the pass was not counted.
func (s *Service) applyCleanRun(ctx context.Context, st *reconcile.State, obj objective.Objective, decl objective.Autonomy, loopID string, readThirdParty bool) {
	if readThirdParty {
		s.saveAudit(ctx, obj, storage.ToolEventCleanRunWithheld, "read_third_party", map[string]any{
			"loop_id": loopID,
			"rung":    string(st.EffectiveAutonomy(decl)),
			"reason":  "read_third_party",
		})
		return
	}
	st.CleanRuns++
	current := st.EffectiveAutonomy(decl)
	next, moved := promote(decl, current, st.CleanRuns)
	if !moved {
		return
	}
	st.Autonomy = next
	st.CleanRuns = 0
	s.recordAutonomyChange(ctx, obj, current, next, "promoted_after_clean_runs")
}

func (s *Service) applyDemotion(ctx context.Context, st *reconcile.State, obj objective.Objective, decl objective.Autonomy, reason string) {
	current := st.EffectiveAutonomy(decl)
	next, moved := demote(decl, current)
	st.CleanRuns = 0
	if !moved {
		return
	}
	st.Autonomy = next
	s.recordAutonomyChange(ctx, obj, current, next, reason)
}

// recordAutonomyChange writes the movement to the audit log and the stream.
//
// A change in what Karakuri may do to the world without asking is a
// security-relevant event, so it gets its own audit row rather than being
// inferable from a reconcile outcome. Somebody reviewing why an agent acted
// unsupervised should find the moment it was allowed to, and who or what
// allowed it.
func (s *Service) recordAutonomyChange(ctx context.Context, obj objective.Objective, from, to objective.AutonomyLevel, reason string) {
	kind := storage.ToolEventPromotion
	if to.Rank() < from.Rank() {
		kind = storage.ToolEventDemotion
	}
	s.saveAudit(ctx, obj, kind, reason, map[string]any{
		"from":   string(from),
		"to":     string(to),
		"reason": reason,
	})
	s.publish(ctx, event.TypeAutonomyChanged, obj, map[string]any{
		"from":   string(from),
		"to":     string(to),
		"reason": reason,
	})
}

// effectiveCadence fills in the deployment-wide floor for an objective whose
// own declaration did not name one.
//
// Without this, reconcile.default_min_interval is a setting that reads as a
// guardrail and does nothing: schedule.Allowed only ever sees the cadence, and
// a cadence with no min_interval imposes no floor at all. An objective sensing
// every 30 seconds against a busy source would then drive a paid loop on
// every push, which is the exact thing the setting claims to prevent.
func (s *Service) effectiveCadence(c objective.Cadence) objective.Cadence {
	if c.MinIntervalDuration() <= 0 && s.cfg.DefaultMinInterval > 0 {
		c.MinInterval = s.cfg.DefaultMinInterval.String()
	}
	return c
}

// reschedule re-arms the due-wheel. A non-zero floor (a backoff, a lease we
// want to outlive) pushes the next attempt out without disturbing the cadence
// the operator declared.
func (s *Service) reschedule(st *reconcile.State, cadence objective.Cadence, notBefore time.Time) {
	now := s.now()
	plan, err := schedule.Next(cadence, s.reference(*st, now))
	if err != nil {
		// A cadence that will not parse should not silently stop the
		// objective; retry on the floor and let Validate complain where a
		// human is watching.
		if notBefore.IsZero() {
			notBefore = now.Add(s.cfg.DefaultMinInterval)
		}
		st.NextDueAt = nilOrTime(notBefore)
		return
	}
	applyPlan(st, plan)

	if !notBefore.IsZero() && (st.NextDueAt == nil || st.NextDueAt.Before(notBefore)) {
		st.NextDueAt = nilOrTime(notBefore)
	}
}

// backoff grows the gap after repeated failures and stops growing at the
// configured ceiling, so a long-broken objective still retries occasionally
// rather than effectively never.
func backoff(failures int, max time.Duration) time.Duration {
	if failures <= 0 {
		return 0
	}
	d := time.Minute
	for i := 1; i < failures && d < max; i++ {
		d *= 2
	}
	if d > max {
		d = max
	}
	return d
}

// failureReason explains a loop that ended failed. The loop state carries the
// status but not the cause, so a rejected checkpoint is named as such and
// everything else is reported as what it is: unexplained here, and explained
// in the audit log the loop already wrote.
// metRequired reports whether a finished loop met every required criterion. A
// loop that recorded no criterion states — one from before they existed —
// met them when its score reached 1.0, as it always did.
func metRequired(ls coreloop.State) bool {
	if len(ls.Criteria) == 0 {
		return ls.CriteriaMet >= 1.0
	}
	return objective.AllRequiredMet(ls.Criteria)
}

// inconclusivePass reports whether a loop that ran to its end left a required
// criterion inconclusive and none not_met. Only a required not_met is a failed
// pass; an errored run is a failure whatever its criteria say.
func inconclusivePass(ls coreloop.State) bool {
	if ls.Outcome == coreloop.RunErrored {
		return false
	}
	inconclusive := false
	for _, c := range ls.Criteria {
		if !c.IsRequired() {
			continue
		}
		switch c.State {
		case objective.CriterionNotMet:
			return false
		case objective.CriterionInconclusive:
			inconclusive = true
		}
	}
	return inconclusive
}

func failureReason(ls coreloop.State) string {
	if ls.CheckpointID != "" {
		return "loop ended failed after checkpoint " + ls.CheckpointID
	}
	return "loop ended without meeting its success criteria"
}

// raiseDriftCheckpoint tells a human about drift on an objective that is not
// trusted to do anything about it.
//
// The options are the ones watch mode offered, because this is what watch mode
// was: promote it into work, dismiss it, or go and look. What changed is that
// the watching now survives a restart — watch mode's ticker lived in the
// goroutine of a finished loop and died with the process.
func (s *Service) raiseDriftCheckpoint(ctx context.Context, obj objective.Objective, drift reconcile.Drift) {
	if s.cpSvc == nil {
		return
	}
	summary := fmt.Sprintf("drift on %v: %s → %s", drift.Environments, short(drift.From), short(drift.To))
	_, _ = s.cpSvc.Create(ctx, obj.ID, obj.TwinID, "environment_changed", summary,
		[]string{"promote", "dismiss", "investigate"}, featurecp.CreateOptions{})
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	if sha == "" {
		return "(none)"
	}
	return sha
}

// publish emits a supervisor event. ObjectiveID and TwinID are always set:
// they are what the global stream's filter classifies on, and an event naming
// neither would be unclassifiable and therefore withheld from everybody.
func (s *Service) publish(ctx context.Context, typ string, obj objective.Objective, payload map[string]any) {
	if s.hub == nil {
		return
	}
	s.hub.Publish(ctx, event.Event{
		Type:        typ,
		ObjectiveID: string(obj.ID),
		TwinID:      obj.TwinID,
		Payload:     payload,
		Timestamp:   s.now(),
	})
}

// saveAudit writes one row to the same tool_events log the loop, the
// escalations and the RBAC refusals already share. One log rather than a
// second one for supervisor events: an operator asking "what happened to this
// objective" should get one answer in one place.
func (s *Service) saveAudit(ctx context.Context, obj objective.Objective, kind, reason string, payload map[string]any) {
	pj, _ := json.Marshal(payload)
	_ = s.store.SaveToolEvent(ctx, storage.ToolEvent{
		ID:               "audit-" + newOutcomeID(),
		ObjectiveID:      string(obj.ID),
		Kind:             kind,
		EscalationReason: reason,
		PayloadJSON:      string(pj),
		Success:          true,
	})
}

// budgetDeferral reports whether this objective has spent its daily ceiling,
// and when the ceiling next resets.
//
// Exhaustion is a deferral rather than a pause, and the distinction is the
// whole design. A pause is the breaker's word for "this needs a human"; a
// budget needs nobody — it clears at the window boundary on its own. Routing
// both through Paused would turn a nightly ceiling into a nightly chore and
// would make `krk objective resume` the way to buy more tokens.
//
// It is also deliberately not a failure: ConsecutiveFailures stays where it
// is, so an objective that ran out of money does not walk into the circuit
// breaker on its way, and does not lose autonomy it earned.
//
// Sensing is unaffected. The check sits at the expensive gate only, so an
// objective that cannot afford to act can still afford to notice — and the
// drift it observes is still recorded and reported.
func (s *Service) budgetDeferral(ctx context.Context, obj objective.Objective, now time.Time) (bool, time.Time) {
	budget := obj.BudgetDeclaration()
	if !budget.Declared() || budget.Daily <= 0 {
		return false, time.Time{}
	}
	if !s.quota.Costs.Enabled() {
		// A declared ceiling with no ledger behind it cannot be enforced.
		// Saying so once per pass is better than either silently permitting
		// everything or silently stopping an objective the operator expects
		// to be running.
		slog.Warn("objective declares a budget but no cost ledger is configured; the ceiling is not enforced",
			"objective", string(obj.ID))
		return false, time.Time{}
	}

	spent := s.spentToday(ctx, obj, now)
	if !budget.ExceedsDaily(spent) {
		return false, time.Time{}
	}
	// The next UTC midnight, matching the window the ledger buckets on.
	reset := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Add(24 * time.Hour)
	return true, reset
}

// spentToday totals what this objective cost since the start of the UTC day.
//
// Grouped by resource and matched on the objective's own bucket rather than
// filtered server-side, because cost.Query narrows by subject and label and
// has no resource filter. The subject stays the twin — the twin is who pays —
// and the resource is what says which piece of work spent it.
func (s *Service) spentToday(ctx context.Context, obj objective.Objective, now time.Time) float64 {
	// The whole UTC day, not [midnight, now). Query.Until is exclusive, so a
	// window ending at the moment of the check drops spend recorded in that
	// same instant — and "what has this objective spent today" means the day,
	// which nothing can outrun because no event is dated in the future.
	since := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	buckets, err := s.quota.CostReport(ctx, cost.Query{
		Since:    since,
		Until:    since.Add(24 * time.Hour),
		Subjects: []quota.Key{karakuriquota.CostSubject(obj.TwinID)},
		GroupBy:  []cost.GroupBy{cost.ByResource},
	})
	if err != nil {
		// Unreadable is not unspent. Refusing to reconcile because the ledger
		// blinked would stop an objective for a reason unrelated to its
		// budget; the ceiling is a spend control, not an availability one.
		slog.Warn("could not read spend for a budgeted objective; not enforcing this pass",
			"objective", string(obj.ID), "err", err)
		return 0
	}
	want := "objective:" + string(obj.ID)
	for _, b := range buckets {
		if len(b.Key) > 0 && b.Key[0] == want {
			return b.Cost
		}
	}
	return 0
}
