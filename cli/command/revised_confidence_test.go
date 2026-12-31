package command

import (
	"net/http"
	"strings"
	"testing"
)

// --revised-confidence outside its documented 0 to 1 is refused before any
// request; the two ends of the range are sent.
func TestDecisionCommandsRefuseARevisedConfidenceOutOfRange(t *testing.T) {
	commands := [][]string{{"checkpoint", "resolve", "cp_1"}, {"loop", "resume", "loop_1"}}
	for _, command := range commands {
		for _, tc := range []struct {
			value   string
			refused bool
		}{{"1.5", true}, {"-1", true}, {"-0.1", true}, {"NaN", true}, {"0", false}, {"1", false}} {
			srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
			args := append([]string{"--api-url", apiURL, "--output", "quiet"}, command...)
			args = append(args, "--decision", "modify", "--revised-confidence="+tc.value)

			_, _, err := runKrkSplit(args...)

			if !tc.refused {
				if err != nil || srv.requests != 1 {
					t.Errorf("%v %s: error = %v, %d requests, want it sent", command, tc.value, err, srv.requests)
				}
				continue
			}
			if err == nil || !strings.Contains(err.Error(), "use a value from 0 to 1") {
				t.Errorf("%v %s: error = %v, want it refused", command, tc.value, err)
			}
			if srv.requests != 0 {
				t.Errorf("%v %s: sent %d requests, want none", command, tc.value, srv.requests)
			}
		}
	}
}
