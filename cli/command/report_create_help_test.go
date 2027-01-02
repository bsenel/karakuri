package command

import (
	"strings"
	"testing"
)

// The help says that a schedule is required, so that nobody has to learn it from
// the error.
func TestReportCreateHelpSaysOneScheduleIsRequired(t *testing.T) {
	cmd, _, err := NewRoot().Find([]string{"report", "create"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "Exactly one of --every, --cron and --daily-at is required"; !strings.Contains(cmd.Long, want) {
		t.Errorf("long help %q does not say %q", cmd.Long, want)
	}
	for _, name := range []string{"every", "cron", "daily-at"} {
		if usage := cmd.Flags().Lookup(name).Usage; !strings.Contains(usage, "(one of three)") {
			t.Errorf("--%s help %q does not say it is one of three", name, usage)
		}
	}
}
