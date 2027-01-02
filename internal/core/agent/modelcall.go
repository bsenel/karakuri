package agent

import "time"

// The kinds of model call that are recorded (Phase 54 steps 1a and 1b).
const (
	CallPlan     = "plan"
	CallRetry    = "retry"
	CallCritique = "critique"
	CallRevise   = "revise"
	CallJudge    = "judge"
	CallReport   = "report"
	CallEval     = "eval"
	// CallCodingAgent is a coding agent CLI's run, which the loop records from
	// the action's result (Phase 54 step 1b).
	CallCodingAgent = "coding agent"
	// CallUnknown is what a call that named no kind is recorded as, so a
	// forgotten caller shows.
	CallUnknown = "unknown"
)

// Call is what the caller says one model call is for. It is for the record of
// the call only and never reaches the prompt.
type Call struct {
	Kind        string
	ObjectiveID string
	LoopID      string
	Iteration   int
}

// ModelCallRecord is one model call made by the server, or one coding agent
// run, which may hold several model calls. A nil token count is one that was
// not reported, which is not the same as zero. For a coding agent run
// UserBytes counts the prompt it was given, and SystemBytes is 0 because the
// bytes of the system prompt the CLI adds are not known.
type ModelCallRecord struct {
	Call
	Provider string
	// Model is the requested model id, empty when the adapter cannot say.
	Model            string
	SystemBytes      int
	UserBytes        int
	InputTokens      *int
	CacheReadTokens  *int
	CacheWriteTokens *int
	OutputTokens     *int
	Failed           bool
	At               time.Time
}

// ModelCallFilter says which records a sum adds up.
type ModelCallFilter struct {
	// Since is inclusive and Until exclusive; a zero time does not bound.
	Since time.Time
	Until time.Time
	// ObjectiveID keeps one objective's calls. Empty keeps all.
	ObjectiveID string
	// LoopID keeps one loop's calls. Empty keeps all.
	LoopID string
	// ObjectiveIDs is what the caller may see. Nil does not narrow, so records
	// without an objective are counted; an empty set matches nothing.
	ObjectiveIDs []string
}

// ModelCallTokenSum is one token type over many calls.
type ModelCallTokenSum struct {
	// Sum adds the reported counts. It is nil when no call reported one.
	Sum          *int64 `json:"sum"`
	UnknownCalls int64  `json:"unknown_calls"`
}

// ModelCallTotals is what a set of calls adds up to.
type ModelCallTotals struct {
	Calls            int64             `json:"calls"`
	Failed           int64             `json:"failed"`
	SystemBytes      int64             `json:"system_bytes"`
	UserBytes        int64             `json:"user_bytes"`
	InputTokens      ModelCallTokenSum `json:"input_tokens"`
	CacheReadTokens  ModelCallTokenSum `json:"cache_read_tokens"`
	CacheWriteTokens ModelCallTokenSum `json:"cache_write_tokens"`
	OutputTokens     ModelCallTokenSum `json:"output_tokens"`
}

// ModelCallSum is the totals of one kind of call.
type ModelCallSum struct {
	Kind string `json:"kind"`
	ModelCallTotals
}

// ModelCallTokenShare is the idle share of one token type. The idle calls are
// those of passes that ended with no action and nothing filed; the share is
// over all recorded calls of the filter, coding agent runs included.
type ModelCallTokenShare struct {
	// IdleTokens adds what the idle calls reported; nil when none reported.
	IdleTokens *int64 `json:"idle_tokens"`
	// Share is a fraction from 0 to 1, nil when there is no number to give.
	Share *float64 `json:"share"`
	// UnknownCalls is the calls that did not report this type, and
	// UnknownCodingAgentRuns the coding agent runs among them.
	UnknownCalls           int64 `json:"unknown_calls"`
	UnknownCodingAgentRuns int64 `json:"unknown_coding_agent_runs"`
	// Reason says why Share is nil.
	Reason string `json:"reason,omitempty"`
}

// ModelCallIdleShare is the idle share per token type: the types are not priced
// alike, so they are never added together.
type ModelCallIdleShare struct {
	InputTokens      ModelCallTokenShare `json:"input_tokens"`
	CacheReadTokens  ModelCallTokenShare `json:"cache_read_tokens"`
	CacheWriteTokens ModelCallTokenShare `json:"cache_write_tokens"`
	OutputTokens     ModelCallTokenShare `json:"output_tokens"`
}

// ModelCallReport is the sum of the records: one row per kind, sorted by kind,
// their total, and the idle share of it.
type ModelCallReport struct {
	Kinds     []ModelCallSum     `json:"kinds"`
	Total     ModelCallTotals    `json:"total"`
	IdleShare ModelCallIdleShare `json:"idle_share"`
}
