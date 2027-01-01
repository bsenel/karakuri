package llm

import (
	"context"
	"testing"
)

// The replies below are written by hand from the Anthropic API's documented
// usage fields, except the one in TestModelCallUsage_CLIReadsACapturedReply,
// which is real.
func completeWithStubReply(t *testing.T, reply string) CompletionResponse {
	t.Helper()
	bin, _ := writeStubBinary(t, "claude", "printf '%s\\n' '"+reply+"'")
	resp, err := newClaudeCLI(bin, nil).complete(context.Background(), CompletionRequest{
		Messages: []Message{{Role: "user", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	return resp
}

func wantUsage(t *testing.T, got Usage, input, cacheRead, cacheWrite, output *int) {
	t.Helper()
	for _, c := range []struct {
		name      string
		got, want *int
	}{
		{"input", got.InputTokens, input},
		{"cache read", got.CacheReadTokens, cacheRead},
		{"cache write", got.CacheWriteTokens, cacheWrite},
		{"output", got.OutputTokens, output},
	} {
		switch {
		case c.want == nil && c.got != nil:
			t.Errorf("%s tokens = %d, want unknown", c.name, *c.got)
		case c.want != nil && c.got == nil:
			t.Errorf("%s tokens unknown, want %d", c.name, *c.want)
		case c.want != nil && *c.got != *c.want:
			t.Errorf("%s tokens = %d, want %d", c.name, *c.got, *c.want)
		}
	}
}

func TestModelCallUsage_CLIReadsTheCacheFields(t *testing.T) {
	resp := completeWithStubReply(t, `{"result":"ok","usage":{"input_tokens":12,"cache_read_input_tokens":300,"cache_creation_input_tokens":40,"output_tokens":7}}`)
	n := func(v int) *int { return &v }
	wantUsage(t, resp.Usage, n(12), n(300), n(40), n(7))
	// The existing fields keep their meaning: the cache counts are not added.
	if resp.InputTokens != 12 || resp.OutputTokens != 7 || resp.TokensUsed != 19 {
		t.Errorf("input/output/used = %d/%d/%d, want 12/7/19", resp.InputTokens, resp.OutputTokens, resp.TokensUsed)
	}
}

// Captured on 2027-01-01 from Claude Code 2.1.358 with
// `claude --print --output-format json --model haiku "Reply with ok"`. Fields
// outside `usage` that the parser does not read were removed from it.
func TestModelCallUsage_CLIReadsACapturedReply(t *testing.T) {
	resp := completeWithStubReply(t, `{"type": "result", "subtype": "success", "is_error": false, "num_turns": 1, "result": "ok", "stop_reason": "end_turn", "usage": {"input_tokens": 2, "cache_creation_input_tokens": 13165, "cache_read_input_tokens": 9502, "output_tokens": 4, "output_tokens_details": {"thinking_tokens": 0}, "server_tool_use": {"web_search_requests": 0, "web_fetch_requests": 0}, "service_tier": "standard", "cache_creation": {"ephemeral_1h_input_tokens": 13165, "ephemeral_5m_input_tokens": 0}, "inference_geo": "global", "iterations": [{"input_tokens": 2, "output_tokens": 4, "cache_read_input_tokens": 9502, "cache_creation_input_tokens": 13165, "cache_creation": {"ephemeral_5m_input_tokens": 0, "ephemeral_1h_input_tokens": 13165}, "type": "message"}], "speed": "standard", "fallback_credit": null}}`)
	n := func(v int) *int { return &v }
	wantUsage(t, resp.Usage, n(2), n(9502), n(13165), n(4))
}

func TestModelCallUsage_CLIKeepsAReportedZeroAndLeavesTheRestUnknown(t *testing.T) {
	resp := completeWithStubReply(t, `{"result":"ok","usage":{"input_tokens":0,"output_tokens":7}}`)
	n := func(v int) *int { return &v }
	wantUsage(t, resp.Usage, n(0), nil, nil, n(7))
}

// A reply the CLI marked as failed can still have used tokens.
func TestModelCallUsage_CLIKeepsTheUsageOfAFailedReply(t *testing.T) {
	const reply = `{"result":"refused","is_error":true,"usage":{"input_tokens":12,"output_tokens":7}}`
	for name, exit := range map[string]string{"exit 0": "0", "exit 1": "1"} {
		bin, _ := writeStubBinary(t, "claude", "printf '%s\\n' '"+reply+"'; exit "+exit)
		resp, err := newClaudeCLI(bin, nil).complete(context.Background(), CompletionRequest{})
		if err == nil {
			t.Fatalf("%s: want an error", name)
		}
		n := func(v int) *int { return &v }
		wantUsage(t, resp.Usage, n(12), nil, nil, n(7))
	}
}

func TestModelCallUsage_CLIWithNoUsageIsUnknownThoughTokensUsedIsEstimated(t *testing.T) {
	resp := completeWithStubReply(t, `{"result":"twelve bytes"}`)
	wantUsage(t, resp.Usage, nil, nil, nil, nil)
	if resp.TokensUsed != len("twelve bytes")/4 {
		t.Errorf("TokensUsed = %d, want the estimate %d", resp.TokensUsed, len("twelve bytes")/4)
	}
}
