package command

import (
	"net/http"
	"strings"
	"testing"
)

func TestAutoRefusesAnUnknownKindBeforeAnyRequest(t *testing.T) {
	for _, kind := range []string{"persn", ""} {
		srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)

		_, _, err := runKrkSplit("--api-url", apiURL, "auto", "--kind", kind)

		want := `invalid --kind "` + kind + `": use person, team or organization`
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error %v does not contain %q", err, want)
		}
		if srv.requests != 0 {
			t.Errorf("--kind %q sent %d requests, want none", kind, srv.requests)
		}
	}
}
