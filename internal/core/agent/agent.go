package agent

import (
	"context"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
)

type AgentID string

type ReasoningStrategy string

const (
	ReasoningChainOfThought ReasoningStrategy = "chain_of_thought"
	ReasoningTreeOfThought  ReasoningStrategy = "tree_of_thought"
	ReasoningReAct          ReasoningStrategy = "react"
	ReasoningReflexion      ReasoningStrategy = "reflexion"
)

type Definition struct {
	ID                AgentID
	Name              string
	Domain            string
	Capabilities      []capability.CapabilityID
	Memory            MemoryConfig
	ReasoningStrategy ReasoningStrategy
	Authority         AuthorityBounds
	LLMHints          capability.LLMHints
}

// UnlimitedActions opts an agent out of the autonomous-action cap. It is
// deliberately not the zero value: an AuthorityBounds nobody filled in should
// permit nothing, so that forgetting to set bounds fails toward asking.
const UnlimitedActions = -1

type AuthorityBounds struct {
	// MaxAutonomousActions caps how many actions a plan may carry out
	// without a human. Zero means none — the plan is drafted and
	// escalated. Use UnlimitedActions for no cap.
	MaxAutonomousActions int
	RequiresApprovalFor  []capability.CapabilityID
	CanDelegate          bool
	CanModifyObjective   bool
	ConfidenceThreshold  float64 // below this, escalate to human
	// ActionLimits bound the values a planned action's named parameters may
	// hold. Empty means no limit, which is how every plan was treated before.
	ActionLimits []ActionLimit
	// RefuseOutsideLimits makes a plan outside ActionLimits a refusal rather
	// than an escalation: the iteration ends with a bounds refusal in the
	// audit log and no checkpoint. The supervisor sets it at the rungs that
	// act, so a mechanical check is not handed back to a person (Phase 40
	// step 2). False keeps step 1's escalation.
	RefuseOutsideLimits bool
}

type MemoryConfig struct {
	WorkingWindowSize int           `json:"working_window_size,omitempty"`
	EpisodicRetention time.Duration `json:"episodic_retention,omitempty"`
	SemanticEnabled   bool          `json:"semantic_enabled,omitempty"`
	ProceduralEnabled bool          `json:"procedural_enabled,omitempty"`
}

// Agent is a runtime handle produced by AgentFactory per loop invocation.
type Agent interface {
	Run(ctx context.Context, input Input) (Output, error)
	Stream(ctx context.Context, input Input) (<-chan OutputChunk, error)
}

type Input struct {
	Objective   any // objective.Objective — avoids import cycle; cast in feature layer
	WorldState  any // loop.WorldState
	Memory      []MemoryEntry
	LoopContext any // loop.LoopContext
	Task        string
	Call        Call // what the call is for; recorded, never rendered
}

type Output struct {
	Content    string
	Actions    []any // []environment.Action
	Confidence float64
	TokensUsed int
	Reasoning  string // chain-of-thought trace

	// Provider and Model say who served the call. They exist so spend can be
	// attributed — "which provider did this month go to" is unanswerable from a
	// token count alone — and they are empty for any agent that does not reach
	// a model.
	Provider string
	Model    string
	// AnsweredModel is the model id the provider's response named, empty when
	// it named none; Model is the one that was requested.
	AnsweredModel string
}

type OutputChunk struct {
	Content string
	Done    bool
	Err     error
}

type MemoryEntry struct {
	ID         string     `json:"id"`
	AgentID    AgentID    `json:"agent_id"`
	TwinID     string     `json:"twin_id,omitempty"`
	Tier       string     `json:"tier"`
	Domain     string     `json:"domain,omitempty"`
	Content    string     `json:"content"`
	Embedding  []float32  `json:"embedding,omitempty"`
	Confidence float64    `json:"confidence"`
	Sources    []string   `json:"sources,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
}
