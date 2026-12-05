package command

import (
	"strings"
	"testing"
)

func TestMemoryRecallTopKHelp(t *testing.T) {
	cmd := memoryRecallCmd()
	requireExample(t, cmd)

	// A bare "Maximum results" does not say what is counted.
	if usage := cmd.Flags().Lookup("top-k").Usage; !strings.Contains(usage, "memory entries") {
		t.Errorf("--top-k usage %q does not say it counts memory entries", usage)
	}
}

// "Query and manage agent memory" promised management the CLI does not have:
// recall is the only subcommand.
func TestMemoryHelpPromisesOnlyWhatExists(t *testing.T) {
	cmd := memoryCmd()
	if strings.Contains(cmd.Short, "manage") {
		t.Errorf("memory Short = %q, promises management the CLI does not have", cmd.Short)
	}
	for _, want := range []string{"Memory is", "recall", "episodic"} {
		if !strings.Contains(cmd.Long, want) {
			t.Errorf("memory Long does not contain %q", want)
		}
	}
	if len(cmd.Commands()) != 1 || cmd.Commands()[0].Name() != "recall" {
		t.Errorf("memory subcommands changed; update the Long that says recall is the only one")
	}
}
