package command

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/cli/client"
	"github.com/bsenel/karakuri/internal/version"
)

func versionServer(t *testing.T) (apiURL string, gotAuth *string) {
	t.Helper()
	gotAuth = new(string)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/health/details" {
			http.NotFound(w, r)
			return
		}
		*gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"ok","version":"v1.2.3-server"}`)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("KARAKURI_CREDENTIALS", filepath.Join(t.TempDir(), "credentials.json"))
	t.Cleanup(func() { api = nil })
	return srv.URL + "/api/v1", gotAuth
}

func runVersion(t *testing.T, apiURL string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	root := NewRoot()
	root.SetArgs([]string{"--api-url", apiURL, "version"})
	root.SetOut(&out)
	root.SetErr(&out)
	err := root.Execute()
	return out.String(), err
}

// With a session, both versions are printed and the server's is the one the
// details route reports.
func TestVersionPrintsCLIAndServerWithASession(t *testing.T) {
	apiURL, auth := versionServer(t)
	if err := client.SaveSession(apiURL, client.Session{AccessToken: "test-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	out, err := runVersion(t, apiURL)
	if err != nil {
		t.Fatalf("krk version: %v", err)
	}
	for _, want := range []string{version.Version, "v1.2.3-server"} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q does not contain %q", out, want)
		}
	}
	if *auth != "Bearer test-token" {
		t.Errorf("details route got Authorization %q, want the session's token", *auth)
	}
}

// A bad address is named on the server line; it used to read as "not logged
// in". The command still succeeds.
func TestVersionNamesABadAddress(t *testing.T) {
	t.Setenv("KARAKURI_CREDENTIALS", filepath.Join(t.TempDir(), "credentials.json"))
	t.Cleanup(func() { api = nil })
	out, err := runVersion(t, "localhost:1")
	if err != nil {
		t.Fatalf("krk version with a bad address must exit 0, got %v", err)
	}
	for _, want := range []string{version.Version, `unknown (invalid --api-url "localhost:1"`} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q does not contain %q", out, want)
		}
	}
	if strings.Contains(out, "not logged in") {
		t.Errorf("output %q blames the login for a bad address", out)
	}
}

// Without a session the CLI's own version still prints, the server's is
// replaced by the next step, and the command succeeds.
func TestVersionWithoutASessionNamesTheLogin(t *testing.T) {
	apiURL, auth := versionServer(t)
	out, err := runVersion(t, apiURL)
	if err != nil {
		t.Fatalf("krk version without a session must exit 0, got %v", err)
	}
	if !strings.Contains(out, version.Version) {
		t.Errorf("output %q does not contain the CLI version %q", out, version.Version)
	}
	for _, want := range []string{"not logged in", "krk auth login"} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q does not mention %q", out, want)
		}
	}
	if strings.Contains(out, "v1.2.3-server") || *auth != "" {
		t.Errorf("no session must not reach the server's details (output %q, auth %q)", out, *auth)
	}
}
