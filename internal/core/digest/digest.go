// Package digest is the shape of a periodic report: what a twin's standing
// objectives did over a window, and what they need a person to decide.
//
// It is a value assembled from records that already exist — reconcile
// outcomes, the audit log, pending checkpoints, the cost ledger — rather than
// a new thing written as work happens. Nothing here is a second source of
// truth, so a digest can be regenerated for any past window and will say the
// same thing.
package digest

import (
	"time"

	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/providerquota"
)

// Digest is one report over one twin and one window.
type Digest struct {
	TwinID   string    `json:"twin_id"`
	TwinName string    `json:"twin_name,omitempty"`
	Since    time.Time `json:"since"`
	Until    time.Time `json:"until"`

	Objectives []ObjectiveSummary `json:"objectives,omitempty"`

	// Decisions is what the report exists for. Everything above it is
	// context; this is the part the reader has to act on, and it is why the
	// digest is delivered at all rather than left in a console somebody
	// might open.
	Decisions []Decision `json:"decisions,omitempty"`

	Spend Spend `json:"spend"`

	// Exhausted names the objectives that stopped for want of money rather
	// than for want of work.
	//
	// Separate from Objectives because it is a different kind of news: an
	// objective with no reconciles because nothing drifted is healthy, and one
	// with no reconciles because it hit its ceiling is an operator decision
	// waiting to be made — raise the budget, or accept the cadence it is
	// actually getting. Folded into the summary those two look identical.
	//
	// It is deliberately not in Decisions: a budget clears itself at the
	// window boundary and needs nobody, and putting it under "decisions I need
	// from you" would make a nightly ceiling a nightly chore.
	Exhausted []BudgetExhaustion `json:"exhausted,omitempty"`

	// AutonomyChanges records objectives that earned or lost a rung in the
	// window. Surfaced separately from their objective's summary because a
	// change in what Karakuri may do without asking is the one line in a
	// report that should never be scrolled past.
	AutonomyChanges []AutonomyChange `json:"autonomy_changes,omitempty"`

	// Quota is the provider's quota as read when the digest is assembled, not
	// as it was in the window.
	Quota providerquota.Status `json:"quota"`

	// Prose is the rendered narrative. Empty when no agent was available to
	// write one, in which case the structured fields are delivered on their
	// own rather than nothing being sent.
	Prose string `json:"prose,omitempty"`
}

// Empty reports whether there is nothing worth sending.
//
// A digest with no activity, no decisions and no spend is a mail that says
// "nothing happened", and a daily mail that says nothing happened is a mail
// people stop reading — which costs the ones that matter their audience.
func (d Digest) Empty() bool {
	return len(d.Decisions) == 0 &&
		len(d.AutonomyChanges) == 0 &&
		len(d.Exhausted) == 0 &&
		d.Spend.Cost == 0 &&
		!d.anyActivity()
}

func (d Digest) anyActivity() bool {
	for _, o := range d.Objectives {
		if o.Reconciles > 0 || o.Failures > 0 || o.Actions > 0 || o.DriftDetected > 0 {
			return true
		}
	}
	return false
}

