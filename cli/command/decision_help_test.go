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

// Every decision --decision names is explained in the help above it.
func TestDecisionHelpExplainsAlreadyDelivered(t *testing.T) {
	for _, path := range [][]string{{"checkpoint", "resolve"}, {"loop", "resume"}} {
		cmd, _, err := NewRoot().Find(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(cmd.Long, "already_delivered") {
			t.Errorf("krk %s --help does not explain already_delivered", strings.Join(path, " "))
		}
	}
}
