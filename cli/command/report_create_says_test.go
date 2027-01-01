package command

import (
	"net/http"
	"testing"
)

// A created schedule is confirmed on stderr with the command to try next.
func TestReportCreateSaysWhatToDoNext(t *testing.T) {
	apiURL := startStatusServer(t, http.StatusOK, `{"id":"rep_1","twin_id":"t1"}`)
	args := []string{"--api-url", apiURL, "report", "create", "--twin", "t1", "--target", "#x", "--every", "24h"}
	stdout, stderr, err := runKrkSplit(args...)
	want := "digest schedule rep_1 created; see what it will say with: krk report preview --twin t1\n"
	if err != nil || stderr != want {
		t.Errorf("stderr %q, err %v, want %q", stderr, err, want)
	}
	t.Logf("stdout=%q stderr=%q", stdout, stderr)
	_, stderr, err = runKrkSplit(append([]string{"--output", "json"}, args...)...)
	if err != nil || stderr != "" {
		t.Errorf("json: stderr %q, err %v", stderr, err)
	}
}
