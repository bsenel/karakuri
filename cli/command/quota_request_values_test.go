package command

import (
	"net/http"
	"strings"
	"testing"
)

// A --cap of 0 or less and a negative --window are refused before any request.
func TestQuotaRequestRefusesABadCapAndWindow(t *testing.T) {
	base := []string{"quota", "request", "--tier", "request", "--reason", "x"}
	for _, tc := range []struct {
		extra []string
		want  string
	}{
		{[]string{"--cap", "0"}, "--cap 0 is not a limit"},
		{[]string{"--cap", "-3"}, "--cap -3 is not a limit"},
		{[]string{"--cap", "6", "--window", "-1m"}, "--window -1m0s is negative"},
	} {
		srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
		args := append([]string{"--api-url", apiURL}, base...)
		_, _, err := runKrkSplit(append(args, tc.extra...)...)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: error %v does not contain %q", tc.extra, err, tc.want)
		}
		if srv.requests != 0 {
			t.Errorf("%v sent %d requests, want none", tc.extra, srv.requests)
		}
	}

	// --window may still be left out.
	srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
	args := append([]string{"--api-url", apiURL, "--output", "quiet"}, base...)
	if _, _, err := runKrkSplit(append(args, "--cap", "6")...); err != nil {
		t.Fatal(err)
	}
	if srv.requests != 1 || strings.Contains(string(srv.reqBody), "window") {
		t.Errorf("sent %d requests with %s, want one without a window", srv.requests, srv.reqBody)
	}
}
