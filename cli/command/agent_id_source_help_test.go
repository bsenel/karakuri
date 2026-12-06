package command

import (
	"strings"
	"testing"
)

// An agent ID is not listed by any krk command; the flags must say which
// output carries it.
func TestAgentIDFlagsSaySource(t *testing.T) {
	for name, usage := range map[string]string{
		"audit":         auditCmd().Flags().Lookup("agent").Usage,
		"memory recall": memoryRecallCmd().Flags().Lookup("agent").Usage,
	} {
		if !strings.Contains(usage, "agent_id") || !strings.Contains(usage, "krk audit --output json") {
			t.Errorf("%s --agent usage %q does not say where to read the agent_id", name, usage)
		}
	}
}
