package cliagent

import (
	"context"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/core/environment"
)

// Phase 54 step 1b: the token counts of a Claude Code run are read from the
// usage of its closing result event.
//
// usageCapturedEvent is a real final event. The other events in this file are
// written by hand from the API's documentation of the usage fields.

// Captured from Claude Code 2.1.358 on 2027-01-01 (stream-json). Fields outside
// `usage` which the parser does not read were removed.
const usageCapturedEvent = `{"type": "result", "subtype": "success", "is_error": false, "num_turns": 1, "result": "ok", "stop_reason": "end_turn", "usage": {"input_tokens": 2, "cache_creation_input_tokens": 13165, "cache_read_input_tokens": 9502, "output_tokens": 4, "output_tokens_details": {"thinking_tokens": 0}, "server_tool_use": {"web_search_requests": 0, "web_fetch_requests": 0}, "service_tier": "standard", "cache_creation": {"ephemeral_1h_input_tokens": 13165, "ephemeral_5m_input_tokens": 0}, "inference_geo": "global", "iterations": [{"input_tokens": 2, "output_tokens": 4, "cache_read_input_tokens": 9502, "cache_creation_input_tokens": 13165, "cache_creation": {"ephemeral_5m_input_tokens": 0, "ephemeral_1h_input_tokens": 13165}, "type": "message"}], "speed": "standard", "fallback_credit": null}}`

const usageSaid = `{"type":"assistant","message":{"content":[{"type":"text","text":"done"}]}}`

const usageAllFour = `{"type":"result","subtype":"success","result":"done",` +
	`"usage":{"input_tokens":7321,"cache_read_input_tokens":8432,"cache_creation_input_tokens":9543,"output_tokens":6210}}`

func usageCount(n int) *int { return &n }

func allFourUsage() environment.TokenUsage {
	return environment.TokenUsage{
		InputTokens: usageCount(7321), CacheReadTokens: usageCount(8432),
		CacheWriteTokens: usageCount(9543), OutputTokens: usageCount(6210),
	}
}

// usageRun delegates to a stub CLI that prints lines and exits with exitCode.
func usageRun(t *testing.T, exitCode int, lines ...string) (DelegateOutput, error) {
	t.Helper()
	bin := newPrintingStubCLI(t, strings.Join(lines, "\n"), exitCode)
	return NewClaudeCode(bin).Delegate(context.Background(), DelegateInput{Prompt: "p", WorktreePath: t.TempDir()})
}

// wantUsage compares the counts, telling an unknown one from a zero.
func wantUsage(t *testing.T, got, want environment.TokenUsage) {
	t.Helper()
	show := func(n *int) string {
		if n == nil {
			return "unknown"
		}
		return strconv.Itoa(*n)
	}
	for _, c := range []struct {
		name      string
		got, want *int
	}{
		{"input", got.InputTokens, want.InputTokens},
		{"cache read", got.CacheReadTokens, want.CacheReadTokens},
		{"cache write", got.CacheWriteTokens, want.CacheWriteTokens},
		{"output", got.OutputTokens, want.OutputTokens},
	} {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s tokens = %s, want %s", c.name, show(c.got), show(c.want))
		}
	}
}

func TestClaudeCode_UsageIsReadFromTheResultEvent(t *testing.T) {
	out, err := usageRun(t, 0, usageSaid, usageAllFour)
	if err != nil {
		t.Fatalf("Delegate: %v", err)
	}
	wantUsage(t, out.Usage, allFourUsage())
}

func TestClaudeCode_UsageIsReadFromACapturedFinalEvent(t *testing.T) {
	out, err := usageRun(t, 0, usageCapturedEvent)
	if err != nil {
		t.Fatalf("Delegate: %v", err)
	}
	wantUsage(t, out.Usage, environment.TokenUsage{
		InputTokens: usageCount(2), CacheReadTokens: usageCount(9502),
		CacheWriteTokens: usageCount(13165), OutputTokens: usageCount(4),
	})
}

func TestClaudeCode_UsageLeftOutIsUnknownNotZero(t *testing.T) {
	out, err := usageRun(t, 0, usageSaid, `{"type":"result","subtype":"success","result":"done"}`)
	if err != nil {
		t.Fatalf("Delegate: %v", err)
	}
	wantUsage(t, out.Usage, environment.TokenUsage{})
}

// Each field is optional on its own, and a reported zero stays a zero.
func TestClaudeCode_UsageReportedZeroStaysZeroBesideAMissingCount(t *testing.T) {
	out, err := usageRun(t, 0, usageSaid,
		`{"type":"result","subtype":"success","result":"done","usage":{"input_tokens":0,"output_tokens":12}}`)
	if err != nil {
		t.Fatalf("Delegate: %v", err)
	}
	wantUsage(t, out.Usage, environment.TokenUsage{InputTokens: usageCount(0), OutputTokens: usageCount(12)})
}

func TestClaudeCode_UsageOfAFailedRunIsKept(t *testing.T) {
	failed := strings.Replace(usageAllFour, `"subtype":"success"`, `"subtype":"error","is_error":true`, 1)
	out, err := usageRun(t, 1, usageSaid, failed)
	if err == nil {
		t.Fatal("expected an error from a CLI that exits 1")
	}
	wantUsage(t, out.Usage, allFourUsage())
}

func TestClaudeCode_UsageOfARunWithNoResultEventIsUnknown(t *testing.T) {
	out, err := usageRun(t, 1, usageSaid)
	if err == nil {
		t.Fatal("expected an error from a CLI that exits 1")
	}
	wantUsage(t, out.Usage, environment.TokenUsage{})
}

// The counts are the record's, not something the run said.
func TestClaudeCode_UsageStaysOutOfSummaryAndRawOutput(t *testing.T) {
	out, err := usageRun(t, 0, usageSaid, usageAllFour)
	if err != nil {
		t.Fatalf("Delegate: %v", err)
	}
	wantUsage(t, out.Usage, allFourUsage())
	for name, text := range map[string]string{"Summary": out.Summary, "RawOutput": out.RawOutput} {
		for _, leak := range []string{"input_tokens", "output_tokens", "7321", "8432", "9543", "6210"} {
			if strings.Contains(text, leak) {
				t.Errorf("%s carries the usage (%q): %q", name, leak, text)
			}
		}
	}
}
