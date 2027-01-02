package reconcile

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/event"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/memory"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	featureloop "github.com/bsenel/karakuri/internal/feature/loop"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// unblockBrief is the blocker the stream's next pass is asked to diagnose and
// fix (Phase 40 step 14b): the one with the highest count, then the oldest
// first seen, then kind, then subject, so every pass chooses alike. Quota is
// waiting, not something a pass can fix, and is never chosen; nor is a blocker
// set aside (Phase 40 step 14d), which the stream goes on without, nor a
// waiting draft, which is a person's turn, nor one on a ref of reportOnly,
// which no pass on the ref can fix, nor one whose attempts, limit of them, are
// spent and that nothing has refreshed. The remedy is the objective's
// template's text for that kind.
func unblockBrief(blockers []reconcile.Blocker, tmpl objective.Template, reportOnly map[string][]string, limit int) *coreloop.Unblock {
	var best *reconcile.Blocker
	for i := range blockers {
		b := &blockers[i]
		if b.Kind == reconcile.BlockerDeferredQuota || b.Kind == reconcile.BlockerWaitingDraft || b.SetAsideAt != nil || b.Attempts >= limit {
			continue
		}
		if b.Kind == reconcile.BlockerUnmergeable && len(reportOnly[b.Subject]) > 0 {
			continue
		}
		if best == nil || blockerBefore(*b, *best) {
			best = b
		}
	}
	if best == nil {
		return nil
	}
	return &coreloop.Unblock{
		Kind: string(best.Kind), Subject: best.Subject, Count: best.Count,
		FirstSeen: best.FirstSeen, LastSeen: best.LastSeen,
		Remedy: tmpl.BlockerRemedies[string(best.Kind)],
	}
}

// setAsideBrief is what the stream's next pass is told is set aside (Phase 40
// step 14d): nil when nothing is.
func setAsideBrief(blockers []reconcile.Blocker) []coreloop.SetAside {
	var out []coreloop.SetAside
	for _, b := range blockers {
		if b.SetAsideAt != nil {
			out = append(out, coreloop.SetAside{Kind: string(b.Kind), Subject: b.Subject, At: *b.SetAsideAt})
		}
	}
	return out
}

// maxRecalledRemedies bounds how many stored remedies of one kind a pass is
// shown; the newest come first.
const maxRecalledRemedies = 3

// keepConfirmedRemedy stores the remedy a diagnose-and-fix pass applied as one
// semantic memory of the stream's agent, with the blocker's kind as its domain
// (Phase 40 step 14b). Only a confirmed remedy is kept: the pass named one and
// the blocker it was given is gone from the state after this pass's reading.
// A failed write is logged and costs the pass nothing.
func (s *Service) keepConfirmedRemedy(ctx context.Context, st *reconcile.State, agentID coreagent.AgentID, brief *coreloop.Unblock, remedy string) {
	if brief == nil || remedy == "" {
		return
	}
	for _, b := range st.Blockers {
		if string(b.Kind) == brief.Kind && b.Subject == brief.Subject {
			return
		}
	}
	err := s.store.SaveMemorySemantic(ctx, memory.Entry{
		ID: "remedy-" + newOutcomeID(), AgentID: agentID, Tier: string(memory.TierSemantic),
		Domain: brief.Kind, Content: remedy, CreatedAt: s.now(),
	})
	if err != nil {
		slog.Warn("reconcile: storing a confirmed remedy failed", "kind", brief.Kind, "error", err)
	}
}

// recalledRemedies are the remedies the agent stored for blockers of kind,
// newest first. A store that cannot answer recalls nothing.
func (s *Service) recalledRemedies(ctx context.Context, agentID coreagent.AgentID, kind string) []string {
	entries, err := s.store.QuerySemantic(ctx, memory.Query{AgentID: agentID, Domain: kind, TopK: maxRecalledRemedies})
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.Domain == kind && e.Content != "" {
			out = append(out, e.Content)
		}
	}
	return out
}

func blockerBefore(a, b reconcile.Blocker) bool {
	switch {
	case a.Count != b.Count:
		return a.Count > b.Count
	case !a.FirstSeen.Equal(b.FirstSeen):
		return a.FirstSeen.Before(b.FirstSeen)
	case a.Kind != b.Kind:
		return a.Kind < b.Kind
	}
	return a.Subject < b.Subject
}

