package command

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/cli/client"
)

func startStatusServer(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	apiURL := srv.URL + "/api/v1"
	t.Setenv("KARAKURI_CREDENTIALS", filepath.Join(t.TempDir(), "credentials.json"))
	if err := client.SaveSession(apiURL, client.Session{
		AccessToken: "test-token", ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("save session: %v", err)
	}
	t.Cleanup(func() { api = nil })
	return apiURL
}

// A refused delete or unstanding must exit non-zero with the refusal and a next
// step, and must not print the success line.
func TestRefusedDeleteAndUnstandingAreErrors(t *testing.T) {
	apiURL := startStatusServer(t, http.StatusConflict, `{"error":"schedule is in use"}`)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"report", "delete", "r1"}, "delete report r1: schedule is in use (HTTP 409); check the ID with 'krk report list'"},
		{[]string{"objective", "unstanding", "o1"}, "unstand objective o1: schedule is in use (HTTP 409); check the ID with 'krk objective list'"},
	} {
		stdout, stderr, err := runKrkSplit(append([]string{"--api-url", apiURL}, tc.args...)...)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("krk %v: err %v, want it to contain %q", tc.args, err, tc.want)
		}
		for _, out := range []string{stdout, stderr} {
			if strings.Contains(out, "deleted") || strings.Contains(out, "no longer standing") {
				t.Errorf("krk %v printed a success line: %q", tc.args, out)
			}
		}
	}
}

func TestDeleteAndUnstandingStillSucceedOn204(t *testing.T) {
	apiURL := startStatusServer(t, http.StatusNoContent, ``)
	for _, args := range [][]string{{"report", "delete", "r1"}, {"objective", "unstanding", "o1"}} {
		if _, _, err := runKrkSplit(append([]string{"--api-url", apiURL}, args...)...); err != nil {
			t.Errorf("krk %v: %v", args, err)
		}
	}
}
