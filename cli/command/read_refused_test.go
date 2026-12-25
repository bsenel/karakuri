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
		{[]string{"twin", "bindings", "t1"}, "get bindings of twin t1"},
		{[]string{"twin", "get", "t1"}, "get twin t1"},
		{[]string{"twin", "list"}, "list twins"},
		{[]string{"artifact", "list"}, "list artifacts"},
		{[]string{"artifact", "get", "a1"}, "get artifact a1"},
		{[]string{"artifact", "diff", "a1", "b2"}, "diff artifacts a1 and b2"},
		{[]string{"domain", "list"}, "list domain packs"},
		{[]string{"domain", "test", "software"}, "test domain pack software"},
		{[]string{"domain", "capabilities"}, "list capabilities"},
		{[]string{"cost", "report"}, "get cost report"},
		{[]string{"quota", "requests", "list"}, "list quota requests"},
		{[]string{"quota", "tiers"}, "list quota tiers"},
	} {
		var err error
		stdout := captureRefusalStdout(t, func() {
			_, _, err = runKrkSplit(append([]string{"--api-url", apiURL}, tc.args...)...)
		})
		t.Logf("krk %v: stdout=%q err=%v", tc.args, stdout, err)
		want := tc.want + ": HTTP 500: database is locked"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("krk %v: err %v, want it to contain %q", tc.args, err, want)
		}
		if stdout != "" {
			t.Errorf("krk %v: stdout %q", tc.args, stdout)
		}
	}
}
