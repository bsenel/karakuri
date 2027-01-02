package command

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/cli/client"
)

// startContainerServer resolves every name and membership on GET and answers
// every write with status and body.
func startContainerServer(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			if strings.HasSuffix(r.URL.Path, "/containers/resources") {
				_, _ = io.WriteString(w, `{"scopes":["project:p_1"]}`)
				return
			}
			_, _ = io.WriteString(w, `[{"id":"c_1"}]`)
			return
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return loggedInTo(t, srv.URL)
}

func loggedInTo(t *testing.T, serverURL string) string {
	t.Helper()
	apiURL := serverURL + "/api/v1"
	t.Setenv("KARAKURI_CREDENTIALS", filepath.Join(t.TempDir(), "credentials.json"))
	if err := client.SaveSession(apiURL, client.Session{
		AccessToken: "test-token", ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("save session: %v", err)
	}
	t.Cleanup(func() { api = nil })
	return apiURL
}

// assertContainerRefused runs krk and requires an error carrying every want, with no
// success line on either stream.
func assertContainerRefused(t *testing.T, apiURL string, args []string, wants ...string) {
	t.Helper()
	stdout, stderr, err := runKrkStreams(t, append([]string{"--api-url", apiURL}, args...)...)
	t.Logf("krk %v\nstdout: %sstderr: %serr: %v", args, stdout, stderr, err)
	if err == nil {
		t.Errorf("krk %v: no error", args)
		return
	}
	for _, want := range wants {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("krk %v: err %q, want it to contain %q", args, err, want)
		}
	}
	for _, word := range []string{"deleted", "renamed", "moved", "is now", "shared into"} {
		if strings.Contains(stdout, word) || strings.Contains(stderr, word) {
			t.Errorf("krk %v printed a success line: %q %q", args, stdout, stderr)
		}
	}
}

func TestRefusedContainerDeleteIsAnError(t *testing.T) {
	apiURL := startContainerServer(t, http.StatusConflict,
		`{"error":"conflict: container still has children","code":"conflict"}`)
	reason := "conflict: container still has children (HTTP 409)"
	assertContainerRefused(t, apiURL, []string{"org", "delete", "acme"},
		"delete organisation acme: "+reason, "krk team list --org acme", "krk org list")
	assertContainerRefused(t, apiURL, []string{"team", "delete", "eng", "--org", "acme"},
		"delete team eng: "+reason, "krk team list")
	assertContainerRefused(t, apiURL, []string{"project", "delete", "launch"},
		"delete project launch: "+reason, "krk project list")
}

func TestRefusedContainerChangeIsAnError(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusConflict} {
		apiURL := startContainerServer(t, status, `{"error":"the server said no"}`)
		reason := fmt.Sprintf("the server said no (HTTP %d)", status)
		for _, kind := range []string{"org", "team", "project"} {
			assertContainerRefused(t, apiURL, []string{kind, "rename", "old", "--to", "new"},
				"rename "+containerNoun(kind)+" old: "+reason, "krk "+kind+" list", "krk "+kind+" rename --help")
		}
		assertContainerRefused(t, apiURL, []string{"team", "move", "eng", "--to-org", "globex"},
			"move team eng to organisation globex: "+reason, "krk team list --org globex")
		assertContainerRefused(t, apiURL, []string{"project", "add-twin", "--project", "launch", "--twin", "t_1"},
			"add twin t_1 to project launch: "+reason, "krk project list", "krk twin list")
		assertContainerRefused(t, apiURL, []string{"project", "remove-twin", "--project", "launch", "--twin", "t_1"},
			"remove twin t_1 from project launch: "+reason, "krk project list", "krk twin list")
	}
}

func TestFailedContainerReadIsAnError(t *testing.T) {
	// Name lookups succeed only when the failure under test is the twin's
	// membership read.
	var onlyMembership bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if onlyMembership && !strings.HasSuffix(r.URL.Path, "/containers/resources") {
			_, _ = io.WriteString(w, `[{"id":"c_1"}]`)
			return
		}
		http.Error(w, "database is down", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	apiURL := loggedInTo(t, srv.URL)
	reason := "HTTP 500: database is down"

	for _, kind := range []string{"org", "team", "project"} {
		assertContainerRefused(t, apiURL, []string{kind, "list"},
			"list "+containerNoun(kind)+"s: "+reason, "krk "+kind+" list")
		assertContainerRefused(t, apiURL, []string{kind, "delete", "x"},
			"look up "+containerNoun(kind)+` "x": `+reason, "krk "+kind+" list")
	}
	onlyMembership = true
	assertContainerRefused(t, apiURL, []string{"project", "add-twin", "--project", "launch", "--twin", "t_1"},
		"read the projects and teams of twin t_1: "+reason, "krk twin list")
}

func TestContainerDeleteStillSucceedsOn204(t *testing.T) {
	apiURL := startContainerServer(t, http.StatusNoContent, ``)
	stdout, stderr, err := runKrkStreams(t, "--api-url", apiURL, "--output", "pretty", "org", "delete", "acme")
	if err != nil || !strings.Contains(stdout, "c_1") || !strings.Contains(stderr, "organisation acme deleted") {
		t.Errorf("delete: err %v stdout %q stderr %q", err, stdout, stderr)
	}
}