// noteWaitingDrafts raises a waiting_draft blocker for each draft of the sensed
// fingerprint, clears the ones it no longer lists, and hands each new one over
// at once, with no attempt (EB-027). The kind's one handover names every draft
// waiting when it was last added to. A clear is the expected end, so it is no
// recurrence evidence. A nil fingerprint, or one in which nobody listed the
// drafts, changes nothing, and a draft that could not be read is not cleared. It
// says whether it added to the handover.
func noteWaitingDrafts(st *reconcile.State, fp *reconcile.Fingerprint, at time.Time) bool {
	if fp == nil || fp.WaitingDrafts == nil {
		return false
	}
	st.Blockers = slices.DeleteFunc(st.Blockers, func(b reconcile.Blocker) bool {
		_, listed := fp.WaitingDrafts[b.Subject]
		return b.Kind == reconcile.BlockerWaitingDraft && !listed && !slices.Contains(fp.WaitingDraftsUnknown, b.Subject)
	})
	newest := ""
	for _, ref := range slices.Sorted(maps.Keys(fp.WaitingDrafts)) {
		isRef := func(b reconcile.Blocker) bool {
			return b.Kind == reconcile.BlockerWaitingDraft && b.Subject == ref
		}
		if !slices.ContainsFunc(st.Blockers, isRef) {
			newest = ref
		}
		raiseBlocker(st, reconcile.BlockerWaitingDraft, ref, at)
		st.Blockers[slices.IndexFunc(st.Blockers, isRef)].WaitsFor = fp.WaitingDrafts[ref]
	}
	if newest == "" {
		return false
	}
	var waits []string
	for _, b := range st.Blockers {
		if b.Kind == reconcile.BlockerWaitingDraft {
			waits = append(waits, b.Subject+" waits: "+b.WaitsFor)
		}
	}
	h := handoverOf(st, reconcile.BlockerWaitingDraft)
	if h == nil {
		st.Handovers = append(st.Handovers, reconcile.Handover{Kind: reconcile.BlockerWaitingDraft})
		h = &st.Handovers[len(st.Handovers)-1]
	}
	h.Subject, h.Reason, h.At = newest, reconcile.HandoverWaiting, at
	h.Diagnosis = strings.Join(waits, "; ")
	return true
}

// answeredRefs keeps the refs of refs that obj answers for among the standing
// objectives (objective.AnswersForRef). Two objectives can share a stream's
// list of refs whose proposal cannot be merged; a blocker raised on one the
// objective may not touch would only spend its attempts and stop it. A store
// that cannot list the other objectives keeps every ref, as before refs could
// be claimed: a blocker too many is shown, a missed one is not.
func (s *Service) answeredRefs(ctx context.Context, obj objective.Objective, refs []string) []string {
	if len(refs) == 0 {
		return refs
	}
	var others []objective.Objective
	if len(obj.Refs) == 0 {
		var err error
		others, err = s.store.ListObjectives(ctx, storage.ObjectiveFilter{Mode: string(objective.ModeStanding)})
		if err != nil {
			slog.Warn("reconcile: listing standing objectives for ref claims failed; keeping every ref", "objective_id", obj.ID, "error", err)
			return refs
		}
	}
	kept := make([]string, 0, len(refs))
	for _, ref := range refs {
		if obj.AnswersForRef(ref, others) {
			kept = append(kept, ref)
		}
	}
	return kept
}

// clearUnlistedUnmergeable removes the unmergeable_pr blockers whose ref the
// sensed fingerprint no longer lists: the ref was repaired or its proposal is
// gone. The signal is the world's, not the pass's, so it holds on a pass that
// escalated too. Otherwise a stream whose every pass stops at a checkpoint
// keeps a stale blocker, each pass's brief counts an attempt on it, and the
// stream is stopped for something already fixed (seen 2026-12-11, after the
// proposal on its ref was merged). A nil fingerprint, a pass that sensed
// nothing, clears nothing.
func clearUnlistedUnmergeable(st *reconcile.State, fp *reconcile.Fingerprint, at time.Time) []reconcile.Clear {
	if fp == nil {
		return nil
	}
	listed := map[string]bool{}
	for _, ref := range fp.Unmergeable {
		listed[ref] = true
	}
	var cleared []reconcile.Clear
	kept := st.Blockers[:0]
	for _, b := range st.Blockers {
		if b.Kind == reconcile.BlockerUnmergeable && !listed[b.Subject] {
			// Main's repair clearing it is no evidence that it came back.
			if !b.FailedOnMain {
				cleared = append(cleared, reconcile.Clear{Kind: b.Kind, Subject: b.Subject, At: at})
			}
			continue
		}
		kept = append(kept, b)
	}
	st.Blockers = kept
	return cleared
}

// clearMetCriteria clears each verify_failed blocker whose criterion a finished
// loop met, or all of them when the loop converged.
func clearMetCriteria(st *reconcile.State, criteria []objective.Criterion, converged bool, at time.Time) []reconcile.Clear {
	met := map[string]bool{}
	for _, c := range criteria {
		if c.State == objective.CriterionMet {
			met[c.ID] = true
		}
	}
	var cleared []reconcile.Clear
	kept := st.Blockers[:0]
	for _, b := range st.Blockers {
		if b.Kind == reconcile.BlockerVerifyFailed && (converged || met[b.Subject]) {
			cleared = append(cleared, reconcile.Clear{Kind: b.Kind, Subject: b.Subject, At: at})
			continue
		}
		kept = append(kept, b)
	}
	st.Blockers = kept
	return cleared
}