// ObjectiveSummary is one standing objective's window.
type ObjectiveSummary struct {
	ID     objective.ObjectiveID     `json:"id"`
	Title  string                    `json:"title"`
	Status objective.ObjectiveStatus `json:"status"`

	// Senses counts the cheap passes and Reconciles the expensive ones.
	// Reported separately and always, because the ratio between them is the
	// answer to "is this thing costing me anything", and a report that
	// showed only the expensive passes would make a well-behaved objective
	// look like an idle one.
	Senses     int `json:"senses"`
	Reconciles int `json:"reconciles"`

	DriftDetected int `json:"drift_detected"`
	Converged     int `json:"converged"`
	Escalations   int `json:"escalations"`
	Failures      int `json:"failures"`
	// Endings counts the passes that ended by name rather than as a result
	// or a failure (Phase 40 step 7), keyed by the ending: refused_by_bounds,
	// interrupted_by_restart, waiting_for_quota (step 8). None of them is in
	// Failures.
	Endings map[string]int `json:"endings,omitempty"`

	// Actions counts what it did to the world, from the audit log rather
	// than from the outcome — the outcome says a loop ran, the audit says
	// what the loop touched.
	Actions int `json:"actions"`

	// WaitingProposals lists the stream's open proposals waiting for a
	// merge, by number, each with the result of its latest review (Phase 40
	// step 14).
	WaitingProposals []WaitingProposal `json:"waiting_proposals,omitempty"`
	// Refusals lists the plans and actions the bounds refused in the window
	// (Phase 40 steps 2 and 3), read from the audit log's refusal rows,
	// oldest first.
	Refusals []Refusal `json:"refusals,omitempty"`
	// Blocks lists what the stream is blocked on at the end of the window
	// (Phase 40 step 14): out of quota and until when, a pushed-refs
	// violation, an unreadable remote. Read from outcomes and audit rows.
	Blocks []Block `json:"blocks,omitempty"`

	Autonomy    objective.AutonomyLevel `json:"autonomy,omitempty"`
	CriteriaMet float64                 `json:"criteria_met"`
	Paused      bool                    `json:"paused,omitempty"`
	PausedWhy   string                  `json:"paused_why,omitempty"`
	LastError   string                  `json:"last_error,omitempty"`

	// Criteria lists the required criteria a reader should look at (Phase 41):
	// one not_met in the latest pass, or inconclusive for more than one pass in
	// a row. A required criterion its verifier never settled is inconclusive:
	// not_run, never met.
	Criteria []CriterionLine `json:"criteria,omitempty"`
	// Progress is the optional weighted criteria, apart from the gate, so an
	// expected partial score does not read as failure. Nil when the objective
	// has no optional weighted criterion.
	Progress *Progress `json:"progress,omitempty"`
}

// CriterionLine is one required criterion in its latest state.
type CriterionLine struct {
	ID          string                       `json:"id"`
	Description string                       `json:"description,omitempty"`
	State       objective.CriterionState     `json:"state"`
	Reason      objective.InconclusiveReason `json:"reason,omitempty"`
	// Passes counts the consecutive latest passes that settled this state.
	Passes int `json:"passes"`
}

// WaitingProposal is one open proposal of a stream waiting for a merge.
// Review is the state of the latest review: "approved", "changes_requested",
// "commented", "none" when nobody has reviewed it, or "unreadable" when the
// reviews could not be read. ReviewedHead says whether that review was left at
// the proposal's current head.
type WaitingProposal struct {
	Number       int    `json:"number"`
	Title        string `json:"title"`
	URL          string `json:"url,omitempty"`
	Review       string `json:"review"`
	ReviewedHead bool   `json:"reviewed_head"`
}

// Refusal is one plan or action the bounds refused: a plan with an action
// outside its limits (step 2), or an action that pushed to a ref it never
// named (step 3).
type Refusal struct {
	At         time.Time `json:"at"`
	Capability string    `json:"capability,omitempty"`
	Reason     string    `json:"reason,omitempty"`
}

// BlockKind names why a stream cannot make progress.
type BlockKind string

const (
	// BlockQuota is a pass deferred because the coding agent is out of quota.
	BlockQuota BlockKind = "waiting_for_quota"
	// BlockBoundsViolation is a pushed-refs violation (step 3).
	BlockBoundsViolation BlockKind = "bounds_violation"
	// BlockRemoteUnreadable is a latest pass that could see no environment.
	BlockRemoteUnreadable BlockKind = "remote_unreadable"
	// BlockWaitingDraft is a draft proposal that waits for a person (EB-027).
	BlockWaitingDraft BlockKind = "waiting_draft"
)

