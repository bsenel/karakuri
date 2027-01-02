package environment

import (
	"context"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
)

type EnvironmentID string

type Environment interface {
	ID() EnvironmentID
	Domain() string

	Observe(ctx context.Context, q ObservationQuery) (Observation, error)
	Act(ctx context.Context, a Action) (ActionResult, error)
	Subscribe(ctx context.Context, f EventFilter) (<-chan EnvironmentEvent, error)
	Snapshot(ctx context.Context) (EnvironmentSnapshot, error)
}

// Trust says who wrote what a payload carries.
//
// It is declared by the environment that built the payload, the way
// Capability.Writes and Factory.Serves are declared, and for the same
// reason: the environment is the only party that knows. The loop does not, and
// deriving it from an EnvID would be the name-suffix mistake ADR 019 exists to
// record — `software.env.communication` reads like prose and returns an adapter
// name when no channel is filtered, while `software.env.git` reads like
// infrastructure and carries proposal titles a stranger typed.
//
// The distinction is about authorship, not about correctness or confidence. A
// commit SHA an operator's GitHub returns is TrustOperator even if it is wrong;
// a Slack message is TrustThirdParty even if a colleague wrote it. What the
// decision policy does with it is escalate — never rank prose by how suspicious
// it reads.
type Trust string

const (
	// TrustOperator is the zero value, and means the payload is
	// infrastructure an operator configured: a commit list, an adapter name,
	// a metric, a file this deployment was pointed at.
	//
	// The zero value is the trusted one, and that is a real cost worth stating
	// rather than hiding: a payload carrying somebody else's prose that forgets
	// to say so is trusted. The alternative — untrusted by default — would
	// escalate every plan in every deployment until each of the ~20 shipped
	// environments was labelled, which is the kind of default an operator
	// switches off. Whether a pack has labelled itself honestly is not
	// decidable from outside the pack (see docs/adr/021); conformance checks
	// that the label it is given changes the outcome, which is the part that
	// can be checked.
	TrustOperator Trust = ""

	// TrustOperatorStated is TrustOperator said out loud. It means the same
	// thing, and IsThirdParty is false for it, but it survives a gateway that
	// reads a pack's result stating no trust as third party (ADR 028 section
	// b): a pack's tool whose result holds only what the pack or the plan
	// wrote states it, so the gateway does not escalate every later plan.
	TrustOperatorStated Trust = "operator"

	// TrustThirdParty means the payload carries text somebody outside this
	// deployment wrote: a proposal title, an issue body, a chat message, a
	// scraped page. A plan built while such material is in evidence escalates,
	// whatever autonomy its agent has earned.
	TrustThirdParty Trust = "third_party"
)

// IsThirdParty reports whether this payload carries somebody else's writing.
// Anything that is not explicitly TrustThirdParty is treated as the operator's
// own infrastructure — see the note on TrustOperator.
func (t Trust) IsThirdParty() bool { return t == TrustThirdParty }

type ObservationQuery struct {
	Filter map[string]any
	Limit  int
}

type Observation struct {
	EnvID     EnvironmentID
	State     map[string]any
	Version   string // SHA of this observation
	Timestamp time.Time

	// Trust says who wrote State. Zero value is the operator's own
	// infrastructure; an environment that returns a third party's prose says
	// so, and the loop escalates any plan drafted while it is in evidence.
	Trust Trust

	// Delivered is the work this observation says is already done, so a plan
	// that would do it again is asked about before it runs (Phase 44 step 3).
	Delivered []DeliveredWork
}

// DeliveredWork is one piece of work an environment saw delivered. What a Ref
// names is the domain's business; the core only matches it against a plan.
type DeliveredWork struct {
	// Ref names the work as a plan would, such as "phase 44 step 5".
	Ref string
	// Where says where it was seen delivered, such as "proposal #12".
	Where string
	// SHAs are the commits that delivered it, when the source names any.
	SHAs []string
}

type Action struct {
	CapabilityID capability.CapabilityID
	Params       map[string]any
}

type ActionResult struct {
	Success      bool
	StateDelta   map[string]any
	ArtifactSHAs []string // any VFS blobs produced
	Error        string

	// Trust says who wrote StateDelta, and it is on this type as well as on
	// Observation because the act path is where the wider surface actually is.
	// researchEnv scrapes pages and returns them here; observation carries only
	// whether its adapter is wired. A phase that marked observations alone
	// would have left the larger hole open.
	Trust Trust

	// Measurements are the named numbers a verifier computed, typed so that
	// a measured criterion never has to scrape one out of StateDelta or prose.
	Measurements []Measurement

	// BoundsViolation is set when the action ran and did something outside
	// the bounds it declared, such as a push to a ref it never named (Phase 40
	// step 3). Typed so the loop never has to read it out of Error's text.
	BoundsViolation *BoundsViolation

	// OutcomeUnknown is set when a write's request may have been sent and the
	// call ended by deadline or cancellation, so whether it happened is not
	// known (Phase 55 step 2). Success is false whenever it is set, so an
	// unknown outcome never counts as success.
	OutcomeUnknown bool

	// HeadMoved is set when a write was refused only because the commit it was
	// made for is no longer the head of what it writes to (EB-029).
	HeadMoved bool

	// AgentRuns is one entry for each coding agent run the action started
	// (Phase 54 step 1b). The environment reports them; the loop records them.
	AgentRuns []CodingAgentRun
}

// CodingAgentRun is what one coding agent run was asked and what it reported
// using.
type CodingAgentRun struct {
	Adapter string
	// Model is the requested model, empty when none was.
	Model       string
	PromptBytes int
	Failed      bool
	Usage       TokenUsage
}

// TokenUsage is the token counts a run reported. A nil count is one that was
// not reported, which is not the same as zero.
type TokenUsage struct {
	InputTokens      *int
	CacheReadTokens  *int
	CacheWriteTokens *int
	OutputTokens     *int
}

// BoundsViolation is what an action did outside its declared bounds. Refs
// names each ref that moved outside them; Reason is the sentence an operator
// reads.
type BoundsViolation struct {
	Reason string
	Refs   []string
}

// Measurement is one named number a verifier emitted. Which names exist is a
// pack's business; the core knows only the shape (Phase 41, decision 2).
type Measurement struct {
	Name   string
	Value  float64
	Unit   string
	Source string
	// Trust says who wrote the number. A figure read out of somebody else's
	// text is TrustThirdParty, and it cannot settle a required criterion.
	Trust Trust
}

type EventFilter struct {
	Kinds []string
}

type EnvironmentEvent struct {
	EnvID     EnvironmentID
	Kind      string
	Delta     map[string]any
	Timestamp time.Time
}

type EnvironmentSnapshot struct {
	SHA       string
	EnvID     EnvironmentID
	State     map[string]any
	Timestamp time.Time
}
