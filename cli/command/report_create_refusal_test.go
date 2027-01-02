package command

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/cli/client"
)

// A refused report (an unknown twin, a bad cadence) used to print the server's
// JSON body as if it had worked, and exit 0.
func TestReportCreateRefusalIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":"cadence needs one of every, cron or daily_at"}`))
	}))
	t.Cleanup(srv.Close)
	apiURL := srv.URL + "/api/v1"
	t.Setenv("KARAKURI_CREDENTIALS", filepath.Join(t.TempDir(), "credentials.json"))
	if err := client.SaveSession(apiURL, client.Session{AccessToken: "test-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatalf("save session: %v", err)
	}
	t.Cleanup(func() { api = nil })

	_, _, err := runKrkSplit("--api-url", apiURL, "report", "create", "--twin", "t_1", "--target", "#ops", "--every", "24h")
	if err == nil {
		t.Fatal("a 422 from POST /reports = nil error, want one")
	}
	for _, want := range []string{"create report: cadence needs one of", "(HTTP 422)", "krk report create --help"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}