// Block is one thing a stream is blocked on. Until is zero when nothing says
// when it clears.
type Block struct {
	Kind   BlockKind `json:"kind"`
	Reason string    `json:"reason,omitempty"`
	At     time.Time `json:"at"`
	Until  time.Time `json:"until,omitempty"`
	// Subject and Count come from a reconcile blocker (Phase 40 step 14a):
	// what it is about and how many passes saw it.
	Subject string `json:"subject,omitempty"`
	Count   int    `json:"count,omitempty"`
	// Attempts is how many diagnose-and-fix passes failed on the blocker
	// (Phase 40 step 14c).
	Attempts int `json:"attempts,omitempty"`
}

// Progress is the weight the optional criteria earned out of their total, as
// of the latest pass.
type Progress struct {
	Earned float64 `json:"earned"`
	Of     float64 `json:"of"`
}

// Decision is a pending checkpoint, rendered as the question it is.
type Decision struct {
	CheckpointID   string                `json:"checkpoint_id"`
	ObjectiveID    objective.ObjectiveID `json:"objective_id"`
	ObjectiveTitle string                `json:"objective_title,omitempty"`
	Reason         string                `json:"reason,omitempty"`
	Summary        string                `json:"summary"`
	Options        []string              `json:"options,omitempty"`
	// Proposed lists the capabilities the agent wanted to run, so the reader
	// can judge what they are approving without opening anything.
	Proposed  []string  `json:"proposed,omitempty"`
	WaitingAt time.Time `json:"waiting_since"`
}

// Age is how long the decision has been waiting at the time the digest was
// built. A checkpoint that has been pending for three days is a different
// message from one raised an hour ago, and the reader should not have to
// subtract dates to notice.
func (d Decision) Age(now time.Time) time.Duration { return now.Sub(d.WaitingAt) }

// BudgetExhaustion is one objective that ran out of money in the window.
type BudgetExhaustion struct {
	ObjectiveID    objective.ObjectiveID `json:"objective_id"`
	ObjectiveTitle string                `json:"objective_title,omitempty"`

	// Times is how often it was deferred in the window. Once at the end of a
	// busy day is a budget doing its job; a dozen times is a ceiling set below
	// what the cadence asks for, and the number is what separates them.
	Times int `json:"times"`

	// Ceiling is what it was allowed and Spent what it had spent when it
	// stopped, so a reader can size a raise rather than guess at one.
	Ceiling float64 `json:"ceiling,omitempty"`

	// ResumesAt is when the ceiling next clears. Nobody has to do anything
	// before then, and saying so is what keeps this out of the decisions list.
	ResumesAt time.Time `json:"resumes_at,omitempty"`

	// InterruptedBy names what it was mid-way through, from the last outcome
	// before it stopped. An objective that ran out of money halfway to
	// converging is a different message from one that had nothing left to do.
	InterruptedBy string `json:"interrupted_by,omitempty"`
}

// AutonomyChange is one movement up or down the ladder.
type AutonomyChange struct {
	ObjectiveID    objective.ObjectiveID   `json:"objective_id"`
	ObjectiveTitle string                  `json:"objective_title,omitempty"`
	From           objective.AutonomyLevel `json:"from"`
	To             objective.AutonomyLevel `json:"to"`
	Reason         string                  `json:"reason,omitempty"`
	At             time.Time               `json:"at"`
}

// Promoted reports whether the change widened what the objective may do.
func (a AutonomyChange) Promoted() bool { return a.To.Rank() > a.From.Rank() }

// Spend is what the window cost, by provider.
//
// Zero is a real answer and is reported as one: a deployment with no price
// table configured counts units and prices nothing, and a report that
// silently omitted the line would read as "this was free".
type Spend struct {
	Cost       float64            `json:"cost"`
	ByProvider map[string]float64 `json:"by_provider,omitempty"`
	// Priced is false when no rate table is configured, so a zero above
	// means "not priced" rather than "nothing was spent".
	Priced bool `json:"priced"`
}
