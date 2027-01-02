package command

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/cli/client"
)

// runKrkStreams runs krk and returns stdout, which is what client.PrintOutput
// wrote to os.Stdout plus cobra's out, apart from stderr.
func runKrkStreams(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	r, w, pipeErr := os.Pipe()
	if pipeErr != nil {
		t.Fatalf("pipe: %v", pipeErr)
	}
	saved := os.Stdout
	os.Stdout = w
	done := make(chan []byte)
	go func() {
		data, _ := io.ReadAll(r)
		done <- data
	}()

	root := NewRoot()
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)
	err = root.Execute()

	os.Stdout = saved
	_ = w.Close()
	printed := <-done
	_ = r.Close()
	return string(printed) + out.String(), errOut.String(), err
}

// startProjectTwinServer answers the three calls add-twin and remove-twin make:
// the project lookup, the twin's current scopes, and the new set, which it
// answers with status.
func startProjectTwinServer(t *testing.T, status int, held ...string) string {
	t.Helper()
	current := `{"scopes":["` + strings.Join(append([]string{"team:t_eng"}, held...), `","`) + `"]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/containers"):
			_, _ = io.WriteString(w, `[{"id":"p_launch","kind":"project","name":"launch"}]`)
		case r.Method == http.MethodGet:
			_, _ = io.WriteString(w, current)
		default:
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"scopes":["team:t_eng","project:p_launch"]}`)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("KARAKURI_CREDENTIALS", filepath.Join(t.TempDir(), "credentials.json"))
	if err := client.SaveSession(srv.URL, client.Session{
		AccessToken: "test-token", ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("save session: %v", err)
	}
	t.Cleanup(func() { api = nil })
	return srv.URL
}

// Sharing a twin into a project, or ending it, says so on stderr in the pretty
// format only; stdout is the server's body in every format.
func TestProjectTwinSaysWhatIsShared(t *testing.T) {
	for _, tc := range []struct {
		verb, format, want string
	}{
		{"add-twin", "pretty", "twin tw_1 is now shared into project launch\n"},
		{"remove-twin", "pretty", "twin tw_1 is no longer shared into project launch\n"},
		{"add-twin", "json", ""},
		{"add-twin", "quiet", ""},
	} {
		var held []string
		if tc.verb == "remove-twin" {
			held = []string{"project:p_launch"}
		}
		apiURL := startProjectTwinServer(t, http.StatusOK, held...)
		stdout, stderr, err := runKrkStreams(t, "--api-url", apiURL, "--output", tc.format,
			"project", tc.verb, "--project", "launch", "--twin", "tw_1")
		if err != nil {
			t.Fatalf("%s %s: %v", tc.verb, tc.format, err)
		}
		if stderr != tc.want {
			t.Errorf("%s --output %s stderr = %q, want %q", tc.verb, tc.format, stderr, tc.want)
		}
		if strings.Contains(stdout, "shared into") {
			t.Errorf("%s --output %s stdout carries the stderr line: %q", tc.verb, tc.format, stdout)
		}
		if tc.format == "json" && !strings.Contains(stdout, "p_launch") {
			t.Errorf("json stdout = %q, want the server's body", stdout)
		}
	}
}

// A refusal the client does not turn into an error must not read as success.
func TestProjectTwinRefusalSaysNothing(t *testing.T) {
	apiURL := startProjectTwinServer(t, http.StatusConflict)
	_, stderr, _ := runKrkStreams(t, "--api-url", apiURL, "project", "add-twin", "--project", "launch", "--twin", "tw_1")
	if strings.Contains(stderr, "shared into") {
		t.Errorf("a 409 printed %q", stderr)
	}
}
