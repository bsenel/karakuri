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

// startSaysServer answers every request with status and body, except the name
// lookup of a container, which finds acme.
func startSaysServer(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/containers" {
			_, _ = io.WriteString(w, `[{"id":"o_acme","kind":"org","name":"acme"}]`)
			return
		}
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

// Create and reset say what they did on stderr, in the pretty format only;
// stdout in the json format is the server's body and nothing else.
func TestCreateAndResetSayWhatTheyDid(t *testing.T) {
	const created = `{"id":"c_1"}`
	const reset = `{"reset":true}`
	for _, tc := range []struct {
		body   string
		status int
		args   []string
		want   string
	}{
		{created, http.StatusCreated, []string{"org", "create", "--name", "acme"},
			"organisation acme created with id c_1; add a team with: krk team create --name <team> --org acme\n"},
		{created, http.StatusCreated, []string{"org", "create", "--name", "Acme Corp"},
			"organisation Acme Corp created with id c_1; add a team with: krk team create --name <team> --org 'Acme Corp'\n"},
		{created, http.StatusCreated, []string{"team", "create", "--name", "eng", "--org", "acme"},
			"team eng created with id c_1\n"},
		{created, http.StatusCreated, []string{"project", "create", "--name", "launch"},
			"project launch created with id c_1; share a twin into it with: krk project add-twin --project launch --twin <twin-id>\n"},
		{reset, http.StatusOK, []string{"quota", "reset", "--twin", "t1"},
			"twin-wide counters of twin t1 reset for the current period; check them with: krk quota show --twin t1\n"},
		{reset, http.StatusOK, []string{"quota", "reset", "--twin", "t1", "--capability", "code.write"},
			"daily count of capability code.write for twin t1 reset\n"},
	} {
		apiURL := startSaysServer(t, tc.status, tc.body)
		for _, format := range []string{"pretty", "json", "quiet"} {
			want := ""
			if format == "pretty" {
				want = tc.want
			}
			stdout, stderr, err := runKrkStreams(t, append([]string{"--api-url", apiURL, "--output", format}, tc.args...)...)
			if err != nil {
				t.Fatalf("krk %v: %v", tc.args, err)
			}
			if stderr != want {
				t.Errorf("krk --output %s %v stderr = %q, want %q", format, tc.args, stderr, want)
			}
			if format == "json" && stdout != tc.body+"\n" {
				t.Errorf("krk --output json %v stdout = %q, want %q", tc.args, stdout, tc.body+"\n")
			}
			if strings.Contains(stdout, "created with") || strings.Contains(stdout, "reset for") {
				t.Errorf("krk %v stdout carries the stderr line: %q", tc.args, stdout)
			}
		}
	}
}
