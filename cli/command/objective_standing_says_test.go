package command

import (
	"net/http"
	"strings"
	"testing"
)

// Declaring, pausing and resuming a standing objective says on stderr what
// happened and what to run next, in the pretty format only; stdout is the
// server's body in every format.
func TestObjectiveStandingSaysWhatHappened(t *testing.T) {
	const body = `{"objective_id":"obj_1","state":"ok"}`
	for _, tc := range []struct {
		verb, format, want string
	}{
		{"standing", "pretty", "objective obj_1 is now standing; watch it with: krk objective reconcile-status obj_1\n"},
		{"pause", "pretty", "objective obj_1 is paused, across a restart too; no --reason given, so none was recorded now (an objective already paused keeps its first); resume it with: krk objective resume obj_1\n"},
		{"resume", "pretty", "objective obj_1 is back in rotation; watch it with: krk objective reconcile-status obj_1\n"},
		{"standing", "json", ""},
		{"pause", "quiet", ""},
		{"resume", "json", ""},
	} {
		_, apiURL := startLoopStopServer(t, http.StatusOK, body)
		stdout, stderr, err := runKrkStreams(t, "--api-url", apiURL, "--output", tc.format, "objective", tc.verb, "obj_1")
		if err != nil {
			t.Fatalf("%s %s: %v", tc.verb, tc.format, err)
		}
		if stderr != tc.want {
			t.Errorf("%s --output %s stderr = %q, want %q", tc.verb, tc.format, stderr, tc.want)
		}
		if strings.Contains(stdout, "objective obj_1 is") {
			t.Errorf("%s --output %s stdout carries the stderr line: %q", tc.verb, tc.format, stdout)
		}
		if tc.format == "json" && !strings.Contains(stdout, `"objective_id"`) {
			t.Errorf("%s json stdout = %q, want the server's body", tc.verb, stdout)
		}
	}
}

// A refusal the client does not turn into an error must not read as success.
func TestObjectivePauseRefusalSaysNothing(t *testing.T) {
	_, apiURL := startLoopStopServer(t, http.StatusConflict, `{"error":"not standing"}`)
	_, stderr, _ := runKrkStreams(t, "--api-url", apiURL, "objective", "pause", "obj_1")
	if strings.Contains(stderr, "paused") {
		t.Errorf("a 409 printed %q", stderr)
	}
}
