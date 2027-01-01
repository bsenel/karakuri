package command

import (
	"net/http"
	"strings"
	"testing"
)

// A negative --max-iter is refused before any request; 0 is still sent.
func TestLoopStartRefusesANegativeMaxIter(t *testing.T) {
	srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)

	_, _, err := runKrkSplit("--api-url", apiURL, "--output", "quiet", "loop", "start", "obj_1", "--max-iter", "-5")

	if err == nil || !strings.Contains(err.Error(), "--max-iter -5 is negative") || !strings.Contains(err.Error(), "0 ") {
		t.Errorf("error = %v, want --max-iter -5 refused, saying what 0 means", err)
	}
	if srv.requests != 0 {
		t.Errorf("sent %d requests, want none", srv.requests)
	}

	if _, _, err := runKrkSplit("--api-url", apiURL, "--output", "quiet", "loop", "start", "obj_1", "--max-iter", "0"); err != nil {
		t.Fatal(err)
	}
	if srv.requests != 1 || !strings.Contains(string(srv.reqBody), `"max_iter":0`) {
		t.Errorf("%d requests, body %s, want max_iter 0 sent", srv.requests, srv.reqBody)
	}
}
