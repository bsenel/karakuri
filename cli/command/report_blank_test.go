package command

import (
	"net/http"
	"strings"
	"testing"
)

// A blank --twin or --target, as an unset variable gives, is refused before any
// request.
func TestReportRefusesABlankTwinOrTarget(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"create", "--twin", "", "--target", "#x", "--every", "24h"}, "krk twin list"},
		{[]string{"create", "--twin", "t1", "--target", " ", "--every", "24h"}, "--target '#eng-standup'"},
		{[]string{"preview", "--twin", " "}, "krk twin list"},
		{[]string{"oversight", "--twin", ""}, "krk twin list"},
	} {
		srv, apiURL := startLoopStopServer(t, http.StatusOK, `[]`)
		_, _, err := runKrkSplit(append([]string{"--api-url", apiURL, "report"}, tc.args...)...)
		if err == nil || !strings.Contains(err.Error(), "is empty") || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: error %v, want %q", tc.args, err, tc.want)
		}
		if srv.requests != 0 {
			t.Errorf("%q sent %d requests, want none", tc.args, srv.requests)
		}
	}
}
