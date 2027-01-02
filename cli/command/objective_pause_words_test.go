package command

import (
	"net/http"
	"strings"
	"testing"
)

// pause says it pauses, not stops, and speaks of a missing reason only when
// none was given.
func TestObjectivePauseWording(t *testing.T) {
	if got, want := objectivePauseCmd().Short, "Pause a standing objective until it is resumed"; got != want {
		t.Errorf("Short = %q, want %q", got, want)
	}
	_, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
	_, stderr, err := runKrkStreams(t, "--api-url", apiURL, "objective", "pause", "obj_1", "--reason", "upstream down")
	if err != nil || strings.Contains(stderr, "--reason") {
		t.Errorf("with a reason: error %v, stderr %q", err, stderr)
	}
}