// refreshSpentBlockers gives a blocker whose attempts are spent, that is set
// aside, or that was handed over for a failure of main its attempts again. Its
// handover already holds what was tried, so keeping it here would hand it over
// a second time.
func refreshSpentBlockers(st *reconcile.State, limit int) {
	for i := range st.Blockers {
		if b := &st.Blockers[i]; b.Attempts >= limit || b.SetAsideAt != nil || len(b.FailsOnMain) > 0 {
			refreshBlocker(b)
		}
	}
}

// refreshBlocker drops a blocker's set-aside mark, attempts, tries and failures
// of main, so that it is counted afresh.
func refreshBlocker(b *reconcile.Blocker) {
	b.Attempts, b.Tried, b.SetAsideAt, b.FailsOnMain = 0, nil, nil, nil
}

// noProgressPasses is how many passes that had work, with no new commit on the
// stream's ref, make the stream blocked with no_progress (Phase 40 step
// 14a). No objective or template field declares it yet, so it is a constant.
const noProgressPasses = 3

// refEnvironment is the environment whose fingerprint is the stream's
// ref tip.
const refEnvironment = "git"

// noteBlockers records on the stream's state what a finished pass raised or
// cleared (Phase 40 step 14a). It reads only signals the pass already
// produced, calls no model, and touches no counter that decides whether a pass
// runs: it detects, counts and shows. It returns the blockers it read cleared.
func (s *Service) noteBlockers(st *reconcile.State, outcome reconcile.Outcome, final coreloop.State, fp *reconcile.Fingerprint) []reconcile.Clear {
	at := outcome.EndedAt
	if at.IsZero() {
		at = s.now()
	}
	obj := string(outcome.ObjectiveID)

	// A deferral is shown and changes nothing else.
	switch outcome.Deferred {
	case "budget_exhausted", "provider_rate_limited", outcomeWaitingForQuota,
		reconcile.DeferredQuotaReserved, reconcile.DeferredQuotaWindowFull:
		raiseBlocker(st, reconcile.BlockerDeferredQuota, obj, at)
		return nil
	}
	// A look, a pause or a question to a person settled nothing, except that
	// an unmergeable ref the fresh sense no longer lists is gone whatever the
	// pass ended with.
	if outcome.LoopID == "" || outcome.Deferred != "" || outcome.Escalated {
		return clearUnlistedUnmergeable(st, fp, at)
	}

	raised := map[blockerKey]bool{}
	raise := func(kind reconcile.BlockerKind, subject string) {
		raised[blockerKey{kind, subject}] = true
		raiseBlocker(st, kind, subject, at)
	}

	if final.Outcome == coreloop.RunErrored {
		raise(reconcile.BlockerPlanError, obj)
	} else {
		for _, c := range final.Criteria {
			// A pass that spent its allowance left only what it never reached
			// (EB-029): its criterion is not stuck.
			if c.IsRequired() && c.State == objective.CriterionNotMet && outcome.Ending != endingPassAllowanceSpent {
				raise(reconcile.BlockerVerifyFailed, c.ID)
			}
		}
	}
	if final.PlanRefusedReason != "" {
		raise(reconcile.BlockerPlanRefused, obj)
	}
	if v := final.BoundsViolation; v != nil && len(v.Refs) > 0 {
		raise(reconcile.BlockerPushedRefsViolation, v.Refs[0])
	}

	// A sensed fingerprint lists the stream's unmergeable refs; one it no
	// longer lists is repaired, or its proposal is gone.
	if fp != nil {
		for _, ref := range fp.Unmergeable {
			raise(reconcile.BlockerUnmergeable, ref)
		}
	}

	// Progress on a subject removes its blocker: a criterion now met, or a
	// signal that did not come back on a pass that ran to its end.
	cleared := clearMetCriteria(st, final.Criteria, outcome.Converged, at)
	kept := st.Blockers[:0]
	for _, b := range st.Blockers {
		switch b.Kind {
		case reconcile.BlockerPlanError, reconcile.BlockerPlanRefused, reconcile.BlockerPushedRefsViolation, reconcile.BlockerDeferredQuota, reconcile.BlockerUnmergeable:
			if !raised[blockerKey{b.Kind, b.Subject}] {
				// Main's repair clearing it is no evidence that it came back.
				if !b.FailedOnMain {
					cleared = append(cleared, reconcile.Clear{Kind: b.Kind, Subject: b.Subject, At: at})
				}
				continue
			}
		}
		kept = append(kept, b)
	}
	st.Blockers = kept

	if c, ok := noteNoProgress(st, outcome, fp, at); ok {
		cleared = append(cleared, c)
	}
	return cleared
}

