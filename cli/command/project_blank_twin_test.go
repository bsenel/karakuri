package command

import (
	"net/http"
	"strings"
	"testing"
)

// A --twin left blank, as by an unset script variable, is refused before any
// request.
func TestProjectTwinCommandsRefuseABlankTwin(t *testing.T) {
	for _, verb := range []string{"add-twin", "remove-twin"} {
		t.Run(verb, func(t *testing.T) {
			srv, apiURL := startExportServer(t, http.StatusOK)

			_, _, err := runKrkSplit("--api-url", apiURL, "project", verb, "--project", "launch", "--twin", " ")
			if err == nil || !strings.Contains(err.Error(), "--twin is empty") {
				t.Errorf("error = %v, want one saying --twin is empty", err)
			}
			if srv.requests != 0 {
				t.Errorf("server saw %d requests, want none", srv.requests)
			}
		})
	}
}
