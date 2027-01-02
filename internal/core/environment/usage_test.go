package environment

import (
	"encoding/json"
	"reflect"
	"testing"
)

// A result is kept and passed on as JSON: an unknown count must not come back
// as a zero, nor a zero as unknown.
func TestUsageUnknownAndZeroSurviveJSON(t *testing.T) {
	zero, output := 0, 12
	want := ActionResult{AgentRuns: []CodingAgentRun{{
		Adapter: "claude_code", Model: "sonnet", PromptBytes: 3, Failed: true,
		Usage: TokenUsage{CacheReadTokens: &zero, OutputTokens: &output},
	}}}

	body, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	var got ActionResult
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !reflect.DeepEqual(got.AgentRuns, want.AgentRuns) {
		t.Errorf("runs after JSON = %+v, want %+v", got.AgentRuns, want.AgentRuns)
	}
}
