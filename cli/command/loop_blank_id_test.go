package command

import (
	"net/http"
	"strings"
	"testing"
)

// The loop and checkpoint commands refuse a blank ID before any request.
func TestLoopAndCheckpointCommandsRefuseABlankID(t *testing.T) {
	cases := []struct {
		args []string
		from string
	}{
		{[]string{"checkpoint", "get", ""}, "krk checkpoint list"},
		{[]string{"checkpoint", "resolve", " ", "--decision", "approve"}, "krk checkpoint list"},
		{[]string{"loop", "start", ""}, "krk objective list"},
		{[]string{"loop", "status", ""}, "krk loop start"},
		{[]string{"loop", "stop", "\t"}, "krk loop start"},
		{[]string{"loop", "resume", "", "--decision", "approve"}, "krk loop start"},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, "_"), func(t *testing.T) {
			srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)

			_, _, err := runKrkSplit(append([]string{"--api-url", apiURL, "--output", "quiet"}, tc.args...)...)

			if err == nil || !strings.Contains(err.Error(), "is empty") || !strings.Contains(err.Error(), tc.from) {
				t.Errorf("error %v does not say the ID is empty and name %q", err, tc.from)
			}
			if srv.requests != 0 {
				t.Errorf("sent %d requests, want none", srv.requests)
			}
		})
	}
}

func TestLoopStatusStillSendsAGivenID(t *testing.T) {
	srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)

	if _, _, err := runKrkSplit("--api-url", apiURL, "--output", "quiet", "loop", "status", "loop_1"); err != nil {
		t.Fatal(err)
	}
	if srv.requests != 1 {
		t.Errorf("sent %d requests, want 1", srv.requests)
	}
}
