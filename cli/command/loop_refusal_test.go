package command

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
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
		_, apiURL := startCreateServer(t, status, "server says no\n")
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
