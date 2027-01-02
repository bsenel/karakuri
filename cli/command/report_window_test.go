package command

import (
	"net/http"
	"strings"
	"testing"
)

// A --window the server could only refuse is refused first, naming the flag.
func TestReportRefusesABadWindowBeforeAnyRequest(t *testing.T) {
	create := []string{"report", "create", "--twin", "t1", "--target", "#x", "--every", "24h"}
	preview := []string{"report", "preview", "--twin", "t1"}
	oversight := []string{"report", "oversight", "--twin", "t1"}
	for _, base := range [][]string{create, preview, oversight} {
		for _, tc := range []struct{ window, want string }{
			{"7d", `--window "7d" is not a duration`},
			{"-1h", `--window "-1h" is not above zero`},
			{"0s", `--window "0s" is not above zero`},
			{" ", `--window " " is not a duration`},
		} {
			srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
			args := append([]string{"--api-url", apiURL}, base...)
			_, _, err := runKrkSplit(append(args, "--window", tc.window)...)
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "--window 168h") {
				t.Errorf("%s --window %q: error %v, want %q", base[1], tc.window, err, tc.want)
			}
			if srv.requests != 0 {
				t.Errorf("%s --window %q sent %d requests, want none", base[1], tc.window, srv.requests)
			}
		}
	}

	// An empty --window on create means since the last digest was sent.
	srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
	args := append([]string{"--api-url", apiURL}, create...)
	if _, _, err := runKrkSplit(append(args, "--window", "")...); err != nil {
		t.Fatal(err)
	}
	if srv.requests != 1 {
		t.Errorf("empty --window sent %d requests, want 1", srv.requests)
	}

	// preview and oversight read a fixed window, so an empty one is refused.
	for _, base := range [][]string{preview, oversight} {
		srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
		args := append([]string{"--api-url", apiURL}, base...)
		_, _, err := runKrkSplit(append(args, "--window", "")...)
		if err == nil || !strings.Contains(err.Error(), `--window "" is not a duration`) {
			t.Errorf("%s empty --window: error %v", base[1], err)
		}
		if srv.requests != 0 {
			t.Errorf("%s empty --window sent %d requests, want none", base[1], srv.requests)
		}
	}
}
