package command

import (
	"net/http"
	"strings"
	"testing"
)

// A blank request ID, tier or twin ID is refused before any request.
func TestQuotaRefusesABlankID(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"quota", "requests", "approve", ""}, "the request ID is empty"},
		{[]string{"quota", "requests", "reject", " "}, "the request ID is empty"},
		{[]string{"quota", "unset", ""}, "the tier is empty"},
		{[]string{"quota", "show", "--twin", " "}, "krk twin list"},
		{[]string{"quota", "reset", "--twin", ""}, "krk twin list"},
	} {
		srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
		_, _, err := runKrkSplit(append([]string{"--api-url", apiURL}, tc.args...)...)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: error %v does not contain %q", tc.args, err, tc.want)
		}
		if srv.requests != 0 {
			t.Errorf("%q sent %d requests, want none", tc.args, srv.requests)
		}
	}
}

func TestQuotaStillSendsAGivenID(t *testing.T) {
	for _, args := range [][]string{
		{"quota", "requests", "approve", "qr_1"},
		{"quota", "requests", "reject", "qr_1"},
		{"quota", "unset", "adapter"},
		{"quota", "show", "--twin", "t_1"},
		{"quota", "reset", "--twin", "t_1"},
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
