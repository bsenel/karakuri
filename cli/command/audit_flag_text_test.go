package command

import (
	"strings"
	"testing"
)

func TestAuditHelpListsEveryKind(t *testing.T) {
	cmd := auditCmd()
	flag := cmd.Flags().Lookup("kind").Usage
	for _, kind := range []string{"execute", "escalation", "approval", "modification", "rejection",
		"authz_denied", "promotion", "demotion", "stop", "baseline", "target", "measurement",
		"run_end", "plan", "refusal", "supersession", "quota_deferral",
		"already_delivered", "set_aside", "taken_up"} {
		if !strings.Contains(flag, kind) || !strings.Contains(cmd.Long, kind) {
			t.Errorf("audit help does not list kind %q", kind)
		}
	}
}

func TestAuditHelpSaysWhatSinceAndLimitTake(t *testing.T) {
	cmd := auditCmd()
	if got := cmd.Flags().Lookup("since").Usage; !strings.Contains(got, "2026-10-01T00:00:00Z") {
		t.Errorf("--since has no example: %q", got)
	}
	if got := cmd.Flags().Lookup("limit").Usage; !strings.Contains(got, "default of 100") || strings.Contains(got, "caps") {
		t.Errorf("--limit text: %q", got)
	}
}
