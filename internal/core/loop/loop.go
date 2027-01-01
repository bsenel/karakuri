package loop

import (
	"time"

	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/memory"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/twin"
)

type Step string

const (
	StepObserve Step = "observe"
	StepReason  Step = "reason"
	StepDecide  Step = "decide"
	StepAct     Step = "act"
	StepVerify  Step = "verify"
	StepLearn   Step = "learn"
)

type Request struct {
	Objective objective.Objective
	Twin      twin.DigitalTwin
	Agent     agent.Definition
	MaxIter   int // hard cap; default 50

	// AutonomyRung is the rung a standing objective was reconciled at. Empty
	// for a one-shot run, which has no ladder to stand on.
	AutonomyRung objective.AutonomyLevel

	// Resume is what the pass that follows a cut-off one is given (Phase 40
	// step 9a): nil unless the previous pass ended waiting_for_quota or
	// interrupted_by_restart.
	Resume *Resume

	// Unblock is the one blocker the stream's next pass is asked to diagnose
	// and fix (Phase 40 step 14b): nil when the stream is blocked on nothing
	// a pass can fix. The loop only shows it to the planner.
	Unblock *Unblock

	// SetAside are the blockers the stream set aside and went on without
	// (Phase 40 step 14d): empty when none is. The loop only shows them to
	// the planner.
	SetAside []SetAside

	// Held is what the provider's quota held back before this pass (Phase 53
	// step 6): nil unless the passes before it did not start for quota.
	Held *Held
}

// Held is the run of passes the provider's quota held, as the next pass is
// told of it.
type Held struct {
	// Reason is why they were held.
	Reason string
	// Trigger and Drift are what had been due for the first of them.
	Trigger string
	Drift   bool
	// Since is when the first was held, Until the time the last was held until.
	Since, Until time.Time
}

// Unblock is a blocker, as the planner is shown it. The core names no domain:
// Kind and Subject are the stream's own words, and Remedy is the text its pack
// declared for that kind, empty where it declared none.
type Unblock struct {
	Kind      string
	Subject   string
	Count     int
	FirstSeen time.Time
	LastSeen  time.Time
	Remedy    string
	// Proposal is the number of the stream's open proposal, 0 where it has
	// none. The planner is told to post its diagnosis there (step 14b).
	Proposal int
	// Recalled are the confirmed remedies stored for blockers of Kind, shown
	// to the planner as hints that give no authority (step 14b).
	Recalled []string
}

// SetAside is a blocker set aside, as the planner is told of it.
type SetAside struct {
	Kind    string
	Subject string
	// At is when it was set aside.
	At time.Time
}

// Resume is the stream's line of work and the work the cut-off pass left unsettled,
// so the next pass plans only what is left.
type Resume struct {
	// Ref is the stream's line of work the cut-off pass worked on.
	Ref string
	// Commits are the commits on Ref ahead of its base. Meaningful only
	// when CommitsUnreadable is empty: an empty list then means none.
	Commits []string
	// CommitsUnreadable says why the commits could not be read; set, the
	// planner is told it does not know what Ref holds.
	CommitsUnreadable string
	// Unsettled are the ids of the success criteria the cut-off pass had not
	// settled as met.
	Unsettled []string
}

type Result struct {
	LoopID       string                    `json:"loop_id"`
	ObjectiveID  objective.ObjectiveID     `json:"objective_id"`
	Status       objective.ObjectiveStatus `json:"status"`
	Iterations   []Iteration               `json:"iterations,omitempty"`
	CriteriaMet  float64                   `json:"criteria_met"`
	CheckpointID *string                   `json:"checkpoint_id,omitempty"`
	LearnedFacts []memory.Entry            `json:"learned_facts,omitempty"`

	// ReadThirdParty is true when the run read an observation or an action
	// result whose Trust was third_party (Phase 46, ADR 021). Reconcile
	// carries it to the pass's Outcome.
	ReadThirdParty bool `json:"read_third_party,omitempty"`
}

type Iteration struct {
	Number     int
	Step       Step
	Input      any
	Output     any
	TokensUsed int
	Duration   time.Duration
	Timestamp  time.Time
}

type WorldState struct {
	Observations []environment.Observation
	Version      string // composite SHA of all observation SHAs
	Timestamp    time.Time

	// Blind names the environments whose Observe returned an error, so that
	// "saw nothing" and "could not see" are distinguishable from outside.
	//
	// They used to be dropped with a bare `continue`, which made an
	// environment that went blind look exactly like one that looked and found
	// the world unchanged. The outer loop refused that conflation in Phase 20
	// — reconcile.Fingerprint.Blind, same name for the same reason — and the
	// inner loop never learned it.
	Blind []string
}

type Context struct {
	ObjectiveID objective.ObjectiveID
	TwinID      string
	Iteration   int
	PriorSteps  []Iteration
}

type Status struct {
	LoopID      string                `json:"loop_id"`
	ObjectiveID objective.ObjectiveID `json:"objective_id"`
	Step        Step                  `json:"step"`
	Iteration   int                   `json:"iteration"`
	CriteriaMet float64               `json:"criteria_met"`
	Paused      bool                  `json:"paused"`
	// Stopped, StoppedBy, StopReason and StoppedAt say that somebody stopped
	// the run, who, why and when, so a console shows a stopped loop as
	// stopped rather than as completed (Phase 37 step 6).
	Stopped    bool       `json:"stopped,omitempty"`
	StoppedBy  string     `json:"stopped_by,omitempty"`
	StopReason string     `json:"stop_reason,omitempty"`
	StoppedAt  *time.Time `json:"stopped_at,omitempty"`
}
