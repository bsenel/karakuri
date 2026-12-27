package command

import (
	"net/http"
	"strings"
	"testing"
)

// A --limit below 1 and a --set with no instance are refused before any request.
func TestRefusesALimitBelowOneAndAnEmptyInstance(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"objective", "reconcile-status", "obj_123", "--limit", "-1"}, "invalid --limit -1"},
		{[]string{"objective", "reconcile-status", "obj_123", "--limit", "0"}, "invalid --limit 0"},
		{[]string{"twin", "bindings", "t_7f2a", "--set", "email="}, `invalid --set "email="`},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)

			_, _, err := runKrkSplit(append([]string{"--api-url", apiURL}, tc.args...)...)

			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %v does not contain %q", err, tc.want)
			}
			if srv.requests != 0 {
				t.Errorf("sent %d requests, want none", srv.requests)
			}
		})
	}
}

func TestStillSendsAPositiveLimitAndANamedInstance(t *testing.T) {
	for _, args := range [][]string{
		{"objective", "reconcile-status", "obj_123", "--limit", "1"},
		{"twin", "bindings", "t_7f2a", "--set", "email=acme_outlook"},
	} {
		srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)

		if _, _, err := runKrkSplit(append([]string{"--api-url", apiURL, "--output", "quiet"}, args...)...); err != nil {
			t.Fatal(err)
		}
		if srv.requests != 1 {
			t.Errorf("%v sent %d requests, want 1", args, srv.requests)
		}
	}
}
