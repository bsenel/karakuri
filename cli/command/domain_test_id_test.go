package command

import (
	"net/http"
	"strings"
	"testing"
)

// A blank domain ID is refused before any request.
func TestDomainTestRefusesABlankID(t *testing.T) {
	srv, apiURL := startExportServer(t, http.StatusOK)

	_, _, err := runKrkSplit("--api-url", apiURL, "domain", "test", " ")
	if err == nil || !strings.Contains(err.Error(), "krk domain list") {
		t.Errorf("error = %v, want one naming krk domain list", err)
	}
	if srv.requests != 0 {
		t.Errorf("server saw %d requests, want none", srv.requests)
	}
}

// A refused test says where the domain IDs are.
func TestDomainTestRefusalNamesTheNextStep(t *testing.T) {
	srv, apiURL := startExportServer(t, http.StatusBadRequest)

	_, _, err := runKrkSplit("--api-url", apiURL, "domain", "test", "sofware")
	if err == nil || !strings.Contains(err.Error(), "krk domain list") {
		t.Errorf("error = %v, want one naming krk domain list", err)
	}
	if srv.requests != 1 {
		t.Errorf("server saw %d requests, want 1", srv.requests)
	}
}
