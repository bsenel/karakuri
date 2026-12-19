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

// A refused create (a name already taken) used to print the server's JSON body
// as if it had worked, and exit 0.
func TestContainerCreateRefusalIsAnError(t *testing.T) {
	var posts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts++
		}
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"an organisation called \"acme\" already exists"}`))
	}))
	t.Cleanup(srv.Close)
	apiURL := srv.URL + "/api/v1"
	t.Setenv("KARAKURI_CREDENTIALS", filepath.Join(t.TempDir(), "credentials.json"))
	if err := client.SaveSession(apiURL, client.Session{AccessToken: "test-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatalf("save session: %v", err)
	}
	t.Cleanup(func() { api = nil })

	_, _, err := runKrkSplit("--api-url", apiURL, "org", "create", "--name", "acme")
	if err == nil {
		t.Fatal("a 409 from POST /containers = nil error, want one")
	}
	for _, want := range []string{"create org: an organisation called", "(HTTP 409)", "krk org list", "krk org create --help"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
	if posts != 1 {
		t.Errorf("server saw %d POSTs, want 1", posts)
	}
}
