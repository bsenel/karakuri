package command

import (
	"net/http"
	"strings"
	"testing"
)

// A --channel the server does not deliver through is refused before any
// request, and the four it does are sent.
func TestReportCreateChecksTheChannel(t *testing.T) {
	base := []string{"report", "create", "--twin", "t1", "--target", "#x", "--every", "24h"}
	for _, channel := range []string{"slack", "", "Email"} {
		srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
		args := append([]string{"--api-url", apiURL}, base...)
		_, _, err := runKrkSplit(append(args, "--channel", channel)...)
		if err == nil || !strings.Contains(err.Error(), "use messaging, email, projectmgmt or versioncontrol, e.g. --channel email") {
			t.Errorf("--channel %q: error %v", channel, err)
		}
		if srv.requests != 0 {
			t.Errorf("--channel %q sent %d requests, want none", channel, srv.requests)
		}
	}
	for _, channel := range []string{"messaging", "email", "projectmgmt", "versioncontrol"} {
		srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
		args := append([]string{"--api-url", apiURL}, base...)
		if _, _, err := runKrkSplit(append(args, "--channel", channel)...); err != nil || srv.requests != 1 {
			t.Errorf("--channel %s: error %v, %d requests", channel, err, srv.requests)
		}
	}
}
