package command

import (
	"net/http"
	"strings"
	"testing"
)

// A negative --limit or --since is refused before any request, not left out of
// it so that the default, or all history, answers instead.
func TestAuditAndEvalRefuseANegativeValue(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"audit limit": {[]string{"audit", "--limit", "-1"}, "--limit -1 is negative; give 0"},
		"eval limit":  {[]string{"eval", "calibrate", "--limit", "-1"}, "--limit -1 is negative; give 0"},
		"eval since":  {[]string{"eval", "calibrate", "--since", "-72h"}, "--since -72h0m0s is negative; give 0"},
	} {
		t.Run(name, func(t *testing.T) {
			srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)

			_, stderr, err := runKrkSplit(append([]string{"--api-url", apiURL, "--output", "quiet"}, tc.args...)...)

			if err == nil {
				t.Fatalf("krk %q exited zero; stderr %q, sent %s %s %s", tc.args, stderr, srv.method, srv.path, srv.reqBody)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not contain %q", err, tc.want)
			}
			if srv.requests != 0 {
				t.Errorf("krk %q sent %d requests, want none", tc.args, srv.requests)
			}
		})
	}
}

// --since 0 still asks for all history: the request carries no bound.
func TestEvalCalibrateSinceZeroSendsNoBound(t *testing.T) {
	srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)

	if _, stderr, err := runKrkSplit("--api-url", apiURL, "--output", "quiet",
		"eval", "calibrate", "--since", "0"); err != nil {
		t.Fatalf("krk eval calibrate --since 0: %v\n%s", err, stderr)
	}
	if got := string(srv.reqBody); got != `{}` {
		t.Errorf("request body = %s, want {}", got)
	}
}
