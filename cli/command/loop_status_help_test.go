package command

import (
	"strings"
	"testing"
)

func TestLoopStatusHelpExplainsFieldsAndNextStep(t *testing.T) {
	long := loopStatusCmd().Long
	for _, want := range []string{"step", "iteration", "criteria_met", "paused", "stopped", "krk checkpoint list", "krk loop resume"} {
		if !strings.Contains(long, want) {
			t.Errorf("loop status help is missing %q", want)
		}
	}
}
