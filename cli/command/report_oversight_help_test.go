package command

import (
	"strings"
	"testing"
)

// "Twin to report on" did not say where the twin ID comes from, as report
// preview does, and nothing said what a waiting, refused or blocked line means.
func TestReportOversightHelpSaysWhereTheTwinComesFromAndWhatEachLineMeans(t *testing.T) {
	cmd := reportOversightCmd()
	if usage := cmd.Flags().Lookup("twin").Usage; !strings.Contains(usage, "krk twin list") {
		t.Errorf("--twin usage %q does not name krk twin list", usage)
	}
	for _, want := range []string{"waiting:", "refused:", "blocked:"} {
		if !strings.Contains(cmd.Long, want) {
			t.Errorf("report oversight Long does not explain %q", want)
		}
	}
}
