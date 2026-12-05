package command

import (
	"strings"
	"testing"
)

// "Inspect registered domain packs" did not say what a domain pack is, and
// "krk domain test" did not say what it prints.
func TestDomainHelpSaysWhatAPackIsAndWhatTestPrints(t *testing.T) {
	cmd := domainCmd()
	requireExample(t, cmd)
	requireExampleNamesSubcommands(t, cmd)
	for _, want := range []string{"A domain pack is", "list ", "capabilities ", "test "} {
		if !strings.Contains(cmd.Long, want) {
			t.Errorf("domain Long does not contain %q", want)
		}
	}
	if !strings.Contains(domainTestCmd().Long, "one result per check") {
		t.Errorf("domain test Long does not say what it prints")
	}
}
