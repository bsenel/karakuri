package command

import (
	"net/http"
	"strings"
	"testing"
)

// A negative --max-iter or --priority is refused before any request.
func TestObjectiveCreateRefusesANegativeValue(t *testing.T) {
	for _, flag := range []string{"--max-iter", "--priority"} {
		t.Run(flag, func(t *testing.T) {
			srv, apiURL := startLoopStopServer(t, http.StatusCreated, `{}`)

			_, _, err := runKrkSplit("--api-url", apiURL, "objective", "create", "--title", "x", flag, "-5")

			if err == nil || !strings.Contains(err.Error(), flag+" -5 is negative") {
				t.Errorf("error %v does not refuse %s -5", err, flag)
			}
			if srv.requests != 0 {
				t.Errorf("sent %d requests, want none", srv.requests)
			}
		})
	}
}

func TestObjectiveCreateStillSendsZeroAndPositiveValues(t *testing.T) {
	srv, apiURL := startLoopStopServer(t, http.StatusCreated, `{}`)

	_, _, err := runKrkSplit("--api-url", apiURL, "--output", "quiet",
		"objective", "create", "--title", "x", "--max-iter", "0", "--priority", "2")

	if err != nil {
		t.Fatal(err)
	}
	if srv.requests != 1 {
		t.Errorf("sent %d requests, want 1", srv.requests)
	}
}
