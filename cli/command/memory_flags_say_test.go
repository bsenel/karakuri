package command

import (
	"strings"
	"testing"
)

// The server filters by neither a missing --agent nor the --query text, so the
// help says what leaving each out does instead of promising a search.
func TestMemoryRecallHelpSaysWhatLeavingAFlagOutDoes(t *testing.T) {
	flags := memoryRecallCmd().Flags()
	for name, want := range map[string]string{
		"agent": "leave it out to read every agent's entries",
		"query": "does not filter by it",
	} {
		if usage := flags.Lookup(name).Usage; !strings.Contains(usage, want) {
			t.Errorf("--%s usage %q does not say %q", name, usage, want)
		}
	}
}

func TestMemoryRecallWithoutAnAgentDoesNotSayToLeaveItOut(t *testing.T) {
	apiURL := startListServer(t, "[]")
	_, stderr, err := runKrkSplit("--api-url", apiURL, "memory", "recall")
	if err != nil {
		t.Fatalf("krk memory recall: %v", err)
	}
	if want := "No memories matched. Try another --tier.\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
}
