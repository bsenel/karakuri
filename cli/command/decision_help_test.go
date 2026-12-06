package command

import (
	"strings"
	"testing"
)

func TestDecisionHelpIsSharedByResolveAndResume(t *testing.T) {
	for _, long := range []string{checkpointResolveCmd().Long, loopResumeCmd().Long} {
		if !strings.Contains(long, decisionHelp) {
			t.Errorf("help does not say what each decision does:\n%s", long)
		}
	}
}
