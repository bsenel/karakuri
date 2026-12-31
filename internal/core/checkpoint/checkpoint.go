package checkpoint

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
)

type Status string

const (
	StatusPending  Status = "pending"
	StatusResolved Status = "resolved"
	// StatusSuperseded is a checkpoint closed because a newer plan was raised
	// for the same objective while it was open (Phase 40 step 5). A decision
	// on it authorises nothing.
	StatusSuperseded Status = "superseded"
)

// Action is the planner draft a reviewer sees on a pending checkpoint.
// Mirrors the loop package's internal plannedAction in a stable, public
// shape so the API + frontend can render the proposal without importing
// loop internals.
type Action struct {
	CapabilityID string         `json:"capability"`
	Params       map[string]any `json:"params,omitempty"`
	Reason       string         `json:"reason,omitempty"`
	EnvID        string         `json:"env_id,omitempty"`
	// DependsOn mirrors the plan's depends_on: nil is absent (the action
	// before it), a non-nil empty list is nothing.
	DependsOn *[]int `json:"depends_on,omitempty"`
}

type Checkpoint struct {
	ID          string                  `json:"id"`
	ObjectiveID objective.ObjectiveID   `json:"objective_id"`
	TwinID      string                  `json:"twin_id"`
	Reason      string                  `json:"reason,omitempty"`
	Summary     string                  `json:"summary"`
	Options     []string                `json:"options"`
	Capability  capability.CapabilityID `json:"capability,omitempty"`
	Confidence  float64                 `json:"confidence,omitempty"`
	// Actions is the planner draft the agent proposed at the moment of
	// escalation. Populated by the loop runner so reviewers can judge what
	// they are approving without leaving the checkpoint response.
	Actions []Action `json:"actions,omitempty"`
	// PlanID names the plan this checkpoint was raised for, so an approval
	// can be held to the plan it was shown (Phase 40 step 5). Set by the loop
	// runner when it escalates; empty on checkpoints that approve no plan.
	// Kept off JSON until the API shape is decided.
	PlanID string `json:"-"`
	// AuditEventID links the checkpoint to the kind=escalation row in the
	// audit log that captured the full escalation payload. Empty when the
	// audit write failed; reviewers can still resolve.
	AuditEventID string `json:"audit_event_id,omitempty"`
	// WorldState is the world state the planner saw when it escalated. Nil
	// for budget pauses and for every checkpoint written before this column
	// existed. Kept off JSON until slice 3 decides the API shape.
	WorldState *loop.WorldState `json:"-"`
	Status     Status           `json:"status"`
	Decision   *Decision        `json:"decision,omitempty"`
	CreatedAt  time.Time        `json:"created_at"`
	ResolvedAt *time.Time       `json:"resolved_at,omitempty"`
	// ExpiresAt is the instant after which a checkpoint nobody answered is
	// rejected by system:timeout. Nil means it waits without limit.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// Modifications carries the structured edits a reviewer applies when they
// resolve a checkpoint with Choice="modify". The runner uses these to
// trim the draft and feed Reflexion-style critique input back into a
// single revise pass before the act step.
type Modifications struct {
	// RemovedActions lists capability IDs to drop from the draft. Each
	// match is removed once; duplicates in the draft after the first match
	// are kept.
	RemovedActions []string `json:"removed_actions,omitempty"`
	// AddedConstraints is free-text guidance fed into the revise pass as
	// critique input. One bullet per entry.
	AddedConstraints []string `json:"added_constraints,omitempty"`
	// RevisedConfidence, when non-nil, asserts an operator-set confidence
	// for THIS iteration. The runner treats this as both the plan's
	// effective confidence (bypassing the procedural-memory bias) AND a
	// per-iteration lowering of the bounds-check threshold. Together
	// these two semantics let an operator say "I'll accept this plan at
	// 0.85 — let it run" even when the agent's authority threshold is
	// 0.90. The override is per-iteration only; the agent's stated
	// threshold returns on the next iteration. Recorded on the
	// kind=modification audit row for attribution.
	RevisedConfidence *float64 `json:"revised_confidence,omitempty"`
	// QuotaReservePriority, on a quota_tradeoff checkpoint, is another
	// reserve priority that applies until the reset (Phase 53 step 6).
	QuotaReservePriority *int `json:"quota_reserve_priority,omitempty"`
	// QuotaOrder, on a quota_tradeoff checkpoint, names the objectives that
	// run first until the reset, in this order, and that the reserve does not
	// hold (Phase 53 step 6).
	QuotaOrder []string `json:"quota_order,omitempty"`
}

// ReasonQuotaTradeoff is the Reason of the checkpoint that asks about the
// deployment's provider quota (Phase 53 step 6). It approves no plan, so a
// newer plan does not supersede it.
const ReasonQuotaTradeoff = "quota_tradeoff"

// ApproverTimeout is the Approver of the rejection the expiry sweep closes an
// unanswered checkpoint with (Phase 35).
const ApproverTimeout = "system:timeout"

// ReasonQuotaUnanswered is the EscalationReason on the audit row of a
// quota_tradeoff checkpoint the sweep closed. The row keeps the rejection's
// kind; the reason says no person decided anything (Phase 53 step 6).
const ReasonQuotaUnanswered = "quota_question_expired"

// The choices a person can make at a checkpoint.
const (
	ChoiceApprove = "approve"
	ChoiceReject  = "reject"
	ChoiceModify  = "modify"
	// ChoiceAlreadyDelivered ends a one-shot objective as done without acting
	// on the plan, and is not a rejection. Only a checkpoint that lists it in
	// its options offers it.
	ChoiceAlreadyDelivered = "already_delivered"
)

// planChoices are what a loop's checkpoint offers when it recorded no options
// of its own.
var planChoices = []string{ChoiceApprove, ChoiceReject, ChoiceModify}

// ValidateChoice refuses a choice the checkpoint did not offer. A checkpoint
// names its own options (a plan's approve, reject, modify; a budget's
// approve, reject; a stall's resume, pause, investigate); one that recorded
// none is a plan's. Reject is accepted on every checkpoint: it closes one
// without taking any of its options, which is what an expiry and a stop do
// whatever was offered. The loop runner reads every choice other than reject or
// modify as an approval, so an unrecognised one (a typo such as "deny", a
// capitalised "Approve", an empty field) would approve the very plan it was
// sent to refuse; it is refused here instead, before anything is recorded or
// delivered.
func ValidateChoice(choice string, options []string) error {
	if len(options) == 0 {
		options = planChoices
	}
	if choice == ChoiceReject || slices.Contains(options, choice) {
		return nil
	}
	return fmt.Errorf("%w: decision %q is not one of this checkpoint's options (%s)",
		coreerrors.ErrInvalidInput, choice, strings.Join(options, ", "))
}

// ValidateQuotaDecision holds the quota fields to a modify on a quota_tradeoff
// checkpoint, and that modify to the quota fields: it must set a reserve
// priority of at least 1 or an order of distinct objectives, and nothing else
// (Phase 53 step 6). reason is the checkpoint's. Whether the objectives exist
// is the caller's to check.
func ValidateQuotaDecision(reason string, d Decision) error {
	var m Modifications
	if d.Modifications != nil {
		m = *d.Modifications
	}
	refuse := func(why string) error {
		return fmt.Errorf("%w: %s", coreerrors.ErrInvalidInput, why)
	}
	if reason != ReasonQuotaTradeoff || d.Choice != ChoiceModify {
		if m.QuotaReservePriority != nil || m.QuotaOrder != nil {
			return refuse("quota_reserve_priority and quota_order are for a modify on a quota_tradeoff checkpoint")
		}
		return nil
	}
	switch {
	case m.QuotaReservePriority == nil && len(m.QuotaOrder) == 0:
		return refuse("a quota modify needs quota_reserve_priority or quota_order")
	case m.QuotaReservePriority != nil && *m.QuotaReservePriority < 1:
		return refuse("quota_reserve_priority must be at least 1")
	case m.RemovedActions != nil || m.AddedConstraints != nil || m.RevisedConfidence != nil:
		return refuse("a quota modify takes quota_reserve_priority and quota_order only")
	}
	for i, id := range m.QuotaOrder {
		if strings.TrimSpace(id) == "" || slices.Contains(m.QuotaOrder[:i], id) {
			return refuse("quota_order must list each objective once, by its ID")
		}
	}
	return nil
}

type Decision struct {
	Choice        string         `json:"choice"`
	Note          string         `json:"note,omitempty"`
	Approver      string         `json:"approver,omitempty"` // operator name/id for the audit trail
	Modifications *Modifications `json:"modifications,omitempty"`
}

type Event struct {
	ID          string
	ObjectiveID objective.ObjectiveID
	Summary     string
	Options     []string
	Timestamp   time.Time
}
