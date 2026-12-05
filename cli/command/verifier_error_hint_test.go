package command

import (
	"net/http"
	"strings"
	"testing"
)

// An answer that is not a capability list says to check --api-url.
func TestVerifierListUnreadableAnswerSaysToCheckAPIURL(t *testing.T) {
	_, apiURL := startLoopStopServer(t, http.StatusOK, "<html>hello</html>")

	_, err := runKrkCapturingStdout(t, "--api-url", apiURL, "verifier", "list")
	if err == nil {
		t.Fatal("verifier list succeeded, want an error")
	}
	for _, want := range []string{"was not a capability list", "--api-url", "Karakuri server"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}