// noteNoProgress counts passes with work that left the ref's tip where the
// previous one found it. A converged pass is work done, and a stream whose
// environment cannot see its ref is not counted: blind is not quiet. It
// returns the no_progress blocker it cleared, if it cleared one.
func noteNoProgress(st *reconcile.State, outcome reconcile.Outcome, fp *reconcile.Fingerprint, at time.Time) (reconcile.Clear, bool) {
	obj := string(outcome.ObjectiveID)
	sha := ""
	if fp != nil {
		sha = fp.Environments[refEnvironment]
	}
	if sha == "" {
		return reconcile.Clear{}, false
	}
	moved := st.TipSHA != "" && st.TipSHA != sha
	st.TipSHA = sha
	// A stream that only reviews never moves its ref (EB-029).
	if moved || outcome.Converged || outcome.Ending == endingPassAllowanceSpent {
		st.StalledPasses = 0
		if dropBlocker(st, reconcile.BlockerNoProgress, obj) {
			return reconcile.Clear{Kind: reconcile.BlockerNoProgress, Subject: obj, At: at}, true
		}
		return reconcile.Clear{}, false
	}
	st.StalledPasses++
	if st.StalledPasses >= noProgressPasses {
		raiseBlocker(st, reconcile.BlockerNoProgress, obj, at)
	}
	return reconcile.Clear{}, false
}

// blockerLimits are the template's declared attempts and recurrence window
// (Phase 40 step 14c), or the defaults where it declares none. A window that
// does not parse is the default too: the template's tests are where a bad
// duration is caught, and a stream must not lose its limit to one.
func blockerLimits(tmpl objective.Template) (int, time.Duration) {
	attempts := tmpl.BlockerAttempts
	if attempts <= 0 {
		attempts = objective.DefaultBlockerAttempts
	}
	window, err := time.ParseDuration(tmpl.BlockerRecurrenceWindow)
	if tmpl.BlockerRecurrenceWindow == "" || err != nil || window <= 0 {
		window, _ = time.ParseDuration(objective.DefaultBlockerRecurrenceWindow)
	}
	return attempts, window
}

// auditRowsOf are the IDs of the audit rows the stream wrote while the pass
// ran, oldest first. A store that cannot answer leaves the attempt without
// them rather than failing the pass.
func (s *Service) auditRowsOf(ctx context.Context, outcome reconcile.Outcome) []string {
	since, before := outcome.StartedAt, outcome.EndedAt.Add(time.Nanosecond)
	events, err := s.store.ListToolEvents(ctx, storage.ToolEventFilter{
		ObjectiveID: string(outcome.ObjectiveID), CreatedAtSince: &since, CreatedAtBefore: &before, OldestFirst: true,
	})
	if err != nil {
		slog.Warn("reconcile: reading an attempt's audit rows failed", "objective", outcome.ObjectiveID, "error", err)
		return nil
	}
	ids := make([]string, 0, len(events))
	for _, e := range events {
		ids = append(ids, e.ID)
	}
	return ids
}

// noteAttempt counts the pass as a failed attempt on the blocker it was given
// when the signal, read again by noteBlockers, is still raised (a refused plan
// included), and records what the pass found and tried (Phase 40 steps 14b and
// 14c). A blocker that cleared is gone, and its attempts with it. A pass that
// waits on a person or was deferred for quota tried nothing, so it is not an
// attempt. It returns the blocker attempted, nil when there was none.
func (s *Service) noteAttempt(ctx context.Context, st *reconcile.State, outcome reconcile.Outcome, final coreloop.State, given *coreloop.Unblock) *reconcile.Blocker {
	if given == nil || outcome.Escalated || outcome.Deferred != "" || outcome.Ending == endingPassAllowanceSpent {
		return nil
	}
	for i := range st.Blockers {
		b := &st.Blockers[i]
		if string(b.Kind) != given.Kind || b.Subject != given.Subject {
			continue
		}
		remedy := final.Remedy
		if remedy == "" {
			remedy = given.Remedy
		}
		b.Attempts++
		b.Tried = append(b.Tried, reconcile.Attempt{
			LoopID: outcome.LoopID, At: outcome.EndedAt, Diagnosis: final.Diagnosis, Remedy: remedy,
			AuditRows: s.auditRowsOf(ctx, outcome),
		})
		return b
	}
	return nil
}

// handoverOf is the stream's handover of kind, nil when it has none: one per
// kind, so later occurrences add evidence to it.
func handoverOf(st *reconcile.State, kind reconcile.BlockerKind) *reconcile.Handover {
	for i := range st.Handovers {
		if st.Handovers[i].Kind == kind {
			return &st.Handovers[i]
		}
	}
	return nil
}

// handOverSpent hands a blocker whose attempts are spent to the backlog, or
// adds its attempts to the kind's handover already listed. It says whether it
// added a handover or evidence to one.
func handOverSpent(st *reconcile.State, b reconcile.Blocker, at time.Time) bool {
	h := handoverOf(st, b.Kind)
	added := h == nil || len(b.Tried) > 0
	if h == nil {
		st.Handovers = append(st.Handovers, reconcile.Handover{Kind: b.Kind})
		h = &st.Handovers[len(st.Handovers)-1]
	}
	h.Subject = b.Subject
	h.Reason = reconcile.HandoverAttemptsSpent
	if d := reconcile.LastDiagnosis(b.Tried); d != "" {
		h.Diagnosis = withMainChecks(d, h.Checks)
	}
	h.Attempts = append(h.Attempts, b.Tried...)
	h.At = at
	return added
}

