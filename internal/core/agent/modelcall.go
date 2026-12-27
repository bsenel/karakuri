package agent

import "time"

// The kinds of model call the server makes (Phase 54 step 1a).
const (
	CallPlan     = "plan"
	CallRetry    = "retry"
	CallCritique = "critique"
	CallRevise   = "revise"
	CallJudge    = "judge"
	CallReport   = "report"
	CallEval     = "eval"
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

// ModelCallRecord is one model call made by the server. A nil token count is
// one the provider did not report, which is not the same as zero.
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
