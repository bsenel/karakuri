package reconcile

// A stream paused on a blocker starts again by itself (Phase 40 step 14d).

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	featureloop "github.com/bsenel/karakuri/internal/feature/loop"
	"github.com/bsenel/karakuri/internal/platform/schedule"
)

// stoppedOnBlocker says whether st is paused on a blocker and by no person.
func stoppedOnBlocker(st reconcile.State) bool {
	return st.Paused && st.PausedBy == "" && stoppedAtIndex(st.Blockers) >= 0
}

func stoppedAtIndex(blockers []reconcile.Blocker) int {
	return slices.IndexFunc(blockers, func(b reconcile.Blocker) bool { return b.StoppedAt != nil })
}

// dropStoppedMarks makes a pause one that is not lifted by itself.
func dropStoppedMarks(st *reconcile.State) {
	for i := range st.Blockers {
		st.Blockers[i].StoppedAt = nil
	}
}

// lookDue says whether the objective's cadence asks for another look at a
// stream last looked at when st says. A cadence that asks for none, or does
// not parse, gets none.
func lookDue(cadence objective.Cadence, st reconcile.State, now time.Time) bool {
	var last time.Time
	if st.LastRunAt != nil {
		last = *st.LastRunAt
	}
	plan, err := schedule.Next(cadence, schedule.Reference{Now: last, LastSensedAt: last, LastReconciledAt: last})
	if err != nil || plan.Due.IsZero() {
		return false
	}
	return last.IsZero() || !now.Before(plan.Due)
}

// lookAtStopped starts a look at each stream stopped on a blocker that is due
// one. A look calls no model, so it takes no reconcile slot and the quota hold
// does not hold it.
func (s *Service) lookAtStopped(ctx context.Context, now time.Time) {
	ids, err := s.store.ListReconcileStateIDs(ctx)
	if err != nil {
		slog.Warn("could not list the stopped streams", "err", err)
		return
	}
	for _, id := range ids {
		st, err := s.store.GetReconcileState(ctx, id)
		if err != nil || !stoppedOnBlocker(st) {
			continue
		}
		obj, err := s.store.GetObjective(ctx, id)
		if err != nil || !obj.IsStanding() || !lookDue(obj.CadenceDeclaration(), st, now) {
			continue
		}
		s.mu.Lock()
		busy := s.running[id]
		s.running[id] = true
		s.mu.Unlock()
		if busy {
			continue
		}
		go func() {
			defer func() {
				s.mu.Lock()
				delete(s.running, obj.ID)
				s.mu.Unlock()
			}()
			if err := s.lookAt(ctx, obj); err != nil {
				slog.Warn("could not look at a stopped stream", "objective", string(obj.ID), "err", err)
			}
		}()
	}
}

// lookAt senses a stopped stream's environments under its lease and lifts the
// pause when the blocker it was stopped on has cleared, or a set-aside one is
// taken up. An unmergeable_pr ref has cleared when the template's work
// environment, which lists the refs, saw and neither lists it nor calls it
// unchecked; with none declared nobody can say so (AGENTS.md rule 10). Any kind
// is taken up when resolved at or after its evidence. The breaker's counters are
// left as they are, and the next pass is still held by the quota, the quiet
// windows and the budget.
func (s *Service) lookAt(ctx context.Context, obj objective.Objective) error {
	now := s.now()
	claimed, err := s.store.ClaimReconcileState(ctx, obj.ID, s.holder, now, now.Add(s.cfg.LeaseTTL))
	if err != nil || !claimed {
		return err
	}
	defer func() {
		_ = s.store.ReleaseReconcileLease(context.WithoutCancel(ctx), obj.ID, s.holder)
	}()
	st, err := s.store.GetReconcileState(ctx, obj.ID)
	if err != nil || !stoppedOnBlocker(st) {
		return err
	}
	read := slices.Clone(st.Blockers)

	fp := fingerprint(ctx, s.envsFor(ctx, obj))
	if err := ctx.Err(); err != nil {
		return err
	}
	now = s.now()
	st.LastRunAt = &now

	i := stoppedAtIndex(st.Blockers)
	b := &st.Blockers[i]
	stopped := *b
	tmpl, _ := featureloop.FindTemplate(s.domReg, obj.TemplateID)
	// A blind or unbuilt environment is not among these, whatever others see.
	_, sawRefs := fp.Environments[tmpl.WorkEnvironment]
	handed, cleared := false, false
	cause := takenUpResolved
	switch {
	case b.Kind == reconcile.BlockerUnmergeable && sawRefs && !slices.Contains(fp.Unmergeable, b.Subject) &&
		!slices.Contains(fp.Unchecked, b.Subject):
		cause, cleared = takenUpRefUnlisted, true
		st.Blockers = slices.Delete(st.Blockers, i, i+1)
		// A clear, as a pass reading it would record: it may come back. Not
		// after main's repair, which is what was expected to clear it.
		if !stopped.FailedOnMain {
			_, window := blockerLimits(tmpl)
			handed = noteRecurrence(&st, []reconcile.Clear{{Kind: stopped.Kind, Subject: stopped.Subject, At: now}}, window, now)
		}
	case refreshResolved(&st, b, fp):
		b.StoppedAt, cleared = nil, true
	}
	// No pass runs while the stream is stopped, so the look is what takes up
	// the other set-aside blockers too.
	var others []reconcile.Blocker
	for j := range st.Blockers {
		if o := &st.Blockers[j]; o.SetAsideAt != nil && refreshResolved(&st, o, fp) {
			others = append(others, *o)
		}
	}
	if !cleared {
		if len(others) == 0 {
			_, err := s.store.UpdateStoppedReconcileState(ctx, read, st, s.holder, now)
			return err
		}
		// The stream runs again for the one taken up, which may be what failed
		// the one it was stopped on. A kind about the whole stream is never set
		// aside (namesOneItem): spent, it is left out of the brief, and
		// stopOnSpent stops the stream on it again when nothing else is briefed.
		b = &st.Blockers[i]
		b.StoppedAt = nil
		if b.SetAsideAt == nil && namesOneItem(b.Kind) {
			b.SetAsideAt = &now
		}
	}
	st.Paused, st.PausedReason, st.PausedAt = false, "", nil
	st.Phase = reconcile.PhaseIdle
	st.NextDueAt, st.NextReconcileAt = &now, &now
	written, err := s.store.UpdateStoppedReconcileState(ctx, read, st, s.holder, now)
	if err != nil || !written {
		return err
	}
	// The pause is lifted, so what has to follow it outlives a shutdown.
	ctx = context.WithoutCancel(ctx)
	if cleared {
		s.auditTakenUp(ctx, obj, stopped, cause)
	}
	for _, o := range others {
		s.auditTakenUp(ctx, obj, o, takenUpResolved)
	}
	if handed {
		s.wakeHandoverTakers(ctx, obj)
	}
	// As Resume puts it back; read again, since the look took a while.
	current, err := s.store.GetObjective(ctx, obj.ID)
	if err != nil || current.Status != objective.StatusBlocked {
		return err
	}
	return s.store.UpdateObjectiveStatus(ctx, obj.ID, objective.StatusActive)
}
