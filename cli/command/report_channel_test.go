package command

import (
	"net/http"
	"strings"
	"testing"
)

// The help says which of the accepted channels cannot be delivered through.
func TestReportCreateHelpSaysWhichChannelsDoNotDeliver(t *testing.T) {
	stdout, _, err := runKrkSplit("report", "create", "--help")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout, "projectmgmt and versioncontrol do not deliver yet") {
		t.Errorf("help does not say which channels do not deliver:\n%s", stdout)
	}
}

// A --channel the server does not know is refused before any request, and the
// four it accepts are sent.
func TestReportCreateChecksTheChannel(t *testing.T) {
	base := []string{"report", "create", "--twin", "t1", "--target", "#x", "--every", "24h"}
	for _, channel := range []string{"slack", "", "Email"} {
		srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
		args := append([]string{"--api-url", apiURL}, base...)
		_, _, err := runKrkSplit(append(args, "--channel", channel)...)
		if err == nil || !strings.Contains(err.Error(), "use messaging or email, e.g. --channel email (projectmgmt and versioncontrol are accepted but do not deliver yet)") {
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
