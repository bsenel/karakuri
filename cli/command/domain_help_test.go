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
	// A declared result also has passed true, so the help must tell them apart
	// (Phase 39 step 7).
	if !strings.Contains(domainTestCmd().Long, "declared true was not tested") {
		t.Errorf("domain test Long does not say what a declared result means")
	}
}
