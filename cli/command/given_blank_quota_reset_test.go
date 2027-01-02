package command

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// checkGivenBlank runs args with the flag set to nothing and to spaces, which
// must be refused before any request, and then without the flag, which must
// still send one.
func checkGivenBlank(t *testing.T, flag, want string, args ...string) {
	t.Helper()
	srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
	run := append([]string{"--api-url", apiURL, "--output", "quiet"}, args...)
	for _, value := range []string{"", "  "} {
		_, _, err := runKrkSplit(append(slices.Clone(run), flag, value)...)
		if err == nil || !strings.Contains(err.Error(), flag+" is empty") || !strings.Contains(err.Error(), want) {
			t.Errorf("%v %s %q: error %v, want %q and %q", args, flag, value, err, flag+" is empty", want)
		}
	}
	if srv.requests != 0 {
		t.Errorf("%v with a blank %s sent %d requests, want none", args, flag, srv.requests)
	}
	srv.requests = 0
	// The answer is an empty object, which some commands cannot read; only
	// that the request left is checked here.
	_, _, err := runKrkSplit(run...)
	if srv.requests == 0 {
		t.Errorf("%v without %s sent no request: %v", args, flag, err)
	}
}

func TestQuotaResetGivenBlankCapability(t *testing.T) {
	checkGivenBlank(t, "--capability", "krk domain capabilities", "quota", "reset", "--twin", "t_1")
}
