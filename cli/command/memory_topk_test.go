package command

import (
	"net/http"
	"strings"
	"testing"
)

// A --top-k below 1 is refused before any request: the server reads 0 as its
// own default and a negative value as no limit.
func TestMemoryRecallRefusesATopKBelowOne(t *testing.T) {
	for _, value := range []string{"0", "-2"} {
		t.Run(value, func(t *testing.T) {
			srv, apiURL := startLoopStopServer(t, http.StatusOK, `[]`)

			_, stderr, err := runKrkSplit("--api-url", apiURL, "--output", "quiet",
				"memory", "recall", "--agent", "agent_42", "--query", "flaky", "--top-k", value)

			if err == nil {
				t.Fatalf("--top-k %s exited zero; stderr %q, sent %s", value, stderr, srv.reqBody)
			}
			if want := "invalid --top-k " + value + ": give 1 or more"; !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not contain %q", err, want)
			}
			if srv.requests != 0 {
				t.Errorf("--top-k %s sent %d requests, want none", value, srv.requests)
			}
		})
	}
}
