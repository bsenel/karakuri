package llm

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
)

// EB-012 (docs/roadmap.md). The Claude CLI's plan-limit refusal names when the
// limit resets, and the planner's adapter keeps it as RetryAfter. The forms are
// the ones the coding agent's adapter reads (untilClaudeReset in
// internal/platform/tools/cliagent/claude_quota.go): a time of day is its next
// occurrence, a date that has passed is not read, and a text without a zone is
// read in the clock's zone.

// fixRateLimitClock makes the adapter read a refusal at now.
func fixRateLimitClock(t *testing.T, now time.Time) {
	t.Helper()
	before := rateLimitClock
	rateLimitClock = func() time.Time { return now }
	t.Cleanup(func() { rateLimitClock = before })
}

type resetCase struct {
	name string
	text string
	now  time.Time
	want time.Duration
}

func resetCases(t *testing.T) []resetCase {
	t.Helper()
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatalf("load zone: %v", err)
	}
	const (
		zoned    = "You've hit your 5-hour limit · resets 2:20pm (Europe/Paris)"
		unzoned  = "You've hit your 5-hour limit · resets 5:50am"
		weekly   = "You've hit your weekly limit · resets Nov 18, 12pm"
		unparsed = "You've hit your 5-hour limit · resets soon"
	)
	return []resetCase{
		// The clock is in UTC and the text in Paris (UTC+1): 13:20Z.
		{"zoned, before the reset", zoned, time.Date(2026, 11, 15, 9, 40, 0, 0, time.UTC), 3*time.Hour + 40*time.Minute},
		{"zoned, after the reset", zoned, time.Date(2026, 11, 15, 13, 21, 0, 0, time.UTC), 23*time.Hour + 59*time.Minute},
		{"no zone, before the reset", unzoned, time.Date(2026, 11, 16, 5, 3, 0, 0, paris), 47 * time.Minute},
		{"no zone, after the reset", unzoned, time.Date(2026, 11, 16, 5, 51, 0, 0, paris), 23*time.Hour + 59*time.Minute},
		{"date, before the reset", weekly, time.Date(2026, 11, 15, 9, 26, 6, 0, paris), 74*time.Hour + 33*time.Minute + 54*time.Second},
		// A date that has passed is next year's, beyond any weekly window: not
		// read, rather than rolled to the next day or held for a year.
		{"date, after the reset", weekly, time.Date(2026, 11, 18, 13, 0, 0, 0, paris), 0},
		{"unreadable", unparsed, time.Date(2026, 11, 15, 9, 40, 0, 0, time.UTC), 0},
	}
}

// completeWithStubCLI runs one planner call through the CLI fallback, against a
// stub binary whose script is body, and returns the refusal.
func completeWithStubCLI(t *testing.T, body string) *coreerrors.ProviderRateLimitError {
	t.Helper()
	_, dir := writeStubBinary(t, "claude", body)
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("PATH", dir)
	p, err := NewClaudeProvider()
	if err != nil {
		t.Fatalf("constructor: %v", err)
	}
	_, err = p.Complete(context.Background(), CompletionRequest{Messages: []Message{{Role: "user", Content: "hi"}}})
	var rl *coreerrors.ProviderRateLimitError
	if !errors.As(err, &rl) {
		t.Fatalf("errors.As to *ProviderRateLimitError failed for %v", err)
	}
	return rl
}

func TestClaudeCLIRefusalCarriesTheResetItNames(t *testing.T) {
	// The three places the CLI puts its refusal. Each text holds an
	// apostrophe, so it is double-quoted in the shell.
	routes := map[string]string{
		"stderr": `printf '%%s\n' "%s" 1>&2
exit 1
`,
		"result on stdout, exit 1": `printf '%%s\n' "{\"type\":\"result\",\"is_error\":true,\"result\":\"%s\"}"
exit 1
`,
		"is_error reply, exit 0": `printf '%%s\n' "{\"type\":\"result\",\"is_error\":true,\"result\":\"%s\"}"
`,
	}
	for route, script := range routes {
		for _, tc := range resetCases(t) {
			t.Run(route+"/"+tc.name, func(t *testing.T) {
				fixRateLimitClock(t, tc.now)

				rl := completeWithStubCLI(t, fmt.Sprintf(script, tc.text))

				if rl.RetryAfter != tc.want {
					t.Errorf("RetryAfter = %v, want %v for %q read at %v", rl.RetryAfter, tc.want, tc.text, tc.now)
				}
			})
		}
	}
}

// The API paths have only langchaingo's error, which keeps no Retry-After and
// names no reset.
func TestAPIRefusalsCarryNoReset(t *testing.T) {
	fixRateLimitClock(t, time.Date(2026, 11, 15, 9, 40, 0, 0, time.UTC))
	request := CompletionRequest{Messages: []Message{{Role: "user", Content: "hi"}}}
	check := func(t *testing.T, p ProviderAdapter) {
		t.Helper()
		_, err := p.Complete(context.Background(), request)
		var rl *coreerrors.ProviderRateLimitError
		if !errors.As(err, &rl) {
			t.Fatalf("errors.As to *ProviderRateLimitError failed for %v", err)
		}
		if rl.RetryAfter != 0 {
			t.Errorf("RetryAfter = %v, want 0", rl.RetryAfter)
		}
	}
	for name, in := range rateLimitShapes() {
		t.Run("claude/"+name, func(t *testing.T) { check(t, &ClaudeProvider{model: failingModel{err: in}}) })
	}
	for name, in := range geminiRateLimitShapes() {
		t.Run("gemini/"+name, func(t *testing.T) { check(t, &GeminiProvider{model: failingModel{err: in}}) })
	}
}
