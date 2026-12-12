package command

import (
	"strings"
	"testing"
)

func TestAuditExportTimeFlagsGiveTheirFormat(t *testing.T) {
	cmd := auditExportCmd()
	for _, name := range []string{"from", "to"} {
		usage := cmd.Flags().Lookup(name).Usage
		if !strings.Contains(usage, "RFC3339 timestamp") || !strings.Contains(usage, "e.g. 2026-") || !strings.Contains(usage, "required") {
			t.Errorf("--%s usage %q does not give its format and that it is required", name, usage)
		}
	}
}
