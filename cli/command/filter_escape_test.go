package command

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/bsenel/karakuri/cli/client"
)

// A filter value holding a space or & reaches the server whole.
func TestFilterValuesAreEscaped(t *testing.T) {
	const value = "a b&c=d"
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		_, _ = io.WriteString(w, `[]`)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("KARAKURI_CREDENTIALS", filepath.Join(t.TempDir(), "credentials.json"))
	if err := client.SaveSession(srv.URL, client.Session{
		AccessToken: "test-token", ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("save session: %v", err)
	}
	t.Cleanup(func() { api = nil })

	for _, tc := range []struct{ noun, verb, flag, param string }{
		{"objective", "list", "--twin", "twin_id"},
		// objective list --status is not here: it refuses any value that is not
		// a status, and no status needs escaping.
		{"twin", "list", "--kind", "kind"},
		{"twin", "list", "--domain", "domain"},
		{"artifact", "list", "--objective", "objective_id"},
		{"artifact", "list", "--agent", "agent_id"},
		{"checkpoint", "list", "--twin", "twin_id"},
		{"domain", "capabilities", "--domain", "domain"},
		{"verifier", "list", "--domain", "domain"},
	} {
		got = nil
		if _, _, err := runKrkStreams(t, "--api-url", srv.URL, tc.noun, tc.verb, tc.flag, value); err != nil {
			t.Fatalf("krk %s %s %s: %v", tc.noun, tc.verb, tc.flag, err)
		}
		if len(got) != 1 || got.Get(tc.param) != value {
			t.Errorf("krk %s %s %s sent %v, want only %s=%q", tc.noun, tc.verb, tc.flag, got, tc.param, value)
		}
	}
}
