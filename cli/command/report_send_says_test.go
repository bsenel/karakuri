package command

import (
	"net/http"
	"strings"
	"testing"
)

// The server answers "sent" even when it skips an empty digest, so the line on
// stderr must not claim a delivery.
func TestReportSendSaysWhatHappened(t *testing.T) {
	apiURL := startStatusServer(t, http.StatusOK, `{"status":"sent"}`)
	stdout, stderr, err := runKrkSplit("--api-url", apiURL, "report", "send", "rep_1")
	if err != nil || !strings.Contains(stderr, "an empty digest is not delivered") {
		t.Errorf("stderr %q, err %v", stderr, err)
	}
	t.Logf("stdout=%q stderr=%q", stdout, stderr)
	_, stderr, err = runKrkSplit("--api-url", apiURL, "--output", "quiet", "report", "send", "rep_1")
	if err != nil || stderr != "" {
		t.Errorf("quiet: stderr %q, err %v", stderr, err)
	}
}