// handOverFailsOnMain hands over, with no attempt, each unmergeable_pr blocker
// on a ref of refs whose failing checks all fail on main too (Phase 40 step
// 14d), then sets it aside or stops the stream as for a spent one. A blocker set
// aside because its attempts were spent has its checks handed over and is
// otherwise left as it is. fp lists only the refs the objective answers for. It
// says whether a check of main not handed over before was added.
func (s *Service) handOverFailsOnMain(ctx context.Context, st *reconcile.State, obj objective.Objective, tmpl objective.Template, fp reconcile.Fingerprint, at time.Time) (added bool) {
	for _, ref := range fp.Unmergeable {
		checks := fp.ReportOnly[ref]
		// Found afresh for each ref: setting one aside shifts st.Blockers.
		i := slices.IndexFunc(st.Blockers, func(b reconcile.Blocker) bool {
			return b.Kind == reconcile.BlockerUnmergeable && b.Subject == ref
		})
		if len(checks) == 0 || i < 0 {
			continue
		}
		b := &st.Blockers[i]
		// Spent, not failing on main: setAside reads FailsOnMain as the mark of
		// a set-aside that cost no attempt.
		spent := b.SetAsideAt != nil && len(b.FailsOnMain) == 0
		if !spent {
			b.FailsOnMain, b.FailedOnMain = slices.Clone(checks), true
		}
		added = handOverMainChecks(st, *b, checks, at) || added
		if b.SetAsideAt == nil {
			s.setAsideOrStop(ctx, st, obj, tmpl, fp, b)
		}
	}
	return added
}

// handOverMainChecks adds checks, the failing checks of main on the blocker's
// ref, to its kind's handover. Each check is handed over once: one already
// listed, from this ref or another, changes nothing, the handover's time
// included. A spent or a recurring handover stays about its own subject, which
// its attempts and clears are about. It says whether a check was added.
func handOverMainChecks(st *reconcile.State, b reconcile.Blocker, checks []string, at time.Time) bool {
	h := handoverOf(st, b.Kind)
	var fresh []string
	for _, c := range checks {
		if h == nil || !slices.Contains(h.Checks, c) {
			fresh = append(fresh, c)
		}
	}
	if len(fresh) == 0 {
		return false
	}
	if h == nil {
		st.Handovers = append(st.Handovers, reconcile.Handover{Kind: b.Kind})
		h = &st.Handovers[len(st.Handovers)-1]
	}
	h.Checks = append(h.Checks, fresh...)
	if h.Reason != reconcile.HandoverAttemptsSpent && h.Reason != reconcile.HandoverRecurring {
		h.Subject, h.Reason = b.Subject, reconcile.HandoverFailsOnMain
	}
	// Only a spent handover holds attempts, so only it has a diagnosis of its own.
	h.Diagnosis = withMainChecks(reconcile.LastDiagnosis(h.Attempts), h.Checks)
	h.At = at
	return true
}

// withMainChecks is a handover's diagnosis: what its attempts found, if
// anything, and the failing checks of main handed over, if any.
func withMainChecks(diagnosis string, checks []string) string {
	switch {
	case len(checks) == 0:
		return diagnosis
	case diagnosis == "":
		return reconcile.FailsOnMainDiagnosis(checks)
	}
	return diagnosis + "; " + reconcile.FailsOnMainDiagnosis(checks)
}

// releaseFromMain gives a blocker handed over for a failure of main its
// attempts again once its ref is still unmergeable and no longer reads that way:
// what fails now is the ref's own (Phase 40 step 14d). While it is not known
// whether main fails too, the mark stays (AGENTS.md rule 10). A ref no longer
// listed is cleared by noteBlockers instead.
func releaseFromMain(st *reconcile.State, fp reconcile.Fingerprint) {
	for i := range st.Blockers {
		b := &st.Blockers[i]
		if len(b.FailsOnMain) > 0 && len(fp.ReportOnly[b.Subject]) == 0 && slices.Contains(fp.Unmergeable, b.Subject) &&
			!slices.Contains(fp.ReportOnlyUnknown, b.Subject) {
			refreshBlocker(b)
		}
	}
}

// takeUpResolved takes up again each set-aside blocker whose kind the sensed
// fingerprint says is resolved at or after the blocker's own evidence, and
// writes the audit row the owner reads it in (Phase 40 step 14d). The checks of
// a failure of main also come off the handover: a check is handed over once, so
// one still failing would otherwise never be newer evidence than the filing.
func (s *Service) takeUpResolved(ctx context.Context, st *reconcile.State, obj objective.Objective, fp reconcile.Fingerprint) {
	for i := range st.Blockers {
		b := &st.Blockers[i]
		if b.SetAsideAt == nil || !refreshResolved(st, b, fp) {
			continue
		}
		s.auditTakenUp(ctx, obj, *b, takenUpResolved)
	}
}

