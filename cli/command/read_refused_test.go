package command

import (
	"net/http"
	"strings"
	"testing"
)

// A read the server failed must exit non-zero with its reason: printed as data
// it came out as "null", which reads as an empty answer.
func TestFailedReadsAreErrors(t *testing.T) {
	apiURL := startStatusServer(t, http.StatusInternalServerError, "database is locked\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"audit"}, "list audit entries"},
		{[]string{"checkpoint", "list"}, "list checkpoints"},
		{[]string{"checkpoint", "get", "cp1"}, "get checkpoint cp1"},
		{[]string{"loop", "status", "l1"}, "get status of loop l1"},
		{[]string{"quota", "config"}, "get quota config"},
		{[]string{"quota", "show", "--twin", "t1"}, "get quota usage of twin t1"},
		{[]string{"objective", "reconcile-status", "o1"}, "get reconcile status of objective o1"},
	} {
		stdout, _, err := runKrkSplit(append([]string{"--api-url", apiURL}, tc.args...)...)
		want := tc.want + ": HTTP 500: database is locked"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("krk %v: err %v, want it to contain %q", tc.args, err, want)
		}
		if stdout != "" {
			t.Errorf("krk %v: stdout %q", tc.args, stdout)
		}
	}
}
