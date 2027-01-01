package command

import (
	"net/http"
	"strings"
	"testing"
)

// An unknown --status is refused before any request; the known ones are sent.
func TestQuotaRequestsListChecksStatus(t *testing.T) {
	srv, apiURL := startLoopStopServer(t, http.StatusOK, `[]`)
	_, _, err := runKrkSplit("--api-url", apiURL, "quota", "requests", "list", "--status", "pendng")
	if err == nil || !strings.Contains(err.Error(), "pending, approved or rejected") {
		t.Errorf("error %v does not name the accepted values", err)
	}
	if srv.requests != 0 {
		t.Errorf("sent %d requests, want none", srv.requests)
	}

	for _, status := range []string{"pending", "approved", "rejected"} {
		srv, apiURL := startLoopStopServer(t, http.StatusOK, `[]`)
		if _, _, err := runKrkSplit("--api-url", apiURL, "--output", "quiet", "quota", "requests", "list", "--status", status); err != nil {
			t.Fatal(err)
		}
		if srv.requests != 1 {
			t.Errorf("--status %s sent %d requests, want 1", status, srv.requests)
		}
	}
}
