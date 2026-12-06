package command

import (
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

// client.PrintOutput writes to os.Stdout, not to the command's writer.
func captureRefusalStdout(t *testing.T, run func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()
	run()
	_ = w.Close()
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read stdout: %v", err)
	}
	return string(data)
}

// A refusal of any status the client passes through is an error, not output.
func assertRefused(t *testing.T, args []string, want ...string) {
	t.Helper()
	for _, status := range []int{http.StatusConflict, http.StatusInternalServerError} {
		apiURL := startRefusingServer(t, status)
		var stderr string
		var err error
		stdout := captureRefusalStdout(t, func() {
			_, stderr, err = runKrkSplit(append([]string{"--api-url", apiURL}, args...)...)
		})
		t.Logf("status %d: stdout=%q stderr=%q err=%v", status, stdout, stderr, err)
		if err == nil {
			t.Fatalf("status %d: refusal reported as success", status)
		}
		for _, w := range append(want, "server says no") {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("error %q lacks %q", err, w)
			}
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want nothing", stdout)
		}
		if strings.Contains(stderr, "stopped; it stays stopped") {
			t.Errorf("stderr claims a stop that was refused: %q", stderr)
		}
	}
}

// startRefusingServer is startCreateServer for any method: a DELETE has no
// JSON body, which startCreateServer insists on.
func startRefusingServer(t *testing.T, status int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "server says no", status)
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

func TestQuotaSetUnsetResetRefused(t *testing.T) {
	assertRefused(t, []string{"quota", "set", "--tier", "adapter", "--cap", "5", "--reason", "r"},
		"set limit for tier adapter", "krk quota tiers")
	assertRefused(t, []string{"quota", "unset", "adapter"},
		"unset limit for tier adapter", "krk quota tiers")
	assertRefused(t, []string{"quota", "reset", "--twin", "t_1"},
		"reset quota for twin t_1", "krk quota show --twin t_1")
}

func TestObjectiveReadsRefused(t *testing.T) {
	assertRefused(t, []string{"objective", "get", "obj_1"},
		"get objective obj_1", "krk objective list")
	assertRefused(t, []string{"objective", "list"},
		"list objectives", "krk objective list --help")
	assertRefused(t, []string{"objective", "criteria", "obj_1"},
		"objective obj_1", "krk objective list")
	assertRefused(t, []string{"objective", "templates"},
		"list objective templates", "krk objective templates --help")
}

func TestLoopStartRefused(t *testing.T) {
	assertRefused(t, []string{"loop", "start", "obj_1", "--twin", "t_1"},
		"start loop for objective obj_1", "krk objective get obj_1")
}

func TestLoopStopRefused(t *testing.T) {
	assertRefused(t, []string{"loop", "stop", "loop_1"},
		"stop loop loop_1", "krk loop status loop_1")
}

func TestQuotaDecideAndRequestRefused(t *testing.T) {
	for _, verb := range []string{"approve", "reject"} {
		assertRefused(t, []string{"quota", "requests", verb, "qr_1"},
			verb+" quota request qr_1", "krk quota requests list")
	}
	assertRefused(t, []string{"quota", "request", "--tier", "request", "--cap", "600", "--reason", "bulk"},
		"request a request limit of 600", "krk quota config")
}

func TestLoopResumeRefused(t *testing.T) {
	assertRefused(t, []string{"loop", "resume", "loop_1", "--decision", "approve"},
		"resume loop loop_1", "krk checkpoint list")
}
