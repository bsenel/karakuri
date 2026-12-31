package command

import (
	"net/http"
	"testing"
)

// A resume prints the server's record on stdout and, in the pretty format
// only, a line on stderr naming the decision. A refused one says nothing was.
func TestLoopResumeSaysWhatWasDecided(t *testing.T) {
	for _, decision := range []string{"approve", "reject"} {
		for _, format := range []string{"pretty", "json", "quiet"} {
			_, apiURL := startLoopStopServer(t, http.StatusOK, `{"status":"ok"}`)
			_, stderr, err := runKrkSplit("--api-url", apiURL, "--output", format,
				"loop", "resume", "loop_1", "--decision", decision)
			if err != nil {
				t.Fatalf("%s %s: %v", decision, format, err)
			}
			want := ""
			if format == "pretty" {
				want = "loop loop_1: checkpoint decision " + decision + " sent; see where the run stands with: krk loop status loop_1\n"
			}
			if stderr != want {
				t.Errorf("%s --output %s stderr = %q, want %q", decision, format, stderr, want)
			}
		}
	}
}
