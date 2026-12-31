package command

import (
	"net/http"
	"strings"
	"testing"
)

// request and set say on stderr what happened; stdout keeps only the JSON.
func TestQuotaRequestAndSetSayWhatHappened(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{
			[]string{"quota", "request", "--tier", "request", "--cap", "6", "--reason", "x"},
			"request limit of 6 requested; nothing changes until somebody approves it, check its state with: krk quota requests list --mine",
		},
		{
			[]string{"quota", "set", "--tier", "adapter", "--cap", "6", "--reason", "x"},
			"limit for tier adapter stored; see what is in force with: krk quota config",
		},
	} {
		for _, format := range []string{"pretty", "quiet"} {
			_, apiURL := startLoopStopServer(t, http.StatusOK, `{"id":"qr_1"}`)
			stdout, stderr, err := runKrkSplit(append([]string{"--api-url", apiURL, "--output", format}, tc.args...)...)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(stdout, tc.want) {
				t.Errorf("%s: the message is on stdout: %q", format, stdout)
			}
			if format == "pretty" && stderr != tc.want+"\n" {
				t.Errorf("stderr = %q, want %q", stderr, tc.want)
			}
			if format == "quiet" && stderr != "" {
				t.Errorf("--output quiet printed %q", stderr)
			}
		}
	}
}
