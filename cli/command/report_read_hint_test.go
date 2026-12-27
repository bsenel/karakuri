package command

import (
	"net/http"
	"strings"
	"testing"
)

// The hint under a refused digest read matches what the server refused.
func TestRefusedReportReadHintMatchesTheCause(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   string
	}{
		{http.StatusBadRequest, "twin_id is required\n", "`krk twin list`"},
		{http.StatusBadRequest, "window must be a positive duration\n", "--window 168h"},
		{http.StatusInternalServerError, "database is locked\n", "its log says why"},
	} {
		apiURL := startStatusServer(t, tc.status, tc.body)
		for _, sub := range []string{"preview", "oversight"} {
			_, _, err := runKrkSplit("--api-url", apiURL, "report", sub, "--twin", "t1")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("krk report %s: err %v, want %q", sub, err, tc.want)
				continue
			}
			if tc.want != "--window 168h" && strings.Contains(err.Error(), "day unit") {
				t.Errorf("krk report %s: err %v blames the window", sub, err)
			}
			t.Logf("krk report %s: %v", sub, err)
		}
	}
}
