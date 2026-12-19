package command

import (
	"net/http"
	"testing"
)

// A checkpoint resolution and a quota decision print the server's record on
// stdout and, in the pretty format only, a line on stderr saying what was
// decided, as loop stop does.
func TestResolveAndDecideSayWhatWasDecided(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"checkpoint", "resolve", "cp_1", "--decision", "approve"}, "checkpoint cp_1 resolved: approve\n"},
		{[]string{"quota", "requests", "approve", "qr_1"}, "quota request qr_1: approved\n"},
		{[]string{"quota", "requests", "reject", "qr_1"}, "quota request qr_1: rejected\n"},
	} {
		for _, format := range []string{"pretty", "json", "quiet"} {
			_, apiURL := startLoopStopServer(t, http.StatusOK, `{"status":"ok"}`)
			_, stderr, err := runKrkSplit(append([]string{"--api-url", apiURL, "--output", format}, tc.args...)...)
			if err != nil {
				t.Fatalf("%v %s: %v", tc.args, format, err)
			}
			want := ""
			if format == "pretty" {
				want = tc.want
			}
			if stderr != want {
				t.Errorf("%v --output %s stderr = %q, want %q", tc.args, format, stderr, want)
			}
		}
	}
}