// refreshResolved refreshes b when fp says its kind is resolved at or after
// b's own evidence, and says whether it did. b points into st.Blockers.
func refreshResolved(st *reconcile.State, b *reconcile.Blocker, fp reconcile.Fingerprint) bool {
	through, ok := fp.Resolved[string(b.Kind)]
	if !ok {
		return false
	}
	h := handoverOf(st, b.Kind)
	var evidence time.Time
	switch {
	case len(b.Tried) > 0:
		evidence = b.Tried[len(b.Tried)-1].At
	case len(b.FailsOnMain) > 0 && h != nil:
		evidence = h.At
	default:
		return false
	}
	// A filing's evidence time is to the second.
	if through.Before(evidence.Truncate(time.Second)) {
		return false
	}
	if h != nil && len(b.FailsOnMain) > 0 {
		h.Checks = slices.DeleteFunc(h.Checks, func(c string) bool { return slices.Contains(b.FailsOnMain, c) })
		h.Diagnosis = withMainChecks(reconcile.LastDiagnosis(h.Attempts), h.Checks)
	}
	refreshBlocker(b)
	return true
}

// Why a blocker was taken up, as the audit row says it.
const (
	takenUpResolved    = "resolved"     // what was filed for its kind is resolved
	takenUpRefUnlisted = "ref_unlisted" // a stopped stream's ref left the list
)

func (s *Service) auditTakenUp(ctx context.Context, obj objective.Objective, b reconcile.Blocker, cause string) {
	s.saveAudit(ctx, obj, storage.ToolEventTakenUp, "blocker_taken_up", map[string]any{
		"kind":    string(b.Kind),
		"subject": b.Subject,
		"cause":   cause,
	})
}

// countTogether says whether clears of kind on subjects a and b are one
// condition repeated.
func countTogether(kind reconcile.BlockerKind, a, b string) bool {
	// A stream that pushes outside its declared refs twice repeats one fault,
	// whichever refs it pushed to.
	return kind == reconcile.BlockerPushedRefsViolation || a == b
}

// noteRecurrence hands a blocker read cleared for the second time on the same
// subject inside the window to the backlog, with one handover per kind (Phase 40
// step 14c, EB-023). Once a kind is handed over, a clear about the handover's
// subject adds its time as evidence; another subject adds its times only when it
// too clears twice inside the window, and a recurring handover then names it.
// A handover of main's checks holds no clears: a subject, its own included,
// comes back only by clearing twice, which makes the handover recurring and
// keeps the checks. pushed_refs_violation counts per kind (countTogether). The stream keeps
// running either way. Quota is waiting, not a blocker a fix removes, and is
// never handed over. It says whether it added a handover or evidence to one.
func noteRecurrence(st *reconcile.State, cleared []reconcile.Clear, window time.Duration, at time.Time) (added bool) {
	kept := st.Clears[:0]
	for _, c := range st.Clears {
		if at.Sub(c.At) <= window {
			kept = append(kept, c)
		}
	}
	st.Clears = kept

	for _, c := range cleared {
		if c.Kind == reconcile.BlockerDeferredQuota {
			continue
		}
		h := handoverOf(st, c.Kind)
		if h != nil && h.Reason != reconcile.HandoverFailsOnMain && countTogether(c.Kind, h.Subject, c.Subject) {
			h.Cleared = append(h.Cleared, c.At)
			added = true
		} else {
			st.Clears = append(st.Clears, c)
			var times []time.Time
			for _, prior := range st.Clears {
				if prior.Kind == c.Kind && countTogether(c.Kind, prior.Subject, c.Subject) {
					times = append(times, prior.At)
				}
			}
			if len(times) < 2 {
				continue
			}
			added = true
			if h == nil {
				st.Handovers = append(st.Handovers, reconcile.Handover{
					Kind: c.Kind, Subject: c.Subject, Reason: reconcile.HandoverRecurring, Cleared: times, At: at,
				})
			} else {
				h.Cleared = append(h.Cleared, times...)
				// A spent handover stays about the subject whose attempts were
				// spent: the backlog report matches it on that subject.
				if h.Reason != reconcile.HandoverAttemptsSpent {
					h.Subject, h.Reason = c.Subject, reconcile.HandoverRecurring
				}
			}
		}
		rest := st.Clears[:0]
		for _, prior := range st.Clears {
			if prior.Kind != c.Kind || !countTogether(c.Kind, prior.Subject, c.Subject) {
				rest = append(rest, prior)
			}
		}
		st.Clears = rest
	}
	return added
}

