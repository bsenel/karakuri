//go:build unix

package cliagent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// docs/roadmap.md, Phase 47 step 4: the coding agent's process keeps the
// allow-list, the credential its CLI needs and DelegateInput.Env, and nothing
// else of the server's.

// delegatedEnv runs a stub CLI through an adapter and returns the environment
// the stub saw. Never print it: today it holds the server's real variables.
func delegatedEnv(t *testing.T, newAdapter func(bin string) CLIAgentAdapter, extra map[string]string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "env-agent")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nenv > env.txt\n"), 0o600); err != nil {
		t.Fatalf("write script: %v", err)
	}
	if err := os.Chmod(bin, 0o700); err != nil { // #nosec G302 -- the script must be executable
		t.Fatalf("chmod script: %v", err)
	}
	worktree := t.TempDir()
	if _, err := newAdapter(bin).Delegate(context.Background(), DelegateInput{Prompt: "p", WorktreePath: worktree, Env: extra}); err != nil {
		t.Fatalf("delegate: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(worktree, "env.txt")) // #nosec G304 -- written by the stub into this test's temp dir
	if err != nil {
		t.Fatalf("the stub did not run: %v", err)
	}
	return "\n" + string(b)
}

func TestSentinelDoesNotReachTheCodingAgent(t *testing.T) {
	t.Setenv("KARAKURI_AUTH_JWT_SECRET", "sentinel-step4")
	t.Setenv("KARAKURI_SENTINEL_STEP4", "leak")
	for name, newAdapter := range map[string]func(string) CLIAgentAdapter{
		"claude_code": func(b string) CLIAgentAdapter { return NewClaudeCode(b) },
		"cursor":      func(b string) CLIAgentAdapter { return NewCursorCLI(b) },
		"gemini":      func(b string) CLIAgentAdapter { return NewGeminiCLI(b) },
		"copilot":     func(b string) CLIAgentAdapter { return NewCopilotCLI(b) },
	} {
		t.Run(name, func(t *testing.T) {
			env := delegatedEnv(t, newAdapter, map[string]string{"STEP4_FROM_INPUT": "yes"})
			for _, leaked := range []string{"KARAKURI_AUTH_JWT_SECRET", "KARAKURI_SENTINEL_STEP4"} {
				if strings.Contains(env, "\n"+leaked+"=") {
					t.Errorf("the agent sees the server's %s", leaked)
				}
			}
			if !strings.Contains(env, "\nSTEP4_FROM_INPUT=yes\n") {
				t.Error("the agent did not get DelegateInput.Env")
			}
			if !strings.Contains(env, "\nPATH=") {
				t.Error("the agent has no PATH")
			}
		})
	}
}

// What the Claude CLI needs to reach its provider must survive the allow-list:
// ANTHROPIC_API_KEY is its login (internal/platform/procenv,
// internal/platform/llm), and ANTHROPIC_BASE_URL is where config/default.yaml
// tells an operator with a LiteLLM gateway to point it. Passes today; it guards
// the implementation.
func TestSentinelFilterKeepsTheClaudeProviderVariables(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "step4-placeholder")
	t.Setenv("ANTHROPIC_BASE_URL", "http://gateway.invalid")
	env := delegatedEnv(t, func(b string) CLIAgentAdapter { return NewClaudeCode(b) }, nil)
	for _, want := range []string{"ANTHROPIC_API_KEY=step4-placeholder", "ANTHROPIC_BASE_URL=http://gateway.invalid"} {
		if !strings.Contains(env, "\n"+want+"\n") {
			name, _, _ := strings.Cut(want, "=")
			t.Errorf("the Claude CLI lost %s", name)
		}
	}
}
