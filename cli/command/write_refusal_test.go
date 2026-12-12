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

// A create, bindings, recall or research the server refuses (HTTP 400) is an
// error that says why and what to run next, not the error body on stdout and
// exit 0.
func TestWriteCommandsSayWhyTheServerRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"unknown value"}`, http.StatusBadRequest)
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

	cases := []struct {
		args []string
		hint string
	}{
		{[]string{"twin", "create", "--name", "Ada", "--domain", "nope"}, "krk domain list"},
		{[]string{"twin", "bindings", "t_1", "--set", "email=x"}, "krk twin bindings t_1"},
		{[]string{"memory", "recall", "--agent", "a_1", "--query", "x"}, "krk audit"},
		{[]string{"research", "topic", "--twin", "t_1"}, "krk twin list"},
	}
	for _, tc := range cases {
		_, _, err := runKrkSplit(append([]string{"--api-url", apiURL}, tc.args...)...)
		if err == nil {
			t.Errorf("%v: succeeded on a refused request", tc.args)
			continue
		}
		for _, want := range []string{"unknown value (HTTP 400)", tc.hint} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%v: error = %q, want it to contain %q", tc.args, err, want)
			}
		}
	}
}