// wakeHandoverTakers makes due now, for a reconcile and not only a look, every
// other standing objective of from's twin whose template takes handovers (Phase
// 40 step 14d), except one waiting out a failure backoff. The caller stores
// from's state first, since that is where they read the handover. The update is conditional, so a pause or another holder's
// lease is left as it is, and a failure costs from's pass nothing.
func (s *Service) wakeHandoverTakers(ctx context.Context, from objective.Objective) {
	objs, err := s.store.ListObjectives(ctx, storage.ObjectiveFilter{TwinID: from.TwinID, Mode: string(objective.ModeStanding)})
	if err != nil {
		slog.Warn("could not list the streams that take handovers", "objective", string(from.ID), "error", err)
		return
	}
	now := s.now()
	for _, o := range objs {
		if tmpl, _ := featureloop.FindTemplate(s.domReg, o.TemplateID); o.ID == from.ID || !tmpl.TakesHandovers {
			continue
		}
		st, err := s.store.GetReconcileState(ctx, o.ID)
		if err != nil {
			slog.Warn("could not read a stream that takes handovers", "objective", string(o.ID), "error", err)
			continue
		}
		// A wake would cut a failure backoff short.
		if st.ConsecutiveFailures > 0 {
			continue
		}
		if _, err := s.store.PostponeReconcileState(ctx, o.ID, s.holder, now, now, &now); err != nil {
			slog.Warn("could not wake a stream that takes handovers", "objective", string(o.ID), "error", err)
		}
	}
}

// mayHaveOtherWork says whether a stream with a spent blocker may go on (Phase
// 40 step 14d): the environment its template declares says it has work, or
// cannot see, which is not the same as none. No other environment answers: a
// stream may observe ones that report other streams' work.
func mayHaveOtherWork(tmpl objective.Template, fp reconcile.Fingerprint) bool {
	return tmpl.WorkEnvironment != "" &&
		(slices.Contains(fp.Working, tmpl.WorkEnvironment) || slices.Contains(fp.Blind, tmpl.WorkEnvironment))
}

// namesOneItem says whether a blocker of kind has one item as its subject, so
// the stream can go on without that item alone (Phase 40 step 14d). A
// verify_failed subject is a criterion every item shares: a mark on it would
// suppress the next item's repair. The other kinds are about the stream itself,
// but for waiting_draft, which is only reported and never set aside.
func namesOneItem(kind reconcile.BlockerKind) bool {
	return kind == reconcile.BlockerUnmergeable || kind == reconcile.BlockerPushedRefsViolation
}

// hasRepairableRef says whether a ref of fp other than b's can still be
// repaired: one that does not fail only with main and whose blocker is not set
// aside. Such a ref is something to go on with, though unmergeable refs do not
// count as the work environment's work. It stops counting once its own attempts
// are spent, so a stream does not run on it for good.
func hasRepairableRef(st *reconcile.State, fp reconcile.Fingerprint, b reconcile.Blocker) bool {
	return slices.ContainsFunc(fp.Unmergeable, func(ref string) bool {
		if ref == b.Subject || len(fp.ReportOnly[ref]) > 0 {
			return false
		}
		return !slices.ContainsFunc(st.Blockers, func(o reconcile.Blocker) bool {
			return o.Kind == reconcile.BlockerUnmergeable && o.Subject == ref && o.SetAsideAt != nil
		})
	})
}

// setAsideOrStop goes on without a handed-over blocker, or takes the stream out
// of rotation when there is nothing to go on with. A stream already paused is
// left as it is. b points into st.Blockers, and fp lists only the refs the
// objective answers for.
func (s *Service) setAsideOrStop(ctx context.Context, st *reconcile.State, obj objective.Objective, tmpl objective.Template, fp reconcile.Fingerprint, b *reconcile.Blocker) {
	if st.Paused {
		return
	}
	if namesOneItem(b.Kind) && (mayHaveOtherWork(tmpl, fp) || hasRepairableRef(st, fp, *b)) {
		s.setAside(ctx, st, obj, b)
		return
	}
	s.stopOnBlocker(ctx, st, obj, *b)
}

// setAside marks a handed-over blocker as one the stream goes on without
// (Phase 40 step 14d), and writes the audit row the owner reads it in. The
// passes that left the ref's tip unmoved until now were spent on that blocker,
// so no_progress counts afresh for the work the stream goes on with. So do the
// breaker and the stall detector when its attempts were spent; left standing,
// they would stop the stream on the item set aside. A failure of main costs no
// attempt, and its ref can turn report-only again and again, so it resets
// neither: a stream would escape the circuit breaker that way. b points into
// st.Blockers and must not be read after the drop.
func (s *Service) setAside(ctx context.Context, st *reconcile.State, obj objective.Objective, b *reconcile.Blocker) {
	at := s.now()
	b.SetAsideAt = &at
	s.saveAudit(ctx, obj, storage.ToolEventSetAside, "blocker_set_aside", map[string]any{
		"kind":      string(b.Kind),
		"subject":   b.Subject,
		"attempts":  b.Attempts,
		"diagnosis": b.Diagnosis(),
	})
	st.StalledPasses = 0
	// FailsOnMain marks the set-aside that cost no attempt.
	if len(b.FailsOnMain) == 0 {
		st.ConsecutiveFailures, st.ScoreStreak = 0, 0
	}
	dropBlocker(st, reconcile.BlockerNoProgress, string(obj.ID))
}

