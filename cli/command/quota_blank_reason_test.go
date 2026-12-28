package command

import (
	"net/http"
	"strings"
	"testing"
)

// A blank --reason passes the required-flag check, so it is refused here.
func TestQuotaRefusesABlankReason(t *testing.T) {
	for _, base := range [][]string{
		{"quota", "request", "--tier", "request", "--cap", "6"},
		{"quota", "set", "--tier", "capability", "--cap", "6"},
	} {
		for _, reason := range []string{"", "   "} {
			srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
			args := append([]string{"--api-url", apiURL}, base...)
			_, _, err := runKrkSplit(append(args, "--reason", reason)...)
			if err == nil || !strings.Contains(err.Error(), "--reason is empty") {
				t.Errorf("%v %q: error %v, want --reason is empty", base, reason, err)
			}
			if srv.requests != 0 {
				t.Errorf("%v %q sent %d requests, want none", base, reason, srv.requests)
			}
		}
		srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
		args := append([]string{"--api-url", apiURL, "--output", "quiet"}, base...)
		if _, _, err := runKrkSplit(append(args, "--reason", "launch")...); err != nil {
			t.Fatal(err)
		}
		if srv.requests != 1 {
			t.Errorf("%v sent %d requests, want 1", base, srv.requests)
		}
	}
}
