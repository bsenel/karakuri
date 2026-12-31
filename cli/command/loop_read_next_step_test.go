package command

import (
	"net/http"
	"strings"
	"testing"
)

// A refused checkpoint get or loop status keeps the server's reason and says
// where a valid ID comes from.
func TestRefusedCheckpointGetAndLoopStatusNameANextStep(t *testing.T) {
	for _, tc := range []struct {
		args []string
		next string
	}{
		{[]string{"checkpoint", "get", "cp_x"}, "`krk checkpoint list` shows the checkpoints still waiting for a decision"},
		{[]string{"loop", "status", "loop_x"}, "<loop-id> is the loop_id that `krk loop start` prints"},
	} {
		srv, apiURL := startLoopStopServer(t, http.StatusNotFound, "not found")

		_, _, err := runKrkSplit(append([]string{"--api-url", apiURL}, tc.args...)...)

		if err == nil || !strings.Contains(err.Error(), "not found") || !strings.Contains(err.Error(), tc.next) {
			t.Errorf("%v: error = %v, want the reason and %q", tc.args, err, tc.next)
		}
		if srv.requests != 1 {
			t.Errorf("%v: sent %d requests, want 1", tc.args, srv.requests)
		}
	}
}
