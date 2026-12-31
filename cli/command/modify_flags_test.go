package command

import (
	"net/http"
	"strings"
	"testing"
)

// A modification flag without --decision modify is refused before any request,
// by both commands that decide a checkpoint.
func TestDecisionCommandsRefuseAModifyFlagWithoutModify(t *testing.T) {
	commands := [][]string{{"checkpoint", "resolve", "cp_1"}, {"loop", "resume", "loop_1"}}
	flags := [][]string{{"--constraint", "draft only"}, {"--remove-action", "git.push"}, {"--revised-confidence", "0.6"}}
	for _, command := range commands {
		for _, decision := range []string{"approve", "reject", "already_delivered"} {
			for _, flag := range flags {
				srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
				args := append([]string{"--api-url", apiURL, "--output", "quiet"}, command...)
				args = append(append(args, "--decision", decision), flag...)

				_, _, err := runKrkSplit(args...)

				want := flag[0] + " needs --decision modify"
				if err == nil || err.Error() != want {
					t.Errorf("%v %s %s: error = %v, want %q", command, decision, flag[0], err, want)
				}
				if srv.requests != 0 {
					t.Errorf("%v %s %s: sent %d requests, want none", command, decision, flag[0], srv.requests)
				}
			}
		}
		srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
		args := append([]string{"--api-url", apiURL, "--output", "quiet"}, command...)
		args = append(args, "--decision", "modify", "--constraint", "draft only")
		if _, _, err := runKrkSplit(args...); err != nil {
			t.Fatalf("%v modify: %v", command, err)
		}
		if srv.requests != 1 || !strings.Contains(string(srv.reqBody), "draft only") {
			t.Errorf("%v modify: %d requests, body %s", command, srv.requests, srv.reqBody)
		}
	}
}
