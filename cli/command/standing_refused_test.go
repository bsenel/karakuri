package command

import (
	"net/http"
	"strings"
	"testing"
)

// A change to a standing objective that the server refused must exit non-zero
// with the reason and where to look, and must print nothing.
func TestRefusedStandingCommandsAreErrors(t *testing.T) {
	apiURL := startStatusServer(t, http.StatusConflict, `{"error":"not standing"}`)
	for _, verb := range []string{"reconcile", "standing", "pause", "resume"} {
		stdout, stderr, err := runKrkSplit("--api-url", apiURL, "objective", verb, "o1")
		want := verb + " objective o1: not standing (HTTP 409)"
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "krk objective reconcile-status o1") {
			t.Errorf("krk objective %s: err %v, want it to contain %q and the next step", verb, err, want)
		}
		if stdout != "" || strings.Contains(stderr, "paused") {
			t.Errorf("krk objective %s: stdout %q, stderr %q", verb, stdout, stderr)
		}
	}
}
