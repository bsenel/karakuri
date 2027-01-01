package command

import (
	"net/http"
	"strings"
	"testing"
)

// The request tier takes no --cap and no negative --burst.
func TestQuotaSetRefusesFlagsTheRequestTierWouldIgnore(t *testing.T) {
	base := []string{"quota", "set", "--tier", "request", "--per-minute", "60", "--reason", "x"}
	for _, tc := range []struct {
		extra []string
		want  string
	}{
		{[]string{"--cap", "500"}, "--cap belongs to the daily tiers"},
		{[]string{"--burst", "-5"}, "--burst -5 is negative"},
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

	// Without --burst the capacity is still --per-minute.
	srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
	if _, _, err := runKrkSplit(append([]string{"--api-url", apiURL, "--output", "quiet"}, base...)...); err != nil {
		t.Fatal(err)
	}
	if srv.requests != 1 || !strings.Contains(string(srv.reqBody), `"cap":60`) {
		t.Errorf("sent %d requests with %s, want one with cap 60", srv.requests, srv.reqBody)
	}
}
