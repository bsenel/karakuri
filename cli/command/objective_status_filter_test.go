package command

import (
	"net/http"
	"strings"
	"testing"
)

// A misspelt --status is refused rather than answered with an empty list.
func TestObjectiveListRefusesAnUnknownStatus(t *testing.T) {
	srv, apiURL := startLoopStopServer(t, http.StatusOK, `[]`)

	_, _, err := runKrkSplit("--api-url", apiURL, "objective", "list", "--status", "activ")

	if err == nil || !strings.Contains(err.Error(), `invalid --status "activ"`) || !strings.Contains(err.Error(), "stopped") {
		t.Errorf("error %v does not refuse the status and name the accepted ones", err)
	}
	if srv.requests != 0 {
		t.Errorf("sent %d requests, want none", srv.requests)
	}
}

func TestObjectiveListStillSendsAKnownStatus(t *testing.T) {
	srv, apiURL := startLoopStopServer(t, http.StatusOK, `[]`)

	if _, _, err := runKrkSplit("--api-url", apiURL, "--output", "quiet", "objective", "list", "--status", "stopped"); err != nil {
		t.Fatal(err)
	}
	if srv.requests != 1 {
		t.Errorf("sent %d requests, want 1", srv.requests)
	}
}
