package command

import (
	"net/http"
	"testing"
)

// reconcile and stop-all say what was asked or done on stderr, in the pretty
// format only; stdout in the json format is the server's body and nothing else.
// stop-all counts only what the answer carries.
func TestReconcileAndStopAllSayWhatHappened(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		args   []string
		want   string
	}{
		{http.StatusAccepted, `{"objective_id":"o1","status":"reconcile requested"}`, []string{"objective", "reconcile", "o1"},
			"reconcile of objective o1 requested; follow it with: krk objective reconcile-status o1\n"},
		{http.StatusOK, stopAllResponse, []string{"stop-all"},
			"stopped 1 loop(s), paused 1 standing objective(s), did not reach 1 run(s); not_reached above says why\nresume a paused objective with: krk objective resume <objective-id>\n"},
		{http.StatusOK, `{"loops_stopped":[{},{}],"objectives_paused":[],"not_reached":[]}`, []string{"stop-all"},
			"stopped 2 loop(s), paused 0 standing objective(s)\n"},
		// An answer without the lists carries no counts to report.
		{http.StatusOK, `{}`, []string{"stop-all"}, ""},
	} {
		apiURL := startSaysServer(t, tc.status, tc.body)
		for _, format := range []string{"pretty", "json", "quiet"} {
			want := ""
			if format == "pretty" {
				want = tc.want
			}
			stdout, stderr, err := runKrkStreams(t, append([]string{"--api-url", apiURL, "--output", format}, tc.args...)...)
			if err != nil {
				t.Fatalf("krk %v: %v", tc.args, err)
			}
			if stderr != want {
				t.Errorf("krk --output %s %v stderr = %q, want %q", format, tc.args, stderr, want)
			}
			if format == "json" && stdout != tc.body+"\n" {
				t.Errorf("krk --output json %v stdout = %q, want %q", tc.args, stdout, tc.body+"\n")
			}
		}
	}
}
