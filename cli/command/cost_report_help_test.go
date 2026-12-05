package command

import (
	"strings"
	"testing"
)

func TestCostReportHelpExplainsRowsAndProject(t *testing.T) {
	cmd := costReportCmd()
	for _, want := range []string{"key", "units", "cost", "events", "rate table"} {
		if !strings.Contains(cmd.Long, want) {
			t.Errorf("cost report help is missing %q", want)
		}
	}
	if got := cmd.Flags().Lookup("project").Usage; !strings.Contains(got, "--org or --team") {
		t.Errorf("--project text: %q", got)
	}
}
