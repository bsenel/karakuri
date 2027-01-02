package command

import (
	"strings"
	"testing"
)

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
