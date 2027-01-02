package objective

import (
	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
)

type Template struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	Domain      string    `json:"domain"`
	Risk        RiskClass `json:"risk"`
	// Priority is the priority an objective built from this template takes
	// when its request sets none; higher is more urgent. It orders the
	// standing streams when they share the quota (Phase 40 step 9).
	Priority        int                `json:"priority,omitempty"`
	SuccessCriteria []Criterion        `json:"success_criteria,omitempty"`
	Constraints     []Constraint       `json:"constraints,omitempty"`
	SuggestedAgents []agent.Definition `json:"suggested_agents,omitempty"`
	// ActionLimits bound what an action of an objective built from this
	// template may hold. The supervisor adds them to the agent definition's
	// own limits, so a template narrows an agent's authority and never widens
	// it (Phase 40 step 2).
	ActionLimits []agent.ActionLimit `json:"action_limits,omitempty"`
	// BlockerRemedies maps a blocker kind to the text the pack declares as its
	// remedy; the stream's next pass is given the one for its blocker (Phase
	// 40 step 14b). A kind with no entry has no declared remedy.
	BlockerRemedies map[string]string `json:"blocker_remedies,omitempty"`
	// BlockerAttempts is how many failed diagnose-and-fix passes on the same
	// blocker the stream makes before it hands the blocker to the backlog (Phase
	// 40 step 14c) and then stops, or, for a blocker naming one item, sets it
	// aside where WorkEnvironment says there may be other work (step 14d); 0
	// means DefaultBlockerAttempts.
	BlockerAttempts int `json:"blocker_attempts,omitempty"`
	// BlockerRecurrenceWindow is the Go duration inside which a blocker cleared
	// for the second time on the same subject (any subject for
	// pushed_refs_violation) is handed to the backlog (Phase 40 step 14c,
	// EB-023); empty means DefaultBlockerRecurrenceWindow.
	BlockerRecurrenceWindow string `json:"blocker_recurrence_window,omitempty"`
	// WorkEnvironment is the ID of the environment whose has_work says whether
	// this stream has other work (Phase 40 step 14d). A stream may observe
	// environments that report other streams' work, so only this one counts.
	// Empty means the stream cannot tell, and stops on a spent blocker, as it
	// does on one whose subject names no one item (verify_failed among them).
	WorkEnvironment string `json:"work_environment,omitempty"`
	// TakesHandovers says that streams built from this template file what
	// other streams hand over (Phase 40 step 14d).
	TakesHandovers bool `json:"takes_handovers,omitempty"`
	// PassAllowance declares that one pass of the stream may do only so much
	// (EB-029). Nil declares nothing.
	PassAllowance *PassAllowance `json:"pass_allowance,omitempty"`
}

// PassAllowance is how much one pass may do toward a criterion that stays not
// met while items wait: each successful action of one of Capabilities uses one
// of Limit, and Verifier is what settles that criterion (EB-029). The state
// delta of such an action's result names what it acted on: a pass whose actions
// all repeat earlier deltas of the stream moved nothing.
type PassAllowance struct {
	Verifier     capability.CapabilityID   `json:"verifier"`
	Capabilities []capability.CapabilityID `json:"capabilities"`
	Limit        int                       `json:"limit"`
}

// The defaults of a template that declares no blocker limits (Phase 40 step
// 14c): three attempts, as a first guess, and a week.
const (
	DefaultBlockerAttempts         = 3
	DefaultBlockerRecurrenceWindow = "168h"
)