// stopOnSetAside stops a stream on a blocker it had set aside, once a pass
// raises it again (its LastSeen is at, the time noteBlockers stamped) and the
// work environment says there is nothing else to do, nor another ref to repair
// (Phase 40 step 14d). A blocker only still listed says nothing about this pass. The mark is dropped
// from the blocker the stream stops on, which is no longer one the stream goes
// on without.
func (s *Service) stopOnSetAside(ctx context.Context, st *reconcile.State, obj objective.Objective, tmpl objective.Template, fp reconcile.Fingerprint, at time.Time) {
	if !slices.Contains(fp.Idle, tmpl.WorkEnvironment) {
		return
	}
	for i := range st.Blockers {
		if b := &st.Blockers[i]; b.SetAsideAt != nil && b.LastSeen.Equal(at) && !hasRepairableRef(st, fp, *b) {
			b.SetAsideAt = nil
			s.stopOnBlocker(ctx, st, obj, *b)
			return
		}
	}
}

// stopOnSpent stops a stream again on a blocker about the whole stream whose
// attempts are spent, which runs only while another blocker is briefed: once a
// pass raises it (its LastSeen is at) and none is left to brief (Phase 40 step
// 14d). It adds no attempt and leaves the handover as it is.
func (s *Service) stopOnSpent(ctx context.Context, st *reconcile.State, obj objective.Objective, tmpl objective.Template, fp reconcile.Fingerprint, at time.Time) {
	limit, _ := blockerLimits(tmpl)
	if unblockBrief(st.Blockers, tmpl, fp.ReportOnly, limit) != nil {
		return
	}
	for _, b := range st.Blockers {
		if b.Attempts >= limit && b.SetAsideAt == nil && !namesOneItem(b.Kind) && b.LastSeen.Equal(at) {
			s.stopOnBlocker(ctx, st, obj, b)
			return
		}
	}
}

// stopOnBlocker takes a stream that spent its attempts on a blocker, or has one
// only a repair of main clears, out of rotation (Phase 40 steps 14c and 14d): the objective is blocked and the state paused
// with "blocked on <diagnosis>, tried <what>", so no further pass is spent on
// it until the owner resumes it or the blocker it is marked as stopped on
// clears (lookAtStopped). The breaker is not involved: the stream ends with a
// diagnosis, not a breaker checkpoint that has none.
func (s *Service) stopOnBlocker(ctx context.Context, st *reconcile.State, obj objective.Objective, b reconcile.Blocker) {
	pausedAt := s.now()
	st.Paused = true
	st.PausedReason = reconcile.BlockedOn(b.Diagnosis(), b.Tried)
	reason := "blocker_attempts_spent"
	if len(b.FailsOnMain) > 0 {
		reason = "blocker_fails_on_main"
	}
	st.PausedBy, st.PausedAt = "", &pausedAt
	st.Phase = reconcile.PhasePaused
	st.NextDueAt = nil
	for i := range st.Blockers {
		if o := &st.Blockers[i]; o.Kind == b.Kind && o.Subject == b.Subject {
			o.StoppedAt = &pausedAt
		}
	}
	_ = s.store.UpdateObjectiveStatus(ctx, obj.ID, objective.StatusBlocked)
	s.publish(ctx, event.TypeObjectiveSuspended, obj, map[string]any{
		"reason":   reason,
		"summary":  st.PausedReason,
		"kind":     string(b.Kind),
		"subject":  b.Subject,
		"attempts": b.Attempts,
	})
}

type blockerKey struct {
	kind    reconcile.BlockerKind
	subject string
}

// raiseBlocker counts a blocker seen again, or adds it.
func raiseBlocker(st *reconcile.State, kind reconcile.BlockerKind, subject string, at time.Time) {
	for i := range st.Blockers {
		if b := &st.Blockers[i]; b.Kind == kind && b.Subject == subject {
			b.Count++
			b.LastSeen = at
			return
		}
	}
	st.Blockers = append(st.Blockers, reconcile.Blocker{
		Kind: kind, Subject: subject, Count: 1, FirstSeen: at, LastSeen: at,
	})
}

// dropBlocker removes a blocker and says whether it was there.
func dropBlocker(st *reconcile.State, kind reconcile.BlockerKind, subject string) bool {
	dropped := false
	kept := st.Blockers[:0]
	for _, b := range st.Blockers {
		if b.Kind != kind || b.Subject != subject {
			kept = append(kept, b)
		} else {
			dropped = true
		}
	}
	st.Blockers = kept
	return dropped
}
