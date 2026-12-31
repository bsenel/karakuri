package command

import (
	"net/http"
	"strings"
	"testing"
)

func TestTwinListRefusesAnUnknownKind(t *testing.T) {
	srv, apiURL := startLoopStopServer(t, http.StatusOK, `[]`)

	_, _, err := runKrkSplit("--api-url", apiURL, "twin", "list", "--kind", "persn")

	want := `invalid --kind "persn": use person, team or organization`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error %v does not contain %q", err, want)
	}
	if srv.requests != 0 {
		t.Errorf("sent %d requests, want none", srv.requests)
	}

	if _, _, err := runKrkSplit("--api-url", apiURL, "--output", "quiet", "twin", "list", "--kind", "person"); err != nil {
		t.Fatal(err)
	}
	if srv.requests != 1 {
		t.Errorf("a known kind sent %d requests, want 1", srv.requests)
	}
}
