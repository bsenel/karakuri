package reconcile

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/environment"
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

// spentPassAllowance reports whether the pass outcome describes did all it may.
// The declared verifier's criterion is the only required one not met, and the
// pass's audit rows hold at least one successful action of the listed
// capabilities, none that failed except for a moved head, and, with the moved
// ones, as many distinct items as the allowance admits: what waits is what it never reached,
// a new head included. At least one of the successes must also be new to the
// stream (movedQueue). When the verifier never ran, it also takes a moved head
// as proof that something waits, and no other unsuccessful action of any
// capability. Audit rows that cannot be read prove nothing, and the pass counts
// as any other.
func (s *Service) spentPassAllowance(ctx context.Context, tmpl objective.Template, outcome reconcile.Outcome, final coreloop.State) bool {
	a := tmpl.PassAllowance
	if a == nil || a.Limit <= 0 || final.Status != objective.StatusFailed || final.Outcome == coreloop.RunErrored ||
		final.PlanRefusedReason != "" || final.BoundsViolation != nil {
		return false
	}
	waiting, neverRan := onlyWaitingOn(a.Verifier, final.Criteria)
	if !waiting {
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
	var done []string
	moved, otherFailed := 0, false
	for _, e := range events {
		if e.Kind != storage.ToolEventExecute && e.Kind != storage.ToolEventRefusal {
			continue
		}
		listed := slices.Contains(a.Capabilities, capability.CapabilityID(e.Capability))
		switch {
		case listed && e.Success:
			done = append(done, actedOn(e))
		case listed && e.HeadMoved:
			moved++
		case listed:
			// An item the pass tried and left is not one it never reached.
			return false
		case !e.Success:
			otherFailed = true
		}
	}
	if neverRan && (moved == 0 || otherFailed) {
		return false
	}
	return len(done) > 0 && distinctItems(done)+moved >= a.Limit && s.movedQueue(ctx, outcome, a.Capabilities, done)
}

// distinctItems counts what done acted on, so one item acted on several times at
// one commit uses the allowance once. A row that names nothing cannot be told
// apart and counts as its own.
func distinctItems(done []string) int {
	unnamed := 0
	named := map[string]bool{}
	for _, on := range done {
		if on == "" {
			unnamed++
			continue
		}
		named[on] = true
	}
	return unnamed + len(named)
}

// movedQueue reports whether any of done, what a pass's successful actions
// acted on, was not acted on by an earlier successful one of the stream. An
// action that succeeds and leaves its item waiting would otherwise read as a
// full pass every time, and nothing would stop the stream. A row that names
// nothing cannot be told apart and counts as new. Rows that cannot be read
// prove nothing.
func (s *Service) movedQueue(ctx context.Context, outcome reconcile.Outcome, listed []capability.CapabilityID, done []string) bool {
	capabilities := make([]string, len(listed))
	for i, id := range listed {
		capabilities[i] = string(id)
	}
	before := outcome.StartedAt
	earlier, err := s.store.ListToolEvents(ctx, storage.ToolEventFilter{
		ObjectiveID: string(outcome.ObjectiveID), CreatedAtBefore: &before,
		Capabilities: capabilities, SucceededOnly: true,
	})
	if err != nil {
		slog.Warn("reconcile: reading what earlier passes did failed", "objective", outcome.ObjectiveID, "error", err)
		return false
	}
	seen := map[string]bool{}
	for _, e := range earlier {
		seen[actedOn(e)] = true
	}
	return slices.ContainsFunc(done, func(on string) bool { return on == "" || !seen[on] })
}

// actedOn is what the action of an audit row acted on: the state delta of its
// result, which names the item and the commit it was at, so a new commit on an
// item is a new thing to act on. Empty when the row holds none.
func actedOn(e storage.ToolEvent) string {
	var p struct {
		Result environment.ActionResult `json:"result"`
	}
	if json.Unmarshal([]byte(e.PayloadJSON), &p) != nil || len(p.Result.StateDelta) == 0 {
		return ""
	}
	// Map keys are encoded sorted, so equal deltas give equal text.
	raw, err := json.Marshal(p.Result.StateDelta)
	if err != nil {
		return ""
	}
	return string(raw)
}

// onlyWaitingOn reports whether verifier's criterion is not met, or was never
// run, and every other required criterion is met. neverRan says the verifier
// was never run. One that ran and could not read is inconclusive and is
// neither.
func onlyWaitingOn(verifier capability.CapabilityID, criteria []objective.Criterion) (waiting, neverRan bool) {
	for _, c := range criteria {
		switch {
		case c.Verifier == verifier:
			skipped := c.State == objective.CriterionInconclusive && c.Reason == objective.ReasonNotRun &&
				c.Settlement == objective.SettledVerifierNeverRan
			if c.State != objective.CriterionNotMet && !skipped {
				return false, false
			}
			waiting, neverRan = true, neverRan || skipped
		case c.IsRequired() && c.State != objective.CriterionMet:
			return false, false
		}
	}
	return waiting, neverRan
}
