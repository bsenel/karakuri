package command

import (
	"net/http"
	"strings"
	"testing"
)

// The server answers an unknown loop with a 500; loop status keeps its reason
// and says where a valid ID comes from.
func TestRefusedLoopStatusNamesANextStep(t *testing.T) {
	srv, apiURL := startLoopStopServer(t, http.StatusInternalServerError, "loop not found")

	_, _, err := runKrkSplit("--api-url", apiURL, "loop", "status", "loop_x")

	want := "<loop-id> is the loop_id that `krk loop start` prints"
	if err == nil || !strings.Contains(err.Error(), "loop not found") || !strings.Contains(err.Error(), want) {
		t.Errorf("error = %v, want the reason and %q", err, want)
	}
	if srv.requests != 1 {
		t.Errorf("sent %d requests, want 1", srv.requests)
	}
}
